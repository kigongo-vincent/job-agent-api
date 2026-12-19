package actions

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/support/jobfeeds"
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

func importListing(ctx context.Context, listing jobfeeds.Listing) (bool, error) {
	if listing.ExternalID == "" || listing.Title == "" || listing.Company == "" || listing.URL == "" {
		return false, nil
	}
	exists, err := model.Query[models.JobPosting]().WhereEq("source", listing.Source).WhereEq("external_id", listing.ExternalID).Exists(ctx)
	if err != nil || exists {
		return false, err
	}

	company, err := companyNamed(ctx, listing)
	if err != nil {
		return false, err
	}

	skills := listing.Tags
	if len(skills) > 8 {
		skills = skills[:8]
	}
	channel, email := "ats", ApplyEmail(listing.Summary)
	if email != nil {
		channel = "email"
	}
	summary := listing.Summary
	if runes := []rune(summary); len(runes) > 1200 {
		summary = string(runes[:1200]) + "…"
	}
	posting := models.JobPosting{
		CompanyID:        company.ID,
		Title:            listing.Title,
		Location:         orDefault(listing.Location, "Remote"),
		WorkMode:         orDefault(listing.WorkMode, "remote"),
		Salary:           optional(listing.Salary),
		Source:           listing.Source,
		ExternalID:       &listing.ExternalID,
		Channel:          channel,
		ApplyEmail:       email,
		ApplyURL:         &listing.URL,
		PostedAt:         listing.PostedAt,
		Summary:          summary,
		Responsibilities: db.NewJSON([]string{}),
		Requirements:     db.NewJSON([]string{}),
		Benefits:         db.NewJSON([]string{}),
		Skills:           db.NewJSON(orEmpty(skills)),
		Flags:            db.NewJSON([]string{}),
		Questions:        db.NewJSON([]models.DraftQuestion{}),
		Documents:        db.NewJSON([]models.RequiredDocument{{Kind: "cv", Label: "CV", Required: true}}),
	}
	if err := model.Create(ctx, &posting); err != nil {
		return false, fmt.Errorf("saving %s listing %s: %w", listing.Source, listing.ExternalID, err)
	}

	return true, MatchPosting(ctx, posting)
}

func companyNamed(ctx context.Context, listing jobfeeds.Listing) (models.Company, error) {
	company, err := model.Query[models.Company]().WhereRaw("lower(name) = lower(?)", listing.Company).First(ctx)
	if err == nil || !db.IsNotFound(err) {
		return company, err
	}
	company = models.Company{Name: listing.Company, Logo: optional(listing.CompanyLogo)}

	return company, model.Create(ctx, &company)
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
