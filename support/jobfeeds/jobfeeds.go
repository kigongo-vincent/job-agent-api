// Package jobfeeds reads remote job listings from public job board APIs.
package jobfeeds

import (
	"context"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/httpclient"
)

// Listing is one opening as a board publishes it.
type Listing struct {
	Source      string
	ExternalID  string
	Title       string
	Company     string
	CompanyLogo string
	Location    string
	// WorkMode is remote unless the board says otherwise; local boards list
	// onsite roles.
	WorkMode string
	Salary   string
	URL      string
	Summary  string
	Tags     []string
	PostedAt time.Time
}

// Feed fetches listings for the given search terms. A feed may ignore terms
// it can't search by; the caller filters by title either way.
type Feed func(ctx context.Context, terms []string) ([]Listing, error)

// All lists every feed Njia reads.
var All = map[string]Feed{
	"Remotive":            Remotive,
	"RemoteOK":            RemoteOK,
	"Arbeitnow":           Arbeitnow,
	"Himalayas":           Himalayas,
	"Jobicy":              Jobicy,
	"Working Nomads":      WorkingNomads,
	"We Work Remotely":    WeWorkRemotely,
	"BrighterMonday":      BrighterMonday,
	"Great Uganda Jobs":   GreatUgandaJobs,
	"The Ugandan Jobline": UgandanJobline,
}

const userAgent = "Njia job finder (+https://njia.it)"

func client() *httpclient.Client {
	return httpclient.UserAgent(userAgent).AcceptJSON().Timeout(30 * time.Second)
}

// Remotive searches remotive.com once per term.
func Remotive(ctx context.Context, terms []string) ([]Listing, error) {
	type job struct {
		ID                        int      `json:"id"`
		URL                       string   `json:"url"`
		Title                     string   `json:"title"`
		CompanyName               string   `json:"company_name"`
		CompanyLogo               string   `json:"company_logo"`
		Tags                      []string `json:"tags"`
		PublicationDate           string   `json:"publication_date"`
		CandidateRequiredLocation string   `json:"candidate_required_location"`
		Salary                    string   `json:"salary"`
		Description               string   `json:"description"`
	}
	var listings []Listing
	for _, term := range terms {
		res, err := client().Get(ctx, "https://remotive.com/api/remote-jobs?limit=50&search="+url.QueryEscape(term))
		if err != nil {
			return listings, fmt.Errorf("remotive: %w", err)
		}
		if res.Failed() {
			return listings, fmt.Errorf("remotive: status %d", res.Status)
		}
		body, err := res.JSON[struct {
			Jobs []job `json:"jobs"`
		}]()
		if err != nil {
			return listings, fmt.Errorf("remotive: %w", err)
		}
		for _, j := range body.Jobs {
			posted, _ := time.Parse("2006-01-02T15:04:05", j.PublicationDate)
			listings = append(listings, Listing{
				Source: "Remotive", ExternalID: strconv.Itoa(j.ID), Title: j.Title, Company: j.CompanyName, CompanyLogo: j.CompanyLogo,
				Location: j.CandidateRequiredLocation, Salary: j.Salary, URL: j.URL, Summary: PlainText(j.Description), Tags: j.Tags, PostedAt: posted,
			})
		}
	}

	return listings, nil
}

// RemoteOK reads remoteok.com's whole feed. Its terms ask that listings link
// back to it, which the apply URL does.
func RemoteOK(ctx context.Context, _ []string) ([]Listing, error) {
	res, err := client().Get(ctx, "https://remoteok.com/api")
	if err != nil {
		return nil, fmt.Errorf("remoteok: %w", err)
	}
	if res.Failed() {
		return nil, fmt.Errorf("remoteok: status %d", res.Status)
	}
	// The first element is a legal notice, not a job, so every field is optional.
	body, err := res.JSON[[]struct {
		ID          string   `json:"id"`
		Epoch       int64    `json:"epoch"`
		Company     string   `json:"company"`
		CompanyLogo string   `json:"company_logo"`
		Position    string   `json:"position"`
		Tags        []string `json:"tags"`
		Description string   `json:"description"`
		Location    string   `json:"location"`
		SalaryMin   int      `json:"salary_min"`
		SalaryMax   int      `json:"salary_max"`
		URL         string   `json:"url"`
	}]()
	if err != nil {
		return nil, fmt.Errorf("remoteok: %w", err)
	}
	var listings []Listing
	for _, j := range body {
		if j.ID == "" || j.Position == "" {
			continue
		}
		salary := ""
		if j.SalaryMax > 0 {
			salary = fmt.Sprintf("$%dk – $%dk a year", j.SalaryMin/1000, j.SalaryMax/1000)
		}
		listings = append(listings, Listing{
			Source: "RemoteOK", ExternalID: j.ID, Title: j.Position, Company: j.Company, CompanyLogo: j.CompanyLogo,
			Location: j.Location, Salary: salary, URL: j.URL, Summary: PlainText(j.Description), Tags: j.Tags, PostedAt: time.Unix(j.Epoch, 0).UTC(),
		})
	}

	return listings, nil
}

// Arbeitnow reads the first page of arbeitnow.com, keeping remote roles only.
func Arbeitnow(ctx context.Context, _ []string) ([]Listing, error) {
	res, err := client().Get(ctx, "https://www.arbeitnow.com/api/job-board-api")
	if err != nil {
		return nil, fmt.Errorf("arbeitnow: %w", err)
	}
	if res.Failed() {
		return nil, fmt.Errorf("arbeitnow: status %d", res.Status)
	}
	body, err := res.JSON[struct {
		Data []struct {
			Slug        string   `json:"slug"`
			CompanyName string   `json:"company_name"`
			Title       string   `json:"title"`
			Description string   `json:"description"`
			Remote      bool     `json:"remote"`
			URL         string   `json:"url"`
			Tags        []string `json:"tags"`
			Location    string   `json:"location"`
			CreatedAt   int64    `json:"created_at"`
		} `json:"data"`
	}]()
	if err != nil {
		return nil, fmt.Errorf("arbeitnow: %w", err)
	}
	var listings []Listing
	for _, j := range body.Data {
		if !j.Remote {
			continue
		}
		listings = append(listings, Listing{
			Source: "Arbeitnow", ExternalID: j.Slug, Title: j.Title, Company: j.CompanyName,
			Location: j.Location, URL: j.URL, Summary: PlainText(j.Description), Tags: j.Tags, PostedAt: time.Unix(j.CreatedAt, 0).UTC(),
		})
	}

	return listings, nil
}

var (
	tags   = regexp.MustCompile(`<[^>]*>`)
	blocks = regexp.MustCompile(`(?i)</(p|div|li|h[1-6])>|<br\s*/?>`)
	spaces = regexp.MustCompile(`[ \t]+`)
	breaks = regexp.MustCompile(`\n\s*\n+`)
)

// PlainText turns a listing's HTML description into readable text. Some boards
// escape their HTML once more, so it unescapes before stripping tags.
func PlainText(s string) string {
	s = html.UnescapeString(s)
	s = blocks.ReplaceAllString(s, "\n")
	s = html.UnescapeString(tags.ReplaceAllString(s, ""))
	s = spaces.ReplaceAllString(s, " ")
	s = breaks.ReplaceAllString(s, "\n\n")

	return strings.TrimSpace(s)
}
