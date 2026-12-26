package jobfeeds

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"

	"go.laravel.com/httpclient"
)

// opening is a job on an employer's own hiring page.
type opening struct{ title, location, form string }

var (
	companyEnding = regexp.MustCompile(`(?i)[,.]?\s+(inc|llc|ltd|limited|gmbh|corp|co|plc)\.?$`)
	notInSlug     = regexp.MustCompile(`[^a-z0-9]+`)
	remoteInTitle = regexp.MustCompile(`(?i)\bremote\b`)
	placeSplit    = regexp.MustCompile(`[,;·/|]| - `)
)

// EmployersForm looks for a job a board advertises on the employer's own
// hiring page, and returns its application form, or empty. Greenhouse, Lever
// and Ashby publish those lists for anyone to read. Only the same title at the
// same company counts, and only when it's clear which opening is meant.
func EmployersForm(ctx context.Context, company, title, location string) string {
	name := strings.ToLower(companyEnding.ReplaceAllString(strings.TrimSpace(company), ""))
	slugs := []string{notInSlug.ReplaceAllString(name, "")}
	if dashed := strings.Trim(notInSlug.ReplaceAllString(name, "-"), "-"); dashed != slugs[0] {
		slugs = append(slugs, dashed)
	}
	if len(slugs[0]) < 3 || plainTitle(title) == "" {
		return ""
	}

	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	readers := []func(context.Context, string) []opening{greenhouseOpenings, leverOpenings, ashbyOpenings}
	lists := make([][]opening, len(slugs)*len(readers))
	var wg sync.WaitGroup
	for i, slug := range slugs {
		for j, read := range readers {
			wg.Go(func() { lists[i*len(readers)+j] = read(ctx, slug) })
		}
	}
	wg.Wait()

	for _, list := range lists {
		var same, near []opening
		for _, o := range list {
			if o.form != "" && plainTitle(o.title) == plainTitle(title) {
				same = append(same, o)
				if sharesPlace(o.location, location) {
					near = append(near, o)
				}
			}
		}
		if len(near) > 0 {
			return near[0].form
		}
		if len(same) == 1 {
			return same[0].form
		}
	}

	return ""
}

func plainTitle(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, remoteInTitle.ReplaceAllString(s, ""))
}

func sharesPlace(a, b string) bool {
	a = strings.ToLower(a)
	for _, part := range placeSplit.Split(strings.ToLower(b), -1) {
		part = strings.TrimSpace(remoteWord.ReplaceAllString(part, ""))
		if len(part) > 3 && strings.Contains(a, part) {
			return true
		}
	}

	return false
}

// openings reads one list. Most companies aren't on most services, so a miss
// isn't an error.
func openings[T any](ctx context.Context, address string) (body T) {
	res, err := httpclient.UserAgent(userAgent).Timeout(8*time.Second).Get(ctx, address)
	if err != nil {
		return body
	}
	body, _ = res.JSON[T]()

	return body
}

func greenhouseOpenings(ctx context.Context, slug string) []opening {
	var found []opening
	for _, j := range openings[struct {
		Jobs []struct {
			ID       int64  `json:"id"`
			Title    string `json:"title"`
			URL      string `json:"absolute_url"`
			Location struct {
				Name string `json:"name"`
			} `json:"location"`
		} `json:"jobs"`
	}](ctx, "https://boards-api.greenhouse.io/v1/boards/"+slug+"/jobs").Jobs {
		form := j.URL
		// Some send people to their own site, where the form is hard to find.
		if !strings.Contains(form, "greenhouse.io/") {
			form = fmt.Sprintf("https://boards.greenhouse.io/embed/job_app?for=%s&token=%d", slug, j.ID)
		}
		found = append(found, opening{j.Title, j.Location.Name, form})
	}

	return found
}

func leverOpenings(ctx context.Context, slug string) []opening {
	var found []opening
	for _, j := range openings[[]struct {
		Text       string `json:"text"`
		ApplyURL   string `json:"applyUrl"`
		Categories struct {
			Location  string   `json:"location"`
			Locations []string `json:"allLocations"`
		} `json:"categories"`
	}](ctx, "https://api.lever.co/v0/postings/"+slug+"?mode=json") {
		found = append(found, opening{j.Text, placesOf(j.Categories.Location, j.Categories.Locations), j.ApplyURL})
	}

	return found
}

func ashbyOpenings(ctx context.Context, slug string) []opening {
	var found []opening
	for _, j := range openings[struct {
		Jobs []struct {
			Title    string `json:"title"`
			Location string `json:"location"`
			ApplyURL string `json:"applyUrl"`
		} `json:"jobs"`
	}](ctx, "https://api.ashbyhq.com/posting-api/job-board/"+slug).Jobs {
		found = append(found, opening{j.Title, j.Location, j.ApplyURL})
	}

	return found
}

// AdvertOn reads the job a web page advertises, if it says so in the way
// search engines read.
func AdvertOn(page, link string) (Listing, bool) { return jobPosting(page, link) }
