package actions

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/support/applyby"
	"app/support/fit"
	"app/support/jobfeeds"
	"app/support/jobpost"
	"app/support/skills"
)

// genericWords are too common in job titles to say what a role is.
var genericWords = map[string]bool{
	"senior": true, "junior": true, "lead": true, "principal": true, "staff": true, "head": true, "intern": true,
	"the": true, "and": true, "for": true, "remote": true, "mid": true, "level": true, "entry": true,
}

func searchedTitles(ctx context.Context) ([]string, error) {
	workspaces, err := model.Query[models.Workspace]().Get(ctx)
	if err != nil {
		return nil, fmt.Errorf("loading searches: %w", err)
	}
	var titles []string
	for _, w := range workspaces {
		for _, title := range w.SearchOr().Titles {
			title = strings.TrimSpace(title)
			if title != "" && !slices.ContainsFunc(titles, func(t string) bool { return strings.EqualFold(t, title) }) {
				titles = append(titles, title)
			}
		}
	}

	return titles, nil
}

func titleWords(titles []string) []string {
	var words []string
	for _, title := range titles {
		for _, word := range strings.Fields(strings.ToLower(title)) {
			word = strings.Trim(word, ",.()/-")
			if len(word) > 2 && !genericWords[word] && !slices.Contains(words, word) {
				words = append(words, word)
			}
		}
	}

	return words
}

func fits(title string, words []string) bool {
	title = strings.ToLower(title)
	for _, word := range words {
		if strings.Contains(title, word) {
			return true
		}
	}

	return false
}

// savedBatch is how many postings are saved in one transaction.
const savedBatch = 50

// duplicateWindow is how long the same role at the same company, seen on
// another board, counts as the posting Njia already has.
const duplicateWindow = 45 * 24 * time.Hour

// Saved is what SaveListings did: the postings it added and the ones whose
// adverts had changed.
type Saved struct {
	New     []models.JobPosting
	Updated []models.JobPosting
}

// SaveListings stores one board's listings in bulk. It skips listings that are
// as they were last time, before parsing them, and roles another board already
// has. Saved postings aren't scored; see MatchPostings.
func SaveListings(ctx context.Context, source string, listings []jobfeeds.Listing) (Saved, error) {
	var saved Saved
	for batch := range slices.Chunk(listings, savedBatch) {
		err := db.Transaction(ctx, func(ctx context.Context) error {
			done, err := saveBatch(ctx, source, batch)
			saved.New = append(saved.New, done.New...)
			saved.Updated = append(saved.Updated, done.Updated...)
			return err
		})
		if err != nil {
			return saved, fmt.Errorf("saving %s listings: %w", source, err)
		}
	}

	return saved, nil
}

type savedPosting struct {
	ID          string
	ExternalID  string
	ContentHash *string
}

func savedPostings(ctx context.Context, source string, externalIDs []string) (map[string]savedPosting, error) {
	rows, err := db.Table("job_postings").Select("id", "external_id", "content_hash").
		WhereEq("source", source).WhereIn("external_id", externalIDs).Get[savedPosting](ctx)
	if err != nil {
		return nil, err
	}
	known := make(map[string]savedPosting, len(rows))
	for _, row := range rows {
		known[row.ExternalID] = row
	}

	return known, nil
}

func saveBatch(ctx context.Context, source string, batch []jobfeeds.Listing) (Saved, error) {
	var saved Saved
	ids, prints := make([]string, len(batch)), make([]string, len(batch))
	for i, l := range batch {
		ids[i], prints[i] = l.ExternalID, fingerprint(l)
	}
	known, err := savedPostings(ctx, source, ids)
	if err != nil {
		return saved, err
	}
	elsewhere, err := db.Table("job_postings").WhereNe("source", source).WhereIn("fingerprint", prints).
		WhereGe("posted_at", date.Now(ctx).Add(-duplicateWindow)).Pluck[string](ctx, "fingerprint")
	if err != nil {
		return saved, err
	}

	var changed []jobfeeds.Listing
	for i, l := range batch {
		if l.ExternalID == "" || l.Title == "" || l.Company == "" || l.URL == "" || l.Deadline != nil && l.Deadline.Before(date.Now(ctx)) {
			continue
		}
		row, exists := known[l.ExternalID]
		if exists && row.ContentHash != nil && *row.ContentHash == contentHash(l) {
			continue
		}
		// An employer's own form is worth having next to a job board's advert.
		if !exists && slices.Contains(elsewhere, prints[i]) && !slices.Contains(jobfeeds.Direct, source) {
			continue
		}
		changed = append(changed, l)
	}
	if len(changed) == 0 {
		return saved, nil
	}

	companies, err := companiesOf(ctx, changed)
	if err != nil {
		return saved, err
	}
	postings := make([]models.JobPosting, len(changed))
	adverts := make([]jobpost.Posting, len(changed))
	for i, l := range changed {
		adverts[i] = jobpost.Parse(l.Body)
		postings[i] = newPosting(ctx, l, adverts[i], companies[strings.ToLower(companyName(l))])
	}
	// What only admins set (questions, documents, flags) and the first posting
	// date survive an update.
	if _, err := model.Upsert(ctx, postings, []string{"source", "external_id"},
		"company_id", "title", "location", "work_mode", "salary", "channel", "apply_email", "apply_url", "deadline", "summary",
		"responsibilities", "requirements", "benefits", "skills", "facts", "how_to_apply", "content_hash", "fingerprint"); err != nil {
		return saved, err
	}

	stored, err := savedPostings(ctx, source, ids)
	if err != nil {
		return saved, err
	}
	bodies := make([]models.JobPostingBody, len(postings))
	for i := range postings {
		external := *postings[i].ExternalID
		postings[i].ID = stored[external].ID
		bodies[i] = models.JobPostingBody{ID: postings[i].ID, Sections: db.NewJSON(orEmpty(adverts[i].Sections))}
		if _, existed := known[external]; existed {
			saved.Updated = append(saved.Updated, postings[i])
		} else {
			saved.New = append(saved.New, postings[i])
		}
	}
	_, err = model.Upsert(ctx, bodies, []string{"id"}, "sections")

	return saved, err
}

func newPosting(ctx context.Context, l jobfeeds.Listing, advert jobpost.Posting, companyID string) models.JobPosting {
	text := jobpost.Text(advert.Sections)
	how := applyby.Read(advert.Sections)
	channel, email := "ats", optional(how.Email)
	if email != nil {
		channel = "email"
	}
	posted := l.PostedAt
	if posted.Year() < 2000 {
		posted = date.Now(ctx)
	}
	// The requirements say most about what the job needs, then the title and tags.
	found := skills.Find(12, strings.Join(advert.Needs, "\n"), l.Title, strings.Join(l.Tags, ", "), text)
	facts := db.NewJSON(fit.Read(l.Title, advert.Needs, advert.Extras, text))
	hash, print := contentHash(l), fingerprint(l)

	return models.JobPosting{
		CompanyID:        companyID,
		Title:            truncate(l.Title, 254),
		Location:         orDefault(truncate(l.Location, 254), "Remote"),
		WorkMode:         orDefault(l.WorkMode, "remote"),
		Salary:           optional(truncate(l.Salary, 254)),
		Source:           l.Source,
		ExternalID:       &l.ExternalID,
		Channel:          channel,
		ApplyEmail:       email,
		ApplyURL:         &l.URL,
		PostedAt:         posted,
		Deadline:         cmp.Or(how.Deadline, l.Deadline),
		Summary:          advert.Overview(),
		Responsibilities: db.NewJSON(orEmpty(advert.Responsibilities)),
		Requirements:     db.NewJSON(orEmpty(advert.Requirements)),
		Benefits:         db.NewJSON(orEmpty(advert.Benefits)),
		Skills:           db.NewJSON(orEmpty(found)),
		Flags:            db.NewJSON([]string{}),
		Questions:        db.NewJSON([]models.DraftQuestion{}),
		Documents:        db.NewJSON([]models.RequiredDocument{{Kind: "cv", Label: "CV", Required: true}}),
		Facts:            &facts,
		HowToApply:       new(db.NewJSON(how)),
		ContentHash:      &hash,
		Fingerprint:      &print,
	}
}

// contentHash starts with the parser's version, so postings read by an older
// one don't count as up to date.
func contentHash(l jobfeeds.Listing) string {
	h := sha256.New()
	for _, part := range []string{l.Title, l.Company, l.Location, l.WorkMode, l.Salary, l.URL, l.Body} {
		h.Write([]byte(part))
		h.Write([]byte{0})
	}

	return jobpost.Version + ":" + hex.EncodeToString(h.Sum(nil))
}

func readByThisParser(hash *string) bool {
	return hash != nil && strings.HasPrefix(*hash, jobpost.Version+":")
}

// fingerprint ignores case, spacing and punctuation, which boards change.
func fingerprint(l jobfeeds.Listing) string {
	plain := func(s string) string {
		return strings.Map(func(r rune) rune {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				return unicode.ToLower(r)
			}
			return -1
		}, s)
	}

	return plain(l.Company) + "|" + plain(l.Title)
}

func companyName(l jobfeeds.Listing) string { return truncate(strings.TrimSpace(l.Company), 254) }

// companiesOf finds or adds the listings' companies, returning their IDs by
// lowercase name, and fills in a logo or website Njia didn't have.
func companiesOf(ctx context.Context, listings []jobfeeds.Listing) (map[string]string, error) {
	wanted := map[string]models.Company{}
	for _, l := range listings {
		name := companyName(l)
		c := wanted[strings.ToLower(name)]
		c.Name = orDefault(c.Name, name)
		c.Logo = cmp.Or(c.Logo, optional(l.CompanyLogo))
		c.Website = cmp.Or(c.Website, optional(l.CompanyURL))
		wanted[strings.ToLower(name)] = c
	}
	names := slices.Sorted(maps.Keys(wanted))
	load := func() ([]models.Company, error) {
		return model.Query[models.Company]().WhereRaw("lower(name) in (?"+strings.Repeat(", ?", len(names)-1)+")", anys(names)...).OrderBy("created_at").Get(ctx)
	}
	found, err := load()
	if err != nil {
		return nil, err
	}

	ids := map[string]string{}
	for _, c := range found {
		key := strings.ToLower(c.Name)
		if ids[key] != "" {
			continue
		}
		ids[key] = c.ID
		values := db.Values{}
		if c.Logo == nil && wanted[key].Logo != nil {
			values["logo"] = wanted[key].Logo
		}
		if c.Website == nil && wanted[key].Website != nil {
			values["website"] = wanted[key].Website
		}
		if len(values) > 0 {
			if err := model.Update(ctx, &c, values); err != nil {
				return nil, err
			}
		}
	}
	var missing []models.Company
	for _, name := range names {
		if ids[name] == "" {
			missing = append(missing, wanted[name])
		}
	}
	if len(missing) == 0 {
		return ids, nil
	}
	// Another board's crawl may add the same company at the same moment.
	if _, err := model.Upsert(ctx, missing, []string{"name"}, "updated_at"); err != nil {
		return nil, err
	}
	if found, err = load(); err != nil {
		return nil, err
	}
	for _, c := range found {
		if key := strings.ToLower(c.Name); ids[key] == "" {
			ids[key] = c.ID
		}
	}

	return ids, nil
}

func anys(items []string) []any {
	out := make([]any, len(items))
	for i, item := range items {
		out[i] = item
	}

	return out
}

func optional(s string) *string {
	if s = strings.TrimSpace(s); s == "" {
		return nil
	}

	return &s
}

func orDefault(s, fallback string) string {
	if s = strings.TrimSpace(s); s == "" {
		return fallback
	}

	return s
}
