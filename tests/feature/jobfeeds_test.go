package feature_test

import (
	"testing"

	"go.laravel.com/httpclienttest"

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

	him, err := jobfeeds.Himalayas(ctx, nil)
	if err != nil || len(him) != 1 || him[0].URL != "https://himalayas.app/companies/acme/jobs/go" || him[0].Salary != "USD 90k – 120k a year" || him[0].Location != "Remote · Africa" {
		t.Fatalf("himalayas=%+v err=%v", him, err)
	}
	jcy, err := jobfeeds.Jobicy(ctx, []string{"developer"})
	if err != nil || len(jcy) != 1 || jcy[0].ExternalID != "7" || jcy[0].Company != "Bolt & Co" {
		t.Fatalf("jobicy=%+v err=%v", jcy, err)
	}
	wn, err := jobfeeds.WorkingNomads(ctx, nil)
	if err != nil || len(wn) != 1 || len(wn[0].Tags) != 2 {
		t.Fatalf("working nomads=%+v err=%v", wn, err)
	}
	wwr, err := jobfeeds.WeWorkRemotely(ctx, nil)
	if err != nil || len(wwr) == 0 || wwr[0].Company != "Lemon.io" || wwr[0].Title != "Senior React Developer" || wwr[0].PostedAt.IsZero() {
		t.Fatalf("we work remotely=%+v err=%v", wwr, err)
	}
}

func TestUgandaBoardsListOnsiteRoles(t *testing.T) {
	client, _ := onboardedUser(t)
	listing := `<script type="application/ld+json">{"@graph":[
		{"@type":"JobPosting","title":"Software Engineer","datePosted":"2026-12-11T00:00:00Z","description":"<p>Build things</p>",
		 "occupationalCategory":"IT, Software & Data","hiringOrganization":{"@id":"org-1"},"jobLocation":{"@id":"place-1"},
		 "baseSalary":{"currency":"UGX","value":{"minValue":3000000,"maxValue":5000000,"unitText":"MONTH"}}},
		{"@type":"Organization","@id":"org-1","name":"Kolaborate"},
		{"@type":"Place","@id":"place-1","address":{"@id":"addr-1"}},
		{"@type":"PostalAddress","@id":"addr-1","streetAddress":"Kampala","addressLocality":"Uganda"}]}</script>`
	httpclienttest.New(client).
		Respond("www.brightermonday.co.ug/jobs/*", httpclienttest.Text(`<a href="https://www.brightermonday.co.ug/listings/software-engineer-abc12">x</a><a href="https://www.brightermonday.co.ug/listings/software-engineer-abc12">y</a>`)).
		Respond("www.brightermonday.co.ug/listings/*", httpclienttest.Text(listing)).
		Respond("theugandanjobline.com/*", httpclienttest.Text(`<rss><channel><item><title>Lead Security Engineer Jobs &#8211; Airtel Uganda</title><link>https://theugandanjobline.com/a.html</link><pubDate>Thu, 17 Dec 2026 16:51:59 +0000</pubDate></item></channel></rss>`))
	ctx := client.Context()

	bm, err := jobfeeds.BrighterMonday(ctx, nil)
	if err != nil || len(bm) != 1 {
		t.Fatalf("brightermonday=%+v err=%v", bm, err)
	}
	if got := bm[0]; got.Company != "Kolaborate" || got.Location != "Kampala" || got.WorkMode != "onsite" || got.Salary != "UGX 3,000,000 – 5,000,000 a month" || got.Summary != "Build things" {
		t.Fatalf("brightermonday listing=%+v", got)
	}
	ujl, err := jobfeeds.UgandanJobline(ctx, nil)
	if err != nil || len(ujl) != 1 || ujl[0].Title != "Lead Security Engineer" || ujl[0].Company != "Airtel Uganda" || ujl[0].WorkMode != "onsite" {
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
<div itemprop='skills' style='display:none'>Go</div></div>`
	httpclienttest.New(client).
		Respond("www.greatugandajobs.com/job-categories/newest-jobs/*", httpclienttest.Text(`<a class="jobtitle" href="/job-categories/job-detail/job-SOFTWARE-DEVELOPER-113052">x</a><a class="jobtitle" href="/job-categories/job-detail/job-SOFTWARE-DEVELOPER-113052">y</a>`)).
		Respond("www.greatugandajobs.com/job-categories/job-detail/*", httpclienttest.Text(page))

	got, err := jobfeeds.GreatUgandaJobs(client.Context(), nil)
	if err != nil || len(got) != 1 {
		t.Fatalf("great uganda jobs=%+v err=%v", got, err)
	}
	job := got[0]
	if job.Title != "Software Developer" || job.Company != "Microfinance Support Centre Limited" || job.Location != "Kampala" ||
		job.WorkMode != "onsite" || job.Summary != "Design and build web apps." || len(job.Tags) != 2 || job.Tags[0] != "Computer & IT" ||
		job.URL != "https://www.greatugandajobs.com/job-categories/job-detail/job-SOFTWARE-DEVELOPER-113052" || job.PostedAt.IsZero() {
		t.Fatalf("great uganda jobs listing=%+v", job)
	}
}
