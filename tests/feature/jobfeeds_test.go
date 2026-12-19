package feature_test

import (
	"fmt"
	"strings"
	"testing"

	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/actions"
	"app/jobs"
	"app/models"
	"app/support/jobfeeds"
)

func TestRemoteBoardsReadTheirFeeds(t *testing.T) {
	client, _ := onboardedUser(t)
	httpclienttest.New(client).
		Respond("himalayas.app/*", httpclienttest.JSON(map[string]any{"jobs": []any{
			map[string]any{"title": "Go Engineer", "companyName": "Acme", "guid": "https://himalayas.app/companies/acme/jobs/go", "minSalary": 90000, "maxSalary": 120000, "currency": "USD", "locationRestrictions": []string{"Africa"}, "pubDate": 1797566142},
		}})).
		Respond("jobicy.com/*", httpclienttest.JSON(map[string]any{"jobs": []any{
			map[string]any{"id": 7, "url": "https://jobicy.com/jobs/7", "jobTitle": "Backend Developer", "companyName": "Bolt &amp; Co", "jobGeo": "EMEA", "pubDate": "2026-12-18T02:52:08+00:00"},
		}})).
		Respond("www.workingnomads.com/*", httpclienttest.JSON([]any{
			map[string]any{"url": "https://www.workingnomads.com/job/go/1/", "title": "Vue Developer", "company_name": "YNAB", "tags": "vue, js", "pub_date": "2026-12-17T04:16:56-05:00"},
		})).
		Respond("weworkremotely.com/*", httpclienttest.Text(`<rss><channel><item><title>Lemon.io: Senior React Developer</title><link>https://weworkremotely.com/x</link><guid>https://weworkremotely.com/x</guid><region>Anywhere in the World</region><pubDate>Thu, 17 Dec 2026 16:51:59 +0000</pubDate></item></channel></rss>`))
	ctx := client.Context()

	him, err := jobfeeds.Himalayas(ctx, &jobfeeds.Visit{})
	if err != nil || len(him) != 1 || him[0].URL != "https://himalayas.app/companies/acme/jobs/go" || him[0].Salary != "USD 90k – 120k a year" || him[0].Location != "Remote · Africa" {
		t.Fatalf("himalayas=%+v err=%v", him, err)
	}
	jcy, err := jobfeeds.Jobicy(ctx, &jobfeeds.Visit{Terms: []string{"developer"}})
	if err != nil || len(jcy) != 1 || jcy[0].ExternalID != "7" || jcy[0].Company != "Bolt & Co" {
		t.Fatalf("jobicy=%+v err=%v", jcy, err)
	}
	wn, err := jobfeeds.WorkingNomads(ctx, &jobfeeds.Visit{})
	if err != nil || len(wn) != 1 || len(wn[0].Tags) != 2 {
		t.Fatalf("working nomads=%+v err=%v", wn, err)
	}
	wwr, err := jobfeeds.WeWorkRemotely(ctx, &jobfeeds.Visit{})
	if err != nil || len(wwr) == 0 || wwr[0].Company != "Lemon.io" || wwr[0].Title != "Senior React Developer" || wwr[0].PostedAt.IsZero() {
		t.Fatalf("we work remotely=%+v err=%v", wwr, err)
	}
}

func TestUgandaBoardsListOnsiteRoles(t *testing.T) {
	client, _ := onboardedUser(t)
	listing := `<script type="application/ld+json">{"@graph":[
		{"@type":"JobPosting","title":"Software Engineer","datePosted":"2026-12-11T00:00:00Z","validThrough":"2027-01-11T00:00:00Z","description":"<p>Build things</p>",
		 "occupationalCategory":"IT, Software & Data","hiringOrganization":{"@id":"org-1"},"jobLocation":{"@id":"place-1"},
		 "baseSalary":{"currency":"UGX","value":{"minValue":3000000,"maxValue":5000000,"unitText":"MONTH"}}},
		{"@type":"Organization","@id":"org-1","name":"Kolaborate"},
		{"@type":"Place","@id":"place-1","address":{"@id":"addr-1"}},
		{"@type":"PostalAddress","@id":"addr-1","streetAddress":"Kampala","addressLocality":"Uganda"}]}</script>`
	httpclienttest.New(client).
		Respond("www.brightermonday.co.ug/jobs/*", httpclienttest.Text(`<a href="https://www.brightermonday.co.ug/listings/software-engineer-abc12">x</a><a href="https://www.brightermonday.co.ug/listings/software-engineer-abc12">y</a>`)).
		Respond("www.brightermonday.co.ug/listings/*", httpclienttest.Text(listing)).
		Respond("theugandanjobline.com/category/*", httpclienttest.Text(`<rss><channel><item><title>Lead Security Engineer Jobs &#8211; Airtel Uganda</title><link>https://theugandanjobline.com/a.html</link><pubDate>Thu, 17 Dec 2026 16:51:59 +0000</pubDate></item></channel></rss>`)).
		Respond("theugandanjobline.com/a.html", httpclienttest.Text(`<script type="application/ld+json">{"@type":"JobPosting","title":"Lead Security Engineer","description":"<p>Guard the network</p>","hiringOrganization":{"name":"Airtel Uganda"},"jobLocation":{"address":{"streetAddress":"Kampala","addressLocality":"Kampala"}}}</script>`))
	ctx := client.Context()

	bm, err := jobfeeds.BrighterMonday(ctx, &jobfeeds.Visit{})
	if err != nil || len(bm) != 1 {
		t.Fatalf("brightermonday=%+v err=%v", bm, err)
	}
	if got := bm[0]; got.Company != "Kolaborate" || got.Location != "Kampala" || got.WorkMode != "onsite" || got.Salary != "UGX 3,000,000 – 5,000,000 a month" || got.Body != "<p>Build things</p>" || got.Deadline == nil {
		t.Fatalf("brightermonday listing=%+v", got)
	}
	ujl, err := jobfeeds.UgandanJobline(ctx, &jobfeeds.Visit{})
	if err != nil || len(ujl) != 1 || ujl[0].Title != "Lead Security Engineer" || ujl[0].Company != "Airtel Uganda" || ujl[0].WorkMode != "onsite" || ujl[0].Body != "<p>Guard the network</p>" || ujl[0].Location != "Kampala" {
		t.Fatalf("ugandan jobline=%+v err=%v", ujl, err)
	}
}

func TestGreatUgandaJobsReadsJobPageMicrodata(t *testing.T) {
	client, _ := onboardedUser(t)
	page := `<div itemscope itemtype='http://schema.org/JobPosting'>
<div itemprop='title' style='display:none'>SOFTWARE DEVELOPER</div>
<div itemprop='datePosted' style='display:none'>2026-12-18T05:22:16+00:00</div>
<div itemprop='hiringOrganization' itemscope itemtype='http://schema.org/Organization'>
<div itemprop='name' style='display:none'>Microfinance Support Centre Limited</div>
<div itemprop='logo' style='display:none'>https://cdn.greatugandajobs.com/logo.jpg</div></div>
<div itemprop='addressLocality' style='display:none'>Kampala</div>
<div itemprop='addressCountry' style='display:none'>Uganda</div>
<div itemprop='occupationalCategory' style='display:none'>Computer &amp; IT, Science &amp; Engineering</div>
<div itemprop='description' style='display:none'><p><span>Design and build <strong>web apps</strong>.</span></p></div>
<div itemprop='skills' style='display:none'>Go</div></div>
<p><strong>Job application procedure</strong><br /><p>Email your CV to hr@msc.example.</p></p><p><a href='/jobs'>All Jobs</a></p>`
	httpclienttest.New(client).
		Respond("www.greatugandajobs.com/job-categories/newest-jobs/*", httpclienttest.Text(`<a class="jobtitle" href="/job-categories/job-detail/job-SOFTWARE-DEVELOPER-113052">x</a><a class="jobtitle" href="/job-categories/job-detail/job-SOFTWARE-DEVELOPER-113052">y</a>`)).
		Respond("www.greatugandajobs.com/job-categories/job-detail/*", httpclienttest.Text(page))

	got, err := jobfeeds.GreatUgandaJobs(client.Context(), &jobfeeds.Visit{})
	if err != nil || len(got) != 1 {
		t.Fatalf("great uganda jobs=%+v err=%v", got, err)
	}
	job := got[0]
	if job.Title != "Software Developer" || job.Company != "Microfinance Support Centre Limited" || job.Location != "Kampala" ||
		job.WorkMode != "onsite" || !strings.Contains(job.Body, "<strong>web apps</strong>") || !strings.Contains(job.Body, "Email your CV to hr@msc.example") || len(job.Tags) != 2 || job.Tags[0] != "Computer & IT" ||
		job.URL != "https://www.greatugandajobs.com/job-categories/job-detail/job-SOFTWARE-DEVELOPER-113052" || job.PostedAt.IsZero() {
		t.Fatalf("great uganda jobs listing=%+v", job)
	}
}

func crawlBoard(t *testing.T, client *laraveltest.Client, source string) models.CrawlerRun {
	t.Helper()
	run, err := actions.StartCrawl(client.Context(), source, "admin")
	if err != nil {
		t.Fatal(err)
	}
	client.Attempt(jobs.CrawlJobs{RunID: run.ID}).AssertSucceeded()
	run, err = model.Find[models.CrawlerRun](client.Context(), run.ID)
	if err != nil || run.Status != models.CrawlSucceeded {
		t.Fatalf("run = %+v err = %v", run, err)
	}

	return run
}

func remoteOKJob(id, title, company, description string) map[string]any {
	return map[string]any{"id": id, "position": title, "company": company, "url": "https://remoteok.com/" + id, "epoch": 1797566142, "description": description}
}

func TestCrawledJobsKeepTheWholeAdvertInItsSections(t *testing.T) {
	client, _ := onboardedUser(t)
	long := strings.Repeat("We build tools people rely on. ", 100)
	advert := "<h2>About us</h2><p>" + long + "</p><h2>What youâ\u0080\u0099ll do</h2><ul><li>Ship APIs</li></ul><p><strong>Requirements:</strong></p><ul><li>Golang and Postgres</li></ul>"
	httpclienttest.New(client).Respond("remoteok.com/*", httpclienttest.JSON([]any{remoteOKJob("1", "Backend Engineer", "Acme", advert)}))
	crawlBoard(t, client, "RemoteOK")

	posting, err := model.Query[models.JobPosting]().WhereEq("source", "RemoteOK").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if got := posting.Skills.V; len(got) != 2 || got[0] != "Go" || got[1] != "PostgreSQL" {
		t.Fatalf("skills = %v", got)
	}
	client.GetJSON("/api/v1/jobs/"+posting.ID).AssertOK().
		AssertJSONCount("sections", 3).
		AssertJSONPath("sections.0.blocks.0.text", strings.TrimSpace(long)).
		AssertJSONPath("sections.1.title", "What you’ll do").
		AssertJSONPath("responsibilities", []any{"Ship APIs"}).
		AssertJSONPath("requirements", []any{"Golang and Postgres"}).
		AssertJSONPath("matched", []any{"Go", "PostgreSQL"}).
		AssertJSONPath("url", "https://remoteok.com/1")
}

func TestCrawlsSkipWhatTheyHaveAndRefreshWhatChanged(t *testing.T) {
	client, _ := onboardedUser(t)
	first := httpclienttest.JSON([]any{remoteOKJob("1", "Backend Engineer", "Acme", "<p>Old text</p>"), remoteOKJob("2", "Backend Developer", "Bolt", "<p>Same</p>")})
	httpclienttest.New(client).
		Respond("remoteok.com/*", httpclienttest.NewSequence(first.WithHeader("ETag", `"a"`), httpclienttest.AnswerFunc(func(r *httpclienttest.Request) httpclienttest.Answer {
			if !r.HasHeader("If-None-Match", `"a"`) {
				t.Error("the second crawl didn't ask whether the board had changed")
			}
			return httpclienttest.Status(304)
		}), first, httpclienttest.JSON([]any{
			remoteOKJob("1", "Backend Engineer", "Acme", "<p>New text</p>"), remoteOKJob("2", "Backend Developer", "Bolt", "<p>Same</p>"),
		}))).
		Respond("www.arbeitnow.com/*", httpclienttest.JSON(map[string]any{"data": []any{
			map[string]any{"slug": "same-role", "company_name": "ACME", "title": "Backend  engineer", "remote": true, "url": "https://arbeitnow.com/same-role", "created_at": 1797566142},
		}}))

	if run := crawlBoard(t, client, "RemoteOK"); run.Imported != 2 {
		t.Fatalf("first crawl saved %d", run.Imported)
	}
	for _, unchanged := range []string{"304", "same body"} {
		if run := crawlBoard(t, client, "RemoteOK"); run.Imported != 0 || run.Found != 0 {
			t.Fatalf("%s: found %d, saved %d", unchanged, run.Found, run.Imported)
		}
	}
	run := crawlBoard(t, client, "RemoteOK")
	if run.Imported != 0 || !strings.Contains(fmt.Sprint(run.Log.V), "Refreshed 1 job") {
		t.Fatalf("changed advert: %+v", run.Log.V)
	}
	client.AssertDatabaseHas("job_postings", map[string]any{"external_id": "1", "summary": "New text"})

	// The same role on a second board isn't listed twice.
	if run := crawlBoard(t, client, "Arbeitnow"); run.Found != 1 || run.Imported != 0 {
		t.Fatalf("second board: found %d, saved %d", run.Found, run.Imported)
	}
}

func TestPageBoardsOnlyOpenNewJobsThatFit(t *testing.T) {
	client, _ := onboardedUser(t)
	base := "https://www.brightermonday.co.ug/listings/"
	boards := httpclienttest.New(client).
		Respond("www.brightermonday.co.ug/jobs/*", httpclienttest.Text(`<a href="`+base+`backend-engineer-abc12">x</a><a href="`+base+`head-chef-xyz99">y</a>`)).
		Respond("www.brightermonday.co.ug/listings/*", httpclienttest.Text(`<script type="application/ld+json">{"@graph":[{"@type":"JobPosting","title":"BACKEND ENGINEER","datePosted":"2026-12-11T00:00:00Z","description":"<p>Build</p>","hiringOrganization":{"name":"Kolaborate"}}]}</script>`))

	if run := crawlBoard(t, client, "BrighterMonday"); run.Imported != 1 {
		t.Fatalf("saved %d", run.Imported)
	}
	boards.AssertSentCount(2) // the category and the one job that fits
	if run := crawlBoard(t, client, "BrighterMonday"); run.Imported != 0 || run.Found != 1 {
		t.Fatalf("second crawl: found %d, saved %d", run.Found, run.Imported)
	}
	boards.AssertSentCount(3) // only the category again
}
