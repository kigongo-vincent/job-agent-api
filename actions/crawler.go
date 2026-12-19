package actions

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/support/apierror"
	"app/support/jobfeeds"
	"app/support/jobpost"
)

var (
	ErrCrawlRunning  = apierror.New(http.StatusConflict, "crawl_running", "That board is already being crawled.")
	ErrUnknownSource = apierror.New(http.StatusUnprocessableEntity, "unknown_source", "There's no job board by that name.")
)

const (
	defaultEveryHours = 6
	maxLogLines       = 300
)

// CrawlerSettingsOf returns the crawler's settings, with every board the app
// knows about filled in.
func CrawlerSettingsOf(ctx context.Context) (models.CrawlerSettings, error) {
	settings, _, err := model.FirstOrCreate[models.CrawlerSettings](ctx,
		db.Values{"id": 1},
		db.Values{"extra_titles": db.NewJSON([]string{}), "sources": db.NewJSON(map[string]models.CrawlerSource{})},
	)
	if err != nil {
		return settings, fmt.Errorf("loading crawler settings: %w", err)
	}
	if settings.Sources.V == nil {
		settings.Sources.V = map[string]models.CrawlerSource{}
	}
	if settings.ExtraTitles.V == nil {
		settings.ExtraTitles.V = []string{}
	}
	for name := range jobfeeds.All {
		if _, ok := settings.Sources.V[name]; !ok {
			settings.Sources.V[name] = models.CrawlerSource{Enabled: true, EveryHours: defaultEveryHours}
		}
	}

	return settings, nil
}

// SourceNames lists the job boards in a stable order.
func SourceNames() []string {
	return slices.Sorted(maps.Keys(jobfeeds.All))
}

// CrawlTitles is every role the crawler looks for: what users search for plus
// the extra titles admins added.
func CrawlTitles(ctx context.Context, settings models.CrawlerSettings) ([]string, error) {
	titles, err := searchedTitles(ctx)
	if err != nil {
		return nil, err
	}
	for _, title := range settings.ExtraTitles.V {
		if title = strings.TrimSpace(title); title != "" && !slices.ContainsFunc(titles, func(t string) bool { return strings.EqualFold(t, title) }) {
			titles = append(titles, title)
		}
	}

	return titles, nil
}

// StartCrawl queues a run for one board. The caller dispatches the job that
// performs it.
func StartCrawl(ctx context.Context, source, trigger string) (models.CrawlerRun, error) {
	if _, ok := jobfeeds.All[source]; !ok {
		return models.CrawlerRun{}, ErrUnknownSource
	}
	active, err := model.Query[models.CrawlerRun]().WhereEq("source", source).WhereIn("status", models.CrawlActive).Exists(ctx)
	if err != nil {
		return models.CrawlerRun{}, err
	}
	if active {
		return models.CrawlerRun{}, ErrCrawlRunning
	}

	run := models.CrawlerRun{
		Source:  source,
		Trigger: trigger,
		Status:  models.CrawlQueued,
		Log:     db.NewJSON([]models.CrawlerLogLine{{At: date.Now(ctx), Text: "Queued (" + trigger + ")"}}),
	}

	return run, model.Create(ctx, &run)
}

// CancelCrawl stops a run: at once when it hasn't started, or at the worker's
// next check when it has.
func CancelCrawl(ctx context.Context, run *models.CrawlerRun) error {
	switch run.Status {
	case models.CrawlQueued:
		now := date.Now(ctx)
		return model.Update(ctx, run, db.Values{"status": models.CrawlCancelled, "finished_at": now, "log": db.NewJSON(appendLog(slices.Clone(run.Log.V), now, "Cancelled before it started", "warn"))})
	case models.CrawlRunning:
		return model.Update(ctx, run, db.Values{"status": models.CrawlCancelling, "log": db.NewJSON(appendLog(slices.Clone(run.Log.V), date.Now(ctx), "Stopping…", "warn"))})
	}

	return nil
}

// DueCrawls clears runs a dead worker left behind, then queues a run for every
// enabled board whose interval has passed. It returns the runs to dispatch.
func DueCrawls(ctx context.Context) ([]models.CrawlerRun, error) {
	now := date.Now(ctx)
	if _, err := db.Table("crawler_runs").
		WhereIn("status", []string{models.CrawlRunning, models.CrawlCancelling}).
		Where("updated_at", "<", now.Add(-15*time.Minute)).
		Update(ctx, db.Values{"status": models.CrawlFailed, "error": "Stopped unexpectedly", "finished_at": now}); err != nil {
		return nil, err
	}
	if _, err := db.Table("crawler_runs").
		WhereEq("status", models.CrawlQueued).
		Where("created_at", "<", now.Add(-time.Hour)).
		Update(ctx, db.Values{"status": models.CrawlFailed, "error": "No queue worker picked it up", "finished_at": now}); err != nil {
		return nil, err
	}

	settings, err := CrawlerSettingsOf(ctx)
	if err != nil || settings.Paused {
		return nil, err
	}
	var due []models.CrawlerRun
	for _, name := range SourceNames() {
		source := settings.Sources.V[name]
		if !source.Enabled {
			continue
		}
		next, err := NextCrawlAt(ctx, name, source)
		if err != nil {
			return due, err
		}
		if next.After(now) {
			continue
		}
		run, err := StartCrawl(ctx, name, "schedule")
		if errors.Is(err, ErrCrawlRunning) {
			continue
		}
		if err != nil {
			return due, err
		}
		due = append(due, run)
	}

	return due, nil
}

// NextCrawlAt is when the schedule next crawls a board: its interval after the
// last run started, or the zero time if it has never run.
func NextCrawlAt(ctx context.Context, name string, source models.CrawlerSource) (time.Time, error) {
	last, err := model.Query[models.CrawlerRun]().WhereEq("source", name).OrderByDesc("created_at").First(ctx)
	if db.IsNotFound(err) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, err
	}

	return last.CreatedAt.Add(time.Duration(max(source.EveryHours, 1)) * time.Hour), nil
}

// RunCrawl performs a queued run, saving progress and a log as it goes so the
// admin console can follow it live.
func RunCrawl(ctx context.Context, runID string) error {
	run, err := model.Query[models.CrawlerRun]().WhereEq("id", runID).First(ctx)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if run.Status != models.CrawlQueued {
		return nil
	}
	c := &crawl{ctx: ctx, run: &run}
	if err := c.save(db.Values{"status": models.CrawlRunning, "started_at": date.Now(ctx)}); err != nil {
		return err
	}

	err = c.perform(jobfeeds.All[run.Source])
	now := date.Now(ctx)
	switch {
	case errors.Is(err, errCancelled):
		c.log("Stopped by an admin", "warn")
		return c.save(db.Values{"status": models.CrawlCancelled, "finished_at": now})
	case err != nil:
		c.log(err.Error(), "error")
		return c.save(db.Values{"status": models.CrawlFailed, "error": err.Error(), "finished_at": now})
	}
	c.log("Done: "+plural(run.Imported, "new job"), "success")
	if err := c.save(db.Values{"status": models.CrawlSucceeded, "finished_at": now}); err != nil {
		return err
	}

	return nil
}

var errCancelled = errors.New("crawl cancelled")

type crawl struct {
	ctx context.Context
	run *models.CrawlerRun
}

func (c *crawl) perform(feed jobfeeds.Feed) error {
	settings, err := CrawlerSettingsOf(c.ctx)
	if err != nil {
		return err
	}
	titles, err := CrawlTitles(c.ctx, settings)
	if err != nil {
		return err
	}
	if len(titles) == 0 {
		c.log("No one is searching for a role yet, and there are no extra titles. Nothing to look for.", "warn")
		return nil
	}
	c.log("Looking for: " + strings.Join(titles, ", "))
	if err := c.save(nil); err != nil {
		return err
	}

	words := titleWords(titles)
	scope := crawlScope(titles)
	visit, trip, err := c.visit(titles, words, scope)
	if err != nil {
		return err
	}
	listings, readErr := feed(c.ctx, visit)
	if readErr != nil && len(listings) == 0 {
		return readErr
	}
	if readErr != nil {
		c.log("Some requests failed: "+readErr.Error(), "warn")
	}
	var fitting []jobfeeds.Listing
	seen := map[string]bool{}
	for _, listing := range listings {
		if !seen[listing.ExternalID] && trip.follows(listing.ExternalID, listing.Title) {
			seen[listing.ExternalID] = true
			fitting = append(fitting, listing)
		}
	}
	if len(listings) == 0 && visit.Unchanged() > 0 {
		c.log("Nothing on the board has changed since the last run")
	} else {
		c.log(fmt.Sprintf("Read %s; %d fit the roles", plural(len(listings), "listing"), len(fitting)))
	}
	if len(trip.passed) > 0 {
		c.log(fmt.Sprintf("Skipped %s already saved", plural(len(trip.passed), "job")))
	}
	if err := c.save(db.Values{"found": len(fitting) + len(trip.passed)}); err != nil {
		return err
	}

	var saved Saved
	for batch := range slices.Chunk(fitting, savedBatch) {
		if err := c.checkCancelled(); err != nil {
			return errors.Join(err, MatchNewJobs(c.ctx, c.run.Source, saved))
		}
		done, err := SaveListings(c.ctx, c.run.Source, batch)
		if err != nil {
			return err
		}
		saved.New = append(saved.New, done.New...)
		saved.Updated = append(saved.Updated, done.Updated...)
		for _, posting := range done.New {
			c.log("New: "+posting.Title, "success")
		}
		c.run.Imported = len(saved.New)
		if err := c.save(db.Values{"imported": c.run.Imported}); err != nil {
			return err
		}
	}
	if len(saved.Updated) > 0 {
		c.log("Refreshed " + plural(len(saved.Updated), "job") + " whose advert changed")
	}
	if err := MatchNewJobs(c.ctx, c.run.Source, saved); err != nil {
		return err
	}

	// Only a complete crawl counts as having seen the board.
	if pages := visit.Seen(); readErr == nil && len(pages) > 0 {
		last := models.CrawlerVisit{ID: c.run.Source, Scope: scope, Pages: db.NewJSON(pages)}
		_, err = model.Upsert(c.ctx, []models.CrawlerVisit{last}, []string{"id"}, "scope", "pages")
	}

	return err
}

// trip is what Njia already has from a board and what it's looking for there.
type trip struct {
	words []string
	// saved holds every posting from the board, true if it was read by this
	// version of the parser.
	saved map[string]bool
	// passed holds the saved postings whose pages weren't opened again.
	passed map[string]bool
}

// follows reports whether a listing matters: it fits a role someone wants, or
// it's already saved and should stay up to date.
func (t trip) follows(id, title string) bool {
	_, saved := t.saved[id]

	return saved || fits(title, t.words)
}

// opens reports whether a page board should open a job. Pages already read
// aren't opened again.
func (t trip) opens(id, title string) bool {
	if t.saved[id] {
		t.passed[id] = true
		return false
	}

	return t.follows(id, title)
}

// visit prepares a trip to the board.
func (c *crawl) visit(titles, words []string, scope string) (*jobfeeds.Visit, trip, error) {
	t := trip{words: words, saved: map[string]bool{}, passed: map[string]bool{}}
	rows, err := db.Table("job_postings").Select("id", "external_id", "content_hash").
		WhereEq("source", c.run.Source).WhereNotNull("external_id").Get[savedPosting](c.ctx)
	if err != nil {
		return nil, t, err
	}
	for _, row := range rows {
		t.saved[row.ExternalID] = readByThisParser(row.ContentHash)
	}
	visit := &jobfeeds.Visit{Terms: titles, Delay: jobfeeds.PoliteDelay, Wants: t.opens}

	last, err := model.Query[models.CrawlerVisit]().WhereEq("id", c.run.Source).First(c.ctx)
	if err != nil && !db.IsNotFound(err) {
		return nil, t, err
	}
	if err == nil && last.Scope == scope {
		visit.Last = last.Pages.V
	}

	return visit, t, nil
}

// crawlScope changes with the roles searched for and with how adverts are read.
// Either means a board must be read in full again, changed or not.
func crawlScope(titles []string) string {
	titles = slices.Sorted(slices.Values(titles))
	sum := sha256.Sum256([]byte(strings.ToLower(strings.Join(titles, "\n"))))

	return jobpost.Version + ":" + hex.EncodeToString(sum[:])
}

func (c *crawl) checkCancelled() error {
	status, err := model.Query[models.CrawlerRun]().WhereEq("id", c.run.ID).Pluck[string](c.ctx, "status")
	if err != nil {
		return err
	}
	if len(status) == 1 && status[0] == models.CrawlCancelling {
		return errCancelled
	}

	return nil
}

func (c *crawl) log(text string, kind ...string) {
	c.run.Log.V = appendLog(c.run.Log.V, date.Now(c.ctx), text, kind...)
}

// save writes values plus the log so far. It writes through the table rather
// than model.Update, which skips fields already changed on the struct.
func (c *crawl) save(values db.Values) error {
	if values == nil {
		values = db.Values{}
	}
	values["log"] = db.NewJSON(c.run.Log.V)
	values["updated_at"] = date.Now(c.ctx)
	_, err := db.Table("crawler_runs").WhereEq("id", c.run.ID).Update(c.ctx, values)

	return err
}

func appendLog(lines []models.CrawlerLogLine, at time.Time, text string, kind ...string) []models.CrawlerLogLine {
	line := models.CrawlerLogLine{At: at, Text: text}
	if len(kind) > 0 {
		line.Kind = kind[0]
	}
	lines = append(lines, line)
	if len(lines) > maxLogLines {
		lines = lines[len(lines)-maxLogLines:]
	}

	return lines
}

// StartEnabledCrawls queues a run for every enabled board that isn't already
// crawling, unless an admin paused the crawler. The caller dispatches them.
func StartEnabledCrawls(ctx context.Context, trigger string) ([]models.CrawlerRun, error) {
	settings, err := CrawlerSettingsOf(ctx)
	if err != nil || settings.Paused {
		return nil, err
	}
	var runs []models.CrawlerRun
	for _, name := range SourceNames() {
		if !settings.Sources.V[name].Enabled {
			continue
		}
		run, err := StartCrawl(ctx, name, trigger)
		if errors.Is(err, ErrCrawlRunning) {
			continue
		}
		if err != nil {
			return runs, err
		}
		runs = append(runs, run)
	}

	return runs, nil
}
