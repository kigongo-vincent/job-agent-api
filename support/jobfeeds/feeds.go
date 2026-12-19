package jobfeeds

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Remotive searches remotive.com once per term.
func Remotive(ctx context.Context, v *Visit) ([]Listing, error) {
	type response struct {
		Jobs []struct {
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
		} `json:"jobs"`
	}
	var listings []Listing
	for _, term := range v.Terms {
		body, err := decode[response](ctx, v, "https://remotive.com/api/remote-jobs?limit=50&search="+url.QueryEscape(term))
		if errors.Is(err, errUnchanged) {
			continue
		}
		if err != nil {
			return listings, fmt.Errorf("remotive: %w", err)
		}
		for _, j := range body.Jobs {
			posted, _ := time.Parse("2006-01-02T15:04:05", j.PublicationDate)
			listings = append(listings, Listing{
				Source: "Remotive", ExternalID: strconv.Itoa(j.ID), Title: j.Title, Company: j.CompanyName, CompanyLogo: j.CompanyLogo,
				Location: j.CandidateRequiredLocation, Salary: j.Salary, URL: j.URL, Body: j.Description, Tags: j.Tags, PostedAt: posted,
			})
		}
	}

	return listings, nil
}

// RemoteOK reads remoteok.com's whole feed. Its terms ask that listings link
// back to it, which the apply URL does.
func RemoteOK(ctx context.Context, v *Visit) ([]Listing, error) {
	// The first element is a legal notice, not a job, so every field is optional.
	body, err := decode[[]struct {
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
	}](ctx, v, "https://remoteok.com/api")
	if errors.Is(err, errUnchanged) {
		return nil, nil
	}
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
			Source: "RemoteOK", ExternalID: j.ID, Title: undouble(j.Position), Company: undouble(j.Company), CompanyLogo: j.CompanyLogo,
			Location: undouble(j.Location), Salary: salary, URL: j.URL, Body: undouble(j.Description), Tags: j.Tags, PostedAt: time.Unix(j.Epoch, 0).UTC(),
		})
	}

	return listings, nil
}

// Arbeitnow reads the first page of arbeitnow.com, keeping remote roles only.
func Arbeitnow(ctx context.Context, v *Visit) ([]Listing, error) {
	body, err := decode[struct {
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
	}](ctx, v, "https://www.arbeitnow.com/api/job-board-api")
	if errors.Is(err, errUnchanged) {
		return nil, nil
	}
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
			Location: j.Location, URL: j.URL, Body: j.Description, Tags: j.Tags, PostedAt: time.Unix(j.CreatedAt, 0).UTC(),
		})
	}

	return listings, nil
}

// Himalayas reads himalayas.app's newest listings. Its terms ask that listings
// link to the job's Himalayas page, so the URL is the guid, not the apply link.
func Himalayas(ctx context.Context, v *Visit) ([]Listing, error) {
	type response struct {
		Jobs []struct {
			Title                string   `json:"title"`
			CompanyName          string   `json:"companyName"`
			CompanyLogo          string   `json:"companyLogo"`
			MinSalary            any      `json:"minSalary"`
			MaxSalary            any      `json:"maxSalary"`
			Currency             string   `json:"currency"`
			LocationRestrictions []string `json:"locationRestrictions"`
			Categories           []string `json:"categories"`
			Description          string   `json:"description"`
			PubDate              any      `json:"pubDate"`
			GUID                 string   `json:"guid"`
		} `json:"jobs"`
	}
	var listings []Listing
	for offset := 0; offset < 100; offset += 20 {
		body, err := decode[response](ctx, v, fmt.Sprintf("https://himalayas.app/jobs/api?limit=20&offset=%d", offset))
		if errors.Is(err, errUnchanged) {
			continue
		}
		if err != nil {
			return listings, fmt.Errorf("himalayas: %w", err)
		}
		for _, j := range body.Jobs {
			salary := ""
			if lo, hi := number(j.MinSalary), number(j.MaxSalary); hi > 0 {
				salary = fmt.Sprintf("%s %dk – %dk a year", orDefault(j.Currency, "USD"), int(lo)/1000, int(hi)/1000)
			}
			listings = append(listings, Listing{
				Source: "Himalayas", ExternalID: j.GUID, Title: j.Title, Company: j.CompanyName, CompanyLogo: j.CompanyLogo,
				Location: remoteIn(j.LocationRestrictions), Salary: salary, URL: j.GUID, Body: j.Description,
				Tags: j.Categories, PostedAt: time.Unix(int64(number(j.PubDate)), 0).UTC(),
			})
		}
		if len(body.Jobs) < 20 {
			break
		}
	}

	return listings, nil
}

// Jobicy searches jobicy.com once per term.
func Jobicy(ctx context.Context, v *Visit) ([]Listing, error) {
	type response struct {
		Jobs []struct {
			ID             any      `json:"id"`
			URL            string   `json:"url"`
			JobTitle       string   `json:"jobTitle"`
			CompanyName    string   `json:"companyName"`
			CompanyLogo    string   `json:"companyLogo"`
			JobIndustry    []string `json:"jobIndustry"`
			JobGeo         string   `json:"jobGeo"`
			JobDescription string   `json:"jobDescription"`
			PubDate        string   `json:"pubDate"`
		} `json:"jobs"`
	}
	var listings []Listing
	for _, term := range v.Terms {
		body, err := decode[response](ctx, v, "https://jobicy.com/api/v2/remote-jobs?count=50&tag="+url.QueryEscape(term))
		if errors.Is(err, errUnchanged) {
			continue
		}
		if err != nil {
			return listings, fmt.Errorf("jobicy: %w", err)
		}
		for _, j := range body.Jobs {
			posted, _ := time.Parse(time.RFC3339, j.PubDate)
			listings = append(listings, Listing{
				Source: "Jobicy", ExternalID: fmt.Sprint(j.ID), Title: PlainText(j.JobTitle), Company: PlainText(j.CompanyName), CompanyLogo: j.CompanyLogo,
				Location: "Remote · " + orDefault(j.JobGeo, "Anywhere"), URL: j.URL, Body: j.JobDescription, Tags: j.JobIndustry, PostedAt: posted,
			})
		}
	}

	return listings, nil
}

// WorkingNomads reads workingnomads.com's public feed of recent jobs.
func WorkingNomads(ctx context.Context, v *Visit) ([]Listing, error) {
	body, err := decode[[]struct {
		URL         string `json:"url"`
		Title       string `json:"title"`
		Description string `json:"description"`
		CompanyName string `json:"company_name"`
		Tags        string `json:"tags"`
		Location    string `json:"location"`
		PubDate     string `json:"pub_date"`
	}](ctx, v, "https://www.workingnomads.com/api/exposed_jobs/")
	if errors.Is(err, errUnchanged) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("working nomads: %w", err)
	}
	var listings []Listing
	for _, j := range body {
		posted, _ := time.Parse(time.RFC3339, j.PubDate)
		listings = append(listings, Listing{
			Source: "Working Nomads", ExternalID: j.URL, Title: j.Title, Company: j.CompanyName,
			Location: "Remote · " + orDefault(j.Location, "Anywhere"), URL: j.URL, Body: j.Description,
			Tags: splitTags(j.Tags), PostedAt: posted,
		})
	}

	return listings, nil
}

var (
	wwrCategories = []string{"remote-programming-jobs", "remote-devops-sysadmin-jobs"}
	// Every advert there opens with the company's logo, head office and website.
	wwrLogo    = regexp.MustCompile(`^\s*<img src="([^"]+)"`)
	wwrCompany = regexp.MustCompile(`(?s)<p>\s*<strong>Headquarters:</strong>.*?</p>`)
	wwrWebsite = regexp.MustCompile(`<strong>URL:</strong>\s*<a href="([^"]+)"`)
)

// WeWorkRemotely reads the RSS feeds of weworkremotely.com's tech categories.
// Titles there read "Company: Role".
func WeWorkRemotely(ctx context.Context, v *Visit) ([]Listing, error) {
	var listings []Listing
	for _, category := range wwrCategories {
		items, err := rss(ctx, v, "https://weworkremotely.com/categories/"+category+".rss")
		if err != nil {
			return listings, fmt.Errorf("we work remotely: %w", err)
		}
		for _, it := range items {
			company, title, ok := strings.Cut(it.Title, ": ")
			if !ok {
				continue
			}
			listing := Listing{
				Source: "We Work Remotely", ExternalID: orDefault(it.GUID, it.Link), Title: title, Company: company,
				Location: "Remote · " + orDefault(it.Region, "Anywhere"), URL: it.Link, Tags: it.Categories, PostedAt: it.posted(),
			}
			if m := wwrLogo.FindStringSubmatch(it.Description); m != nil {
				listing.CompanyLogo = strings.ReplaceAll(m[1], "&amp;", "&")
			}
			intro := wwrCompany.FindString(it.Description)
			if m := wwrWebsite.FindStringSubmatch(intro); m != nil {
				listing.CompanyURL = m[1]
			}
			listing.Body = strings.Replace(it.Description, intro, "", 1)
			listings = append(listings, listing)
		}
	}

	return listings, nil
}

type rssItem struct {
	Title       string   `xml:"title"`
	Link        string   `xml:"link"`
	GUID        string   `xml:"guid"`
	PubDate     string   `xml:"pubDate"`
	Region      string   `xml:"region"`
	Categories  []string `xml:"category"`
	Description string   `xml:"description"`
}

func (it rssItem) posted() time.Time {
	t, err := time.Parse(time.RFC1123Z, strings.TrimSpace(it.PubDate))
	if err != nil {
		t, _ = time.Parse(time.RFC1123, strings.TrimSpace(it.PubDate))
	}

	return t.UTC()
}

// rss reads a feed's items; there are none if it hasn't changed.
func rss(ctx context.Context, v *Visit, url string) ([]rssItem, error) {
	res, err := v.feed(ctx, url)
	if errors.Is(err, errUnchanged) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var doc struct {
		Items []rssItem `xml:"channel>item"`
	}
	if err := xml.Unmarshal(res.Body, &doc); err != nil {
		v.partial = true
		return nil, err
	}

	return doc.Items, nil
}
