package jobfeeds

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"regexp"
	"strings"
	"time"
)

var brighterMondayListing = regexp.MustCompile(`href="(https://www\.brightermonday\.co\.ug/listings/([a-z0-9-]+)-[a-z0-9]+)"`)

// BrighterMonday reads the brightermonday.co.ug categories that cover the roles
// wanted. The board's robots.txt disallows search URLs, so it reads each
// category's first page. Links there end in the job's title and a short code.
func BrighterMonday(ctx context.Context, v *Visit) ([]Listing, error) {
	const jobs = "https://www.brightermonday.co.ug/jobs"
	pages := pagesFor(v.Terms, func(f field) []string { return f.brighterMonday }, func(c string) string { return jobs + "/" + c }, jobs)
	var links []link
	var failed error
	for _, address := range pages {
		page, err := v.page(ctx, address)
		if err != nil {
			failed = errors.Join(failed, fmt.Errorf("brightermonday: %w", err))
			continue
		}
		for _, m := range brighterMondayListing.FindAllStringSubmatch(page, -1) {
			links = append(links, link{m[1], strings.ReplaceAll(m[2], "-", " ")})
		}
	}

	return v.openAfter(failed)(ctx, links, func(page string, l link) (Listing, bool) {
		listing, ok := jobPosting(page, l.url)
		listing.Source = "BrighterMonday"
		listing.Title = calmCaps(listing.Title)
		return listing, ok
	})
}

// greatUgandaJobsNewest lists the board's jobs of every kind, newest first. The
// site renders on the server, so each job page carries schema.org microdata.
const greatUgandaJobsNewest = "https://www.greatugandajobs.com/job-categories/newest-jobs"

var (
	greatUgandaJobsListing = regexp.MustCompile(`class="jobtitle" href="(/job-categories/job-detail/[^"]+)">([^<]*)`)
	microdataField         = regexp.MustCompile(`itemprop='(\w+)'[^>]*>([^<]*)</div>`)
	// How to apply is shown on the page but left out of its microdata.
	greatUgandaJobsApply = regexp.MustCompile(`(?s)<strong>Job application procedure</strong>(.*?)<a href=['"]/jobs['"]`)
	microdataDescription = regexp.MustCompile(`(?s)itemprop='description'[^>]*>(.*?)<div itemprop='`)
)

// GreatUgandaJobs reads the newest page of each greatugandajobs.com category
// that covers the roles wanted, then the pages of the new jobs, within its
// robots.txt.
func GreatUgandaJobs(ctx context.Context, v *Visit) ([]Listing, error) {
	pages := pagesFor(v.Terms, func(f field) []string { return f.greatUganda }, func(c string) string { return greatUgandaJobsNewest + "/category-" + c }, greatUgandaJobsNewest)
	var links []link
	var failed error
	for _, address := range pages {
		res, err := v.feed(ctx, address)
		if errors.Is(err, errUnchanged) {
			continue
		}
		if err != nil {
			failed = errors.Join(failed, fmt.Errorf("great uganda jobs: %w", err))
			continue
		}
		for _, m := range greatUgandaJobsListing.FindAllStringSubmatch(string(res.Body), -1) {
			title, _, _ := strings.Cut(html.UnescapeString(m[2]), " job at ")
			links = append(links, link{"https://www.greatugandajobs.com" + m[1], title})
		}
	}

	return v.openAfter(failed)(ctx, links, func(page string, l link) (Listing, bool) {
		listing, ok := microdataPosting(page, l.url)
		listing.Source = "Great Uganda Jobs"
		if m := greatUgandaJobsApply.FindStringSubmatch(page); m != nil {
			listing.Body += "<h3>Job application procedure</h3>" + m[1]
		}
		return listing, ok
	})
}

// UgandanJobline reads the theugandanjobline.com feeds that cover the roles
// wanted, whose titles read "Role Jobs – Company". A feed only teases each job,
// so the new ones are read from their own pages.
func UgandanJobline(ctx context.Context, v *Visit) ([]Listing, error) {
	const site = "https://theugandanjobline.com"
	pages := pagesFor(v.Terms, func(f field) []string { return f.jobline }, func(c string) string { return site + "/category/" + c + "/feed" }, site+"/feed")
	var items []rssItem
	var failed error
	for _, address := range pages {
		found, err := rss(ctx, v, address)
		if err != nil {
			failed = errors.Join(failed, fmt.Errorf("ugandan jobline: %w", err))
			continue
		}
		items = append(items, found...)
	}
	var links []link
	teasers := map[string]Listing{}
	for _, it := range items {
		title, company := splitLast(PlainText(it.Title), " – ")
		if company == "" {
			continue
		}
		title = strings.TrimSuffix(title, " Jobs")
		links = append(links, link{it.Link, title})
		teasers[it.Link] = Listing{
			Source: "The Ugandan Jobline", ExternalID: orDefault(it.GUID, it.Link), Title: title, Company: company,
			Location: "Uganda", WorkMode: "onsite", URL: it.Link, Body: it.Description, PostedAt: it.posted(),
		}
	}

	return v.openAfter(failed)(ctx, links, func(page string, l link) (Listing, bool) {
		listing := teasers[l.url]
		if full, ok := jobPosting(page, l.url); ok && full.Body != "" {
			listing.Body, listing.Salary, listing.Deadline = full.Body, full.Salary, full.Deadline
			listing.Location, listing.WorkMode = full.Location, full.WorkMode
		}
		return listing, true
	})
}

var ldJSON = regexp.MustCompile(`(?s)<script[^>]*type="application/ld\+json"[^>]*>(.*?)</script>`)

// jobPosting reads a page's schema.org JobPosting, following the @id links
// some pages use for the employer and the address.
func jobPosting(page, link string) (Listing, bool) {
	for _, m := range ldJSON.FindAllStringSubmatch(page, -1) {
		var doc any
		if json.Unmarshal([]byte(m[1]), &doc) != nil {
			continue
		}
		nodes := nodesOf(doc)
		byID := map[string]map[string]any{}
		for _, node := range nodes {
			if id := text(node["@id"]); id != "" {
				byID[id] = node
			}
		}
		resolve := func(v any) map[string]any {
			if list, ok := v.([]any); ok && len(list) > 0 {
				v = list[0]
			}
			node, _ := v.(map[string]any)
			if found := byID[text(node["@id"])]; found != nil {
				return found
			}
			return node
		}
		for _, node := range nodes {
			if text(node["@type"]) != "JobPosting" {
				continue
			}
			org := resolve(node["hiringOrganization"])
			address := resolve(resolve(node["jobLocation"])["address"])
			listing := Listing{
				ExternalID: link, Title: PlainText(text(node["title"])), Company: PlainText(text(org["name"])), CompanyLogo: text(org["logo"]),
				Location: orDefault(strings.Join(nonEmpty(text(address["streetAddress"]), text(address["addressLocality"])), ", "), "Uganda"),
				WorkMode: workMode(text(node["jobLocationType"])), Salary: salaryOf(node["baseSalary"]), URL: link,
				Body: text(node["description"]), PostedAt: date(text(node["datePosted"])),
			}
			listing.Deadline = deadline(text(node["validThrough"]), listing.PostedAt)
			if c := text(node["occupationalCategory"]); c != "" {
				listing.Tags = []string{c}
			}
			return listing, listing.Title != "" && listing.Company != ""
		}
	}

	return Listing{}, false
}

// nodesOf lists the objects in a JSON-LD document: one, several, or a @graph.
func nodesOf(doc any) []map[string]any {
	switch doc := doc.(type) {
	case []any:
		var nodes []map[string]any
		for _, d := range doc {
			nodes = append(nodes, nodesOf(d)...)
		}
		return nodes
	case map[string]any:
		if graph, ok := doc["@graph"]; ok {
			return nodesOf(graph)
		}
		return []map[string]any{doc}
	}

	return nil
}

// microdataPosting reads a page's schema.org JobPosting microdata. Each
// property appears once, so the first value of a name is the posting's.
func microdataPosting(page, link string) (Listing, bool) {
	start := strings.Index(page, "schema.org/JobPosting")
	if start < 0 {
		return Listing{}, false
	}
	page = page[start:]
	fields := map[string]string{}
	for _, m := range microdataField.FindAllStringSubmatch(page, -1) {
		if _, ok := fields[m[1]]; !ok {
			fields[m[1]] = strings.TrimSpace(html.UnescapeString(m[2]))
		}
	}
	listing := Listing{
		ExternalID:  link,
		Title:       calmCaps(fields["title"]),
		Company:     fields["name"],
		CompanyLogo: fields["logo"],
		Location:    orDefault(strings.Join(nonEmpty(fields["addressLocality"], fields["addressCountry"]), ", "), "Uganda"),
		WorkMode:    workMode(fields["jobLocationType"]),
		URL:         link,
		Tags:        splitTags(fields["occupationalCategory"]),
		PostedAt:    date(fields["datePosted"]),
	}
	if m := microdataDescription.FindStringSubmatch(page); m != nil {
		listing.Body = m[1]
	}
	listing.Deadline = deadline(fields["validThrough"], listing.PostedAt)

	return listing, listing.Title != "" && listing.Company != ""
}

func workMode(locationType string) string {
	if locationType == "TELECOMMUTE" {
		return "remote"
	}

	return "onsite"
}

func date(s string) time.Time {
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", time.DateTime, time.DateOnly} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC()
		}
	}

	return time.Time{}
}

// deadline ignores closing dates before the posting date, which boards print
// when the employer gave none.
func deadline(s string, posted time.Time) *time.Time {
	t := date(s)
	if t.IsZero() || !t.After(posted) {
		return nil
	}

	return &t
}
