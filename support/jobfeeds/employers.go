package jobfeeds

import (
	"context"
	"errors"
	"fmt"
	"html"
	"regexp"
	"slices"
	"strings"
	"time"

	"app/support/markets"
)

// Direct are the services employers run their own hiring on. Their links open
// the application form itself, not a job board's advert.
var Direct = []string{"Greenhouse", "Lever", "Ashby"}

// employer is a company's job list on one of those services.
type employer struct{ slug, name, website string }

// Each was picked because it had jobs open to people in Africa or anywhere when
// it was added. A company that moves away only logs a warning.
var (
	greenhouseEmployers = []employer{
		{"canonical", "Canonical", "https://canonical.com"},
		{"oneacrefund", "One Acre Fund", "https://oneacrefund.org"},
		{"givedirectly", "GiveDirectly", "https://www.givedirectly.org"},
		{"moniepoint", "Moniepoint", "https://moniepoint.com"},
		{"thunes", "Thunes", "https://www.thunes.com"},
		{"consensys", "MetaMask", "https://metamask.io"},
		{"okx", "OKX", "https://www.okx.com"},
	}
	leverEmployers = []employer{
		{"toptal", "Toptal", "https://www.toptal.com"},
		{"octoenergy", "Octopus Energy", "https://octopus.energy"},
	}
	ashbyEmployers = []employer{
		{"m-kopa", "M-KOPA", "https://www.m-kopa.com"},
		{"supabase", "Supabase", "https://supabase.com"},
		{"oyster", "Oyster", "https://www.oysterhr.com"},
		{"clickhouse", "ClickHouse", "https://clickhouse.com"},
		{"camunda", "Camunda", "https://camunda.com"},
		{"livekit", "LiveKit", "https://livekit.io"},
	}
)

// Greenhouse reads employers' job lists on greenhouse.io.
func Greenhouse(ctx context.Context, v *Visit) ([]Listing, error) {
	type response struct {
		Jobs []struct {
			ID       int64  `json:"id"`
			Title    string `json:"title"`
			URL      string `json:"absolute_url"`
			Content  string `json:"content"`
			Updated  string `json:"updated_at"`
			Location struct {
				Name string `json:"name"`
			} `json:"location"`
			Departments []struct {
				Name string `json:"name"`
			} `json:"departments"`
		} `json:"jobs"`
	}

	return eachEmployer(ctx, v, greenhouseEmployers, func(e employer) ([]Listing, error) {
		body, err := decode[response](ctx, v, "https://boards-api.greenhouse.io/v1/boards/"+e.slug+"/jobs?content=true")
		var listings []Listing
		for _, j := range body.Jobs {
			posted, _ := time.Parse(time.RFC3339, j.Updated)
			var tags []string
			for _, d := range j.Departments {
				tags = append(tags, d.Name)
			}
			listings = append(listings, Listing{
				Source: "Greenhouse", ExternalID: fmt.Sprintf("%s/%d", e.slug, j.ID), Title: j.Title, URL: j.URL,
				Location: j.Location.Name, WorkMode: workModeOf("", false, j.Location.Name),
				// The advert arrives escaped once more than usual.
				Body: html.UnescapeString(j.Content), Tags: tags, PostedAt: posted,
			})
		}
		return listings, err
	})
}

// Lever reads employers' job lists on lever.co.
func Lever(ctx context.Context, v *Visit) ([]Listing, error) {
	type posting struct {
		ID          string `json:"id"`
		Text        string `json:"text"`
		ApplyURL    string `json:"applyUrl"`
		CreatedAt   int64  `json:"createdAt"`
		Workplace   string `json:"workplaceType"`
		Description string `json:"description"`
		Additional  string `json:"additional"`
		Lists       []struct {
			Text    string `json:"text"`
			Content string `json:"content"`
		} `json:"lists"`
		Categories struct {
			Team      string   `json:"team"`
			Location  string   `json:"location"`
			Locations []string `json:"allLocations"`
		} `json:"categories"`
	}

	return eachEmployer(ctx, v, leverEmployers, func(e employer) ([]Listing, error) {
		body, err := decode[[]posting](ctx, v, "https://api.lever.co/v0/postings/"+e.slug+"?mode=json")
		var listings []Listing
		for _, j := range body {
			advert := j.Description
			for _, l := range j.Lists {
				advert += "<h3>" + l.Text + "</h3><ul>" + l.Content + "</ul>"
			}
			where := placesOf(j.Categories.Location, j.Categories.Locations)
			listings = append(listings, Listing{
				Source: "Lever", ExternalID: j.ID, Title: j.Text, URL: j.ApplyURL,
				Location: where, WorkMode: workModeOf(j.Workplace, false, where),
				Body: advert + j.Additional, Tags: nonEmpty(j.Categories.Team), PostedAt: time.UnixMilli(j.CreatedAt).UTC(),
			})
		}
		return listings, err
	})
}

// Ashby reads employers' job lists on ashbyhq.com.
func Ashby(ctx context.Context, v *Visit) ([]Listing, error) {
	type response struct {
		Jobs []struct {
			ID          string `json:"id"`
			Title       string `json:"title"`
			Department  string `json:"department"`
			Team        string `json:"team"`
			Location    string `json:"location"`
			Remote      bool   `json:"isRemote"`
			Workplace   string `json:"workplaceType"`
			Listed      *bool  `json:"isListed"`
			ApplyURL    string `json:"applyUrl"`
			Description string `json:"descriptionHtml"`
			Published   string `json:"publishedAt"`
			Secondary   []struct {
				Location string `json:"location"`
			} `json:"secondaryLocations"`
		} `json:"jobs"`
	}

	return eachEmployer(ctx, v, ashbyEmployers, func(e employer) ([]Listing, error) {
		body, err := decode[response](ctx, v, "https://api.ashbyhq.com/posting-api/job-board/"+e.slug)
		var listings []Listing
		for _, j := range body.Jobs {
			if j.Listed != nil && !*j.Listed {
				continue
			}
			var others []string
			for _, s := range j.Secondary {
				others = append(others, s.Location)
			}
			where := placesOf(j.Location, others)
			posted, _ := time.Parse(time.RFC3339, j.Published)
			listings = append(listings, Listing{
				Source: "Ashby", ExternalID: j.ID, Title: j.Title, URL: j.ApplyURL,
				Location: where, WorkMode: workModeOf(j.Workplace, j.Remote, where),
				Body: j.Description, Tags: nonEmpty(j.Department, j.Team), PostedAt: posted,
			})
		}
		return listings, err
	})
}

// eachEmployer reads one company at a time and keeps the jobs someone in a
// country Njia covers could take. One company failing doesn't stop the rest.
func eachEmployer(ctx context.Context, v *Visit, employers []employer, read func(employer) ([]Listing, error)) ([]Listing, error) {
	var kept []Listing
	var failed []error
	for _, e := range employers {
		listings, err := read(e)
		if ctx.Err() != nil {
			return kept, ctx.Err()
		}
		if err != nil && !errors.Is(err, errUnchanged) {
			failed = append(failed, fmt.Errorf("%s: %w", e.name, err))
		}
		for _, l := range listings {
			if l.WorkMode != "remote" && !inMarkets(l.Location) {
				continue
			}
			l.Title, l.Company, l.CompanyURL = strings.TrimSpace(l.Title), e.name, e.website
			l.Location = strings.ReplaceAll(l.Location, ";", ",")
			if l.WorkMode == "remote" {
				// Plain "Remote" doesn't say from where, so neither does Njia.
				l.Location = strings.TrimSuffix("Remote · "+remoteWord.ReplaceAllString(l.Location, ""), " · ")
			}
			kept = append(kept, l)
		}
	}

	return kept, errors.Join(failed...)
}

var (
	remoteWord = regexp.MustCompile(`(?i)^\s*remote\b[\s,:·–-]*`)
	fromHome   = regexp.MustCompile(`(?i)\b(remote|home.?based|worldwide|anywhere)\b`)
	partOffice = regexp.MustCompile(`(?i)\bhybrid\b`)
)

// workModeOf trusts what the service says, then the words in the location.
func workModeOf(workplace string, remote bool, location string) string {
	switch strings.ToLower(workplace) {
	case "remote":
		return "remote"
	case "hybrid":
		return "hybrid"
	case "onsite", "on-site":
		return "onsite"
	}
	switch {
	case remote, fromHome.MatchString(location):
		return "remote"
	case partOffice.MatchString(location):
		return "hybrid"
	}

	return "onsite"
}

func placesOf(first string, others []string) string {
	places := []string{}
	for _, p := range append([]string{first}, others...) {
		if p = strings.TrimSpace(p); p != "" && !slices.Contains(places, p) {
			places = append(places, p)
		}
	}

	return strings.Join(places, ", ")
}

func inMarkets(location string) bool {
	return slices.ContainsFunc(markets.Countries, func(c markets.Country) bool {
		return strings.Contains(location, c.Name) || strings.Contains(location, c.Capital)
	})
}
