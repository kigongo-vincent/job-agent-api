package jobfeeds

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/httpclient"
)

// Himalayas reads himalayas.app's newest listings. Its terms ask that listings
// link to the job's Himalayas page, so the URL is the guid, not the apply link.
func Himalayas(ctx context.Context, _ []string) ([]Listing, error) {
	type job struct {
		Title                string   `json:"title"`
		Excerpt              string   `json:"excerpt"`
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
	}
	var listings []Listing
	for offset := 0; offset < 100; offset += 20 {
		res, err := client().Get(ctx, fmt.Sprintf("https://himalayas.app/jobs/api?limit=20&offset=%d", offset))
		if err != nil {
			return listings, fmt.Errorf("himalayas: %w", err)
		}
		if res.Failed() {
			return listings, fmt.Errorf("himalayas: status %d", res.Status)
		}
		body, err := res.JSON[struct {
			Jobs []job `json:"jobs"`
		}]()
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
				Location: remoteIn(j.LocationRestrictions), Salary: salary, URL: j.GUID, Summary: PlainText(j.Description),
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
func Jobicy(ctx context.Context, terms []string) ([]Listing, error) {
	var listings []Listing
	for _, term := range terms {
		res, err := client().Get(ctx, "https://jobicy.com/api/v2/remote-jobs?count=50&tag="+url.QueryEscape(term))
		if err != nil {
			return listings, fmt.Errorf("jobicy: %w", err)
		}
		if res.Failed() {
			return listings, fmt.Errorf("jobicy: status %d", res.Status)
		}
		body, err := res.JSON[struct {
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
		}]()
		if err != nil {
			return listings, fmt.Errorf("jobicy: %w", err)
		}
		for _, j := range body.Jobs {
			posted, _ := time.Parse(time.RFC3339, j.PubDate)
			listings = append(listings, Listing{
				Source: "Jobicy", ExternalID: fmt.Sprint(j.ID), Title: PlainText(j.JobTitle), Company: PlainText(j.CompanyName), CompanyLogo: j.CompanyLogo,
				Location: "Remote · " + orDefault(j.JobGeo, "Anywhere"), URL: j.URL, Summary: PlainText(j.JobDescription), Tags: j.JobIndustry, PostedAt: posted,
			})
		}
	}

	return listings, nil
}

// WorkingNomads reads workingnomads.com's public feed of recent jobs.
func WorkingNomads(ctx context.Context, _ []string) ([]Listing, error) {
	res, err := client().Get(ctx, "https://www.workingnomads.com/api/exposed_jobs/")
	if err != nil {
		return nil, fmt.Errorf("working nomads: %w", err)
	}
	if res.Failed() {
		return nil, fmt.Errorf("working nomads: status %d", res.Status)
	}
	body, err := res.JSON[[]struct {
		URL         string `json:"url"`
		Title       string `json:"title"`
		Description string `json:"description"`
		CompanyName string `json:"company_name"`
		Tags        string `json:"tags"`
		Location    string `json:"location"`
		PubDate     string `json:"pub_date"`
	}]()
	if err != nil {
		return nil, fmt.Errorf("working nomads: %w", err)
	}
	var listings []Listing
	for _, j := range body {
		posted, _ := time.Parse(time.RFC3339, j.PubDate)
		listings = append(listings, Listing{
			Source: "Working Nomads", ExternalID: j.URL, Title: j.Title, Company: j.CompanyName,
			Location: "Remote · " + orDefault(j.Location, "Anywhere"), URL: j.URL, Summary: PlainText(j.Description),
			Tags: splitTags(j.Tags), PostedAt: posted,
		})
	}

	return listings, nil
}

var wwrCategories = []string{"remote-programming-jobs", "remote-devops-sysadmin-jobs"}

// WeWorkRemotely reads the RSS feeds of weworkremotely.com's tech categories.
// Titles there read "Company: Role".
func WeWorkRemotely(ctx context.Context, _ []string) ([]Listing, error) {
	var listings []Listing
	for _, category := range wwrCategories {
		items, err := rss(ctx, "https://weworkremotely.com/categories/"+category+".rss")
		if err != nil {
			return listings, fmt.Errorf("we work remotely: %w", err)
		}
		for _, it := range items {
			company, title, ok := strings.Cut(it.Title, ": ")
			if !ok {
				continue
			}
			listings = append(listings, Listing{
				Source: "We Work Remotely", ExternalID: orDefault(it.GUID, it.Link), Title: title, Company: company,
				Location: "Remote · " + orDefault(it.Region, "Anywhere"), URL: it.Link, Summary: PlainText(it.Description),
				Tags: it.Categories, PostedAt: it.posted(),
			})
		}
	}

	return listings, nil
}

// UgandanJobline reads the IT and data category of theugandanjobline.com, a
// WordPress board whose titles read "Role Jobs – Company".
func UgandanJobline(ctx context.Context, _ []string) ([]Listing, error) {
	items, err := rss(ctx, "https://theugandanjobline.com/category/information-technology-it-and-data-jobs-in-uganda/feed/")
	if err != nil {
		return nil, fmt.Errorf("ugandan jobline: %w", err)
	}
	var listings []Listing
	for _, it := range items {
		title, company := splitLast(PlainText(it.Title), " – ")
		if company == "" {
			continue
		}
		listings = append(listings, Listing{
			Source: "The Ugandan Jobline", ExternalID: orDefault(it.GUID, it.Link), Title: strings.TrimSuffix(title, " Jobs"), Company: company,
			Location: "Uganda", WorkMode: "onsite", URL: it.Link, Summary: PlainText(it.Description), PostedAt: it.posted(),
		})
	}

	return listings, nil
}

// brighterMondayPages is how many listings one run reads. The board's
// robots.txt disallows paging and search URLs, so it reads the first page of
// the IT category and each listing's schema.org JobPosting.
const brighterMondayPages = 25

var brighterMondayListing = regexp.MustCompile(`href="(https://www\.brightermonday\.co\.ug/listings/[a-z0-9-]+)"`)

// BrighterMonday reads brightermonday.co.ug's software and data category.
func BrighterMonday(ctx context.Context, _ []string) ([]Listing, error) {
	page, err := pageClient().Get(ctx, "https://www.brightermonday.co.ug/jobs/software-data")
	if err != nil {
		return nil, fmt.Errorf("brightermonday: %w", err)
	}
	if page.Failed() {
		return nil, fmt.Errorf("brightermonday: status %d", page.Status)
	}
	var links []string
	seen := map[string]bool{}
	for _, m := range brighterMondayListing.FindAllStringSubmatch(string(page.Body), -1) {
		if !seen[m[1]] {
			seen[m[1]] = true
			links = append(links, m[1])
		}
	}
	if len(links) > brighterMondayPages {
		links = links[:brighterMondayPages]
	}

	var listings []Listing
	for _, link := range links {
		select {
		case <-ctx.Done():
			return listings, ctx.Err()
		case <-time.After(politeDelay):
		}
		res, err := pageClient().Get(ctx, link)
		if err != nil || res.Failed() {
			continue
		}
		if listing, ok := jobPosting(string(res.Body), link); ok {
			listing.Source = "BrighterMonday"
			listings = append(listings, listing)
		}
	}

	return listings, nil
}

// politeDelay spaces page requests to one board so crawling stays gentle.
var politeDelay = 1500 * time.Millisecond

func pageClient() *httpclient.Client {
	return httpclient.UserAgent(userAgent).Timeout(30 * time.Second)
}

var ldJSON = regexp.MustCompile(`(?s)<script type="application/ld\+json">(.*?)</script>`)

// jobPosting reads a page's schema.org JobPosting, following the @id links
// the graph uses for the employer and the address.
func jobPosting(page, link string) (Listing, bool) {
	for _, m := range ldJSON.FindAllStringSubmatch(page, -1) {
		var doc struct {
			Graph []map[string]any `json:"@graph"`
		}
		if json.Unmarshal([]byte(m[1]), &doc) != nil {
			continue
		}
		byID := map[string]map[string]any{}
		for _, node := range doc.Graph {
			if id, _ := node["@id"].(string); id != "" {
				byID[id] = node
			}
		}
		resolve := func(v any) map[string]any {
			node, _ := v.(map[string]any)
			if id, _ := node["@id"].(string); id != "" && byID[id] != nil {
				return byID[id]
			}
			return node
		}
		for _, node := range doc.Graph {
			if node["@type"] != "JobPosting" {
				continue
			}
			org := resolve(node["hiringOrganization"])
			place := resolve(node["jobLocation"])
			address := resolve(place["address"])
			posted, _ := time.Parse(time.RFC3339, text(node["datePosted"]))
			listing := Listing{
				ExternalID: link, Title: PlainText(text(node["title"])), Company: PlainText(text(org["name"])),
				Location: orDefault(strings.Join(nonEmpty(text(address["streetAddress"]), text(address["addressLocality"])), ", "), "Uganda"),
				WorkMode: "onsite", Salary: salaryOf(node["baseSalary"]), URL: link, Summary: PlainText(text(node["description"])), PostedAt: posted,
			}
			if c := text(node["occupationalCategory"]); c != "" {
				listing.Tags = []string{c}
			}
			return listing, listing.Title != "" && listing.Company != ""
		}
	}

	return Listing{}, false
}

func salaryOf(v any) string {
	amount, _ := v.(map[string]any)
	value, _ := amount["value"].(map[string]any)
	lo, hi := number(value["minValue"]), number(value["maxValue"])
	if hi <= 0 {
		return ""
	}
	period := strings.ToLower(text(value["unitText"]))
	if period == "" {
		period = "month"
	}

	return fmt.Sprintf("%s %s – %s a %s", orDefault(text(amount["currency"]), "UGX"), thousands(lo), thousands(hi), period)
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

func rss(ctx context.Context, feed string) ([]rssItem, error) {
	res, err := httpclient.UserAgent(userAgent).Timeout(30*time.Second).Get(ctx, feed)
	if err != nil {
		return nil, err
	}
	if res.Failed() {
		return nil, fmt.Errorf("status %d", res.Status)
	}
	var doc struct {
		Items []rssItem `xml:"channel>item"`
	}
	if err := xml.Unmarshal(res.Body, &doc); err != nil {
		return nil, err
	}

	return doc.Items, nil
}

func number(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case string:
		f, _ := strconv.ParseFloat(n, 64)
		return f
	}

	return 0
}

func text(v any) string {
	s, _ := v.(string)

	return strings.TrimSpace(s)
}

func thousands(f float64) string {
	s := strconv.FormatInt(int64(f), 10)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}

	return s
}

func remoteIn(places []string) string {
	if len(places) == 0 {
		return "Remote · Anywhere"
	}

	return "Remote · " + strings.Join(places, ", ")
}

func splitTags(s string) []string {
	var tags []string
	for t := range strings.SplitSeq(s, ",") {
		if t = strings.TrimSpace(t); t != "" {
			tags = append(tags, t)
		}
	}

	return tags
}

func splitLast(s, sep string) (string, string) {
	i := strings.LastIndex(s, sep)
	if i < 0 {
		return s, ""
	}

	return strings.TrimSpace(s[:i]), strings.TrimSpace(s[i+len(sep):])
}

func nonEmpty(values ...string) []string {
	var out []string
	for _, v := range values {
		if v != "" && !strings.EqualFold(v, "Uganda") {
			out = append(out, v)
		}
	}

	return out
}

func orDefault(s, fallback string) string {
	if s = strings.TrimSpace(s); s == "" {
		return fallback
	}

	return s
}

// greatUgandaJobsIT is the board's Computer & IT category, newest first. The
// site renders on the server, so each job page carries schema.org microdata.
const greatUgandaJobsIT = "https://www.greatugandajobs.com/job-categories/newest-jobs/category-computer-it-jobs-in-uganda-13"

var (
	greatUgandaJobsListing = regexp.MustCompile(`class="jobtitle" href="(/job-categories/job-detail/[^"]+)"`)
	microdataField         = regexp.MustCompile(`itemprop='(\w+)'[^>]*>([^<]*)</div>`)
	microdataDescription   = regexp.MustCompile(`(?s)itemprop='description'[^>]*>(.*?)<div itemprop='`)
)

// GreatUgandaJobs reads the newest page of IT jobs on greatugandajobs.com,
// then each job's page, within its robots.txt.
func GreatUgandaJobs(ctx context.Context, _ []string) ([]Listing, error) {
	page, err := pageClient().Get(ctx, greatUgandaJobsIT)
	if err != nil {
		return nil, fmt.Errorf("great uganda jobs: %w", err)
	}
	if page.Failed() {
		return nil, fmt.Errorf("great uganda jobs: status %d", page.Status)
	}
	var links []string
	seen := map[string]bool{}
	for _, m := range greatUgandaJobsListing.FindAllStringSubmatch(string(page.Body), -1) {
		if link := "https://www.greatugandajobs.com" + m[1]; !seen[link] {
			seen[link] = true
			links = append(links, link)
		}
	}
	if len(links) > brighterMondayPages {
		links = links[:brighterMondayPages]
	}

	var listings []Listing
	for _, link := range links {
		select {
		case <-ctx.Done():
			return listings, ctx.Err()
		case <-time.After(politeDelay):
		}
		res, err := pageClient().Get(ctx, link)
		if err != nil || res.Failed() {
			continue
		}
		if listing, ok := microdataPosting(string(res.Body), link); ok {
			listing.Source = "Great Uganda Jobs"
			listings = append(listings, listing)
		}
	}

	return listings, nil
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
	summary := ""
	if m := microdataDescription.FindStringSubmatch(page); m != nil {
		summary = PlainText(m[1])
	}
	posted, _ := time.Parse(time.RFC3339, fields["datePosted"])
	listing := Listing{
		ExternalID:  link,
		Title:       calmCaps(fields["title"]),
		Company:     fields["name"],
		CompanyLogo: fields["logo"],
		Location:    orDefault(strings.Join(nonEmpty(fields["addressLocality"], fields["addressCountry"]), ", "), "Uganda"),
		WorkMode:    "onsite",
		URL:         link,
		Summary:     summary,
		Tags:        splitTags(fields["occupationalCategory"]),
		PostedAt:    posted.UTC(),
	}

	return listing, listing.Title != "" && listing.Company != ""
}

// calmCaps turns an all-capitals title like "SOFTWARE DEVELOPER" into
// "Software Developer", leaving mixed case alone.
func calmCaps(s string) string {
	s = strings.TrimSpace(s)
	if s != strings.ToUpper(s) || s == strings.ToLower(s) {
		return s
	}
	words := strings.Fields(strings.ToLower(s))
	for i, w := range words {
		if len(w) <= 3 && i > 0 && (w == "and" || w == "of" || w == "the" || w == "for" || w == "in") {
			continue
		}
		words[i] = strings.ToUpper(w[:1]) + w[1:]
	}

	return strings.Join(words, " ")
}
