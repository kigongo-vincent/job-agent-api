package formfill

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"strings"
	"testing"
	"time"
)

func TestRobots(t *testing.T) {
	robots := "User-agent: *\nDisallow: /private\nAllow: /private/jobs\nDisallow: /*.pdf$\n\nUser-agent: other\nUser-agent: njia\nDisallow: /apply\n"
	for path, want := range map[string]bool{"/jobs": true, "/apply/1": false, "/private": true} {
		if got := robotsAllow(robots, path); got != want {
			t.Errorf("njia group: %s = %v", path, got)
		}
	}
	everyone := strings.Split(robots, "\n\n")[0]
	for path, want := range map[string]bool{"/jobs": true, "/private/x": false, "/private/jobs/1": true, "/cv.pdf": false, "/cv.pdf?x=1": true} {
		if got := robotsAllow(everyone, path); got != want {
			t.Errorf("everyone: %s = %v", path, got)
		}
	}
}

func TestOnlyPublicAddresses(t *testing.T) {
	for address, want := range map[string]bool{
		"8.8.8.8": true, "2606:4700::1111": true, "127.0.0.1": false, "169.254.169.254": false, "10.0.0.5": false, "172.17.0.1": false,
		"100.64.0.1": false, "::1": false, "fd00:ec2::254": false, "::ffff:169.254.169.254": false, "0.0.0.0": false, "64:ff9b::a9fe:a9fe": false,
	} {
		if got := public(netip.MustParseAddr(address)); got != want {
			t.Errorf("%s = %v", address, got)
		}
	}
}

func TestSitesThatOnlyTakePeople(t *testing.T) {
	for address, want := range map[string]bool{
		"https://www.linkedin.com/jobs/1": true, "https://ug.indeed.com/x": true, "https://x.com/a": true, "ftp://a.b": true,
		"https://boards.greenhouse.io/acme": false, "https://netflix.com/jobs": false, "https://jobs.acme.co.ug": false,
	} {
		if got := refusedHost(address) != ""; got != want {
			t.Errorf("%s = %v", address, got)
		}
	}
}

// These need a real browser: run a chromedp/headless-shell container and set
// TEST_BROWSER_URL=ws://127.0.0.1:9222 and TEST_BROWSER_HOST, this machine's
// name inside the container.
func chrome(t *testing.T, private bool) *Chrome {
	t.Helper()
	address := os.Getenv("TEST_BROWSER_URL")
	if address == "" {
		t.Skip("TEST_BROWSER_URL isn't set")
	}

	return &Chrome{URL: address, Host: os.Getenv("TEST_BROWSER_HOST"), Private: private}
}

const form = `<html><head><title>Apply: Baker</title></head><body>
<form role="search"><input name="q" placeholder="Search"><button>Search</button></form>
<h1>Apply for Baker</h1>
<form id="f" action="/sent" method="post" enctype="multipart/form-data">
<label for="n">Full name *</label><input id="n" name="name" required>
<label>Email <input type="email" name="email" required></label>
<div style="position:absolute;left:-9999px"><label>Leave this empty <input name="trap"></label></div>
<div><p>Upload your CV *</p><label for="cv">Attach</label><input id="cv" type="file" name="cv" style="opacity:0;width:1px;height:1px" accept=".pdf" required></div>
<label for="c">Country</label><select id="c" name="country" required><option value="">Select...</option><option value="ke">Kenya</option><option value="ug">Uganda</option></select>
<fieldset><legend>Have you baked before? *</legend><label><input type="radio" name="baked" value="1" required onchange="document.getElementById('more').hidden=false"> Yes</label><label><input type="radio" name="baked" value="0"> No</label></fieldset>
<div id="more" hidden><label for="yrs">How many years? *</label><input id="yrs" name="years" type="number" required></div>
<div class="field"><label id="cl">City *</label><div class="control"><input role="combobox" aria-controls="list" aria-labelledby="cl" id="combo" autocomplete="off"><span class="singleValue" id="chosen"></span></div><div role="listbox" id="list" hidden></div></div>
<label for="w">Why do you want this job?</label><textarea id="w" name="why"></textarea>
<label><input type="checkbox" name="agree" required> I agree to the privacy policy *</label>
<button type="button">Save for later</button><button type="submit">Submit application</button>
</form>
<script>
const input=document.getElementById('combo'),list=document.getElementById('list');
const draw=()=>{list.hidden=false;list.innerHTML='';for(const c of ['Entebbe, Uganda','Kampala, Uganda','Nairobi, Kenya'].filter(x=>x.toLowerCase().includes(input.value.toLowerCase()))){const o=document.createElement('div');o.setAttribute('role','option');o.textContent=c;o.onclick=()=>{document.getElementById('chosen').textContent=c;list.hidden=true;const h=document.createElement('input');h.type='hidden';h.name='city';h.value=c;document.getElementById('f').append(h)};list.append(o)}};
input.parentElement.onmousedown=()=>setTimeout(draw,30);input.oninput=()=>setTimeout(draw,120);
</script></body></html>`

func site(t *testing.T, sent *map[string]string) *httptest.Server {
	mux := http.NewServeMux()
	page := func(path, body string) {
		mux.HandleFunc(path, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, body)
		})
	}
	page("/job", `<h1>Baker</h1><p>Bake bread.</p><a href="https://www.linkedin.com/jobs/1">Apply</a><a href="/form" target="_blank">Apply now</a>`)
	page("/form", form)
	mux.HandleFunc("/sent", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Error(err)
		}
		got := map[string]string{}
		for k, v := range r.MultipartForm.Value {
			got[k] = strings.Join(v, ",")
		}
		for k, v := range r.MultipartForm.File {
			got[k] = fmt.Sprintf("%s %d", v[0].Filename, v[0].Size)
		}
		*sent = got
		fmt.Fprint(w, `<html><body><h1>Thank you for applying!</h1></body></html>`)
	})
	page("/steps", `<h1>Job application</h1><div id="a"><label>First name <input id="fn" required></label><label>Email <input id="em" type="email" required></label><button id="nx">Next</button></div>
<script>document.getElementById('nx').onclick=()=>setTimeout(()=>{document.getElementById('a').innerHTML='<label>Your pitch * <textarea id="p"></textarea></label><button id="go">Submit</button>';document.getElementById('go').onclick=()=>{alert('Sure?');fetch('/pitch?p='+encodeURIComponent(document.getElementById('p').value)).then(()=>{document.body.innerHTML='<p>Your application has been received.</p>'})}},600)</script>`)
	mux.HandleFunc("/pitch", func(_ http.ResponseWriter, r *http.Request) {
		*sent = map[string]string{"pitch": r.URL.Query().Get("p")}
	})
	page("/login", `<h1>Baker</h1><a href="/signin">Apply now</a>`)
	page("/signin", `<h1>Sign in to apply</h1><form><label>Email <input type="email"></label><label>Password <input type="password"></label><button>Sign in</button></form>`)
	page("/captcha", strings.Replace(form, `<button type="button">`, `<div class="g-recaptcha" style="width:300px;height:78px">x</div><button type="button">`, 1))
	page("/closed", `<h1>Baker</h1><p>This job is no longer accepting applications.</p>`)
	page("/silent", strings.Replace(form, `action="/sent" method="post"`, `onsubmit="event.preventDefault()"`, 1))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	return server
}

func run(t *testing.T, address string, send bool, leave string) (Result, []Field) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	var fields []Field
	given := map[string]string{"Full name": "Amina K", "First name": "Amina", "Email": "amina@example.com", "Country": "Uganda", "Have you baked before?": "Yes", "How many years?": "4", "City": "Kampala", "Why do you want this job?": "I love bread.", "Your pitch": "Hire me"}
	result, err := Run{
		Browser: chrome(t, true), Send: send, Step: func(s string) { t.Log(s) }, BeforeSending: func(context.Context) error { return nil },
		Answer: func(_ context.Context, p Page) ([]Answer, bool, error) {
			fields = p.Fields
			ok := true
			var answers []Answer
			for _, f := range p.Fields {
				a := Answer{ID: f.ID, Kind: f.Kind, Value: given[f.Label]}
				switch {
				case f.Label == leave:
					ok = false
					continue
				case f.Kind == "file":
					a.File = &File{Name: "cv.pdf", Mime: "application/pdf", Data: []byte("%PDF-1.4")}
				case f.Kind == "combo":
					a.Loose = true
				case f.Kind == "choice":
					for i, o := range f.Options {
						if o == a.Value && len(f.Refs) > i {
							a.Ref = f.Refs[i]
						}
					}
				}
				answers = append(answers, a)
			}
			return answers, ok, nil
		},
	}.Do(ctx, address)
	if err != nil {
		t.Log("error:", err)
	}
	t.Logf("%s: %s %s", address, result.Status, result.Reason)

	return result, fields
}

func TestFillsAndSendsAForm(t *testing.T) {
	var sent map[string]string
	s := site(t, &sent)
	result, _ := run(t, s.URL+"/job", true, "")
	if result.Status != Sent || len(result.Picture) < 1000 {
		t.Fatalf("status %s (%s), picture %d", result.Status, result.Reason, len(result.Picture))
	}
	want := map[string]string{"name": "Amina K", "email": "amina@example.com", "trap": "", "cv": "cv.pdf 8", "country": "ug", "baked": "1", "years": "4", "city": "Kampala, Uganda", "why": "I love bread.", "agree": "on"}
	for k, v := range want {
		if sent[k] != v {
			t.Errorf("%s = %q, want %q", k, sent[k], v)
		}
	}
}

func TestReadingAFormSendsNothing(t *testing.T) {
	var sent map[string]string
	s := site(t, &sent)
	result, fields := run(t, s.URL+"/job", false, "")
	if result.Status != Ready || sent != nil {
		t.Fatalf("status %s (%s), sent %v", result.Status, result.Reason, sent)
	}
	var seen []string
	for _, f := range fields {
		seen = append(seen, fmt.Sprintf("%s|%s|%v|%s", f.Kind, f.Label, f.Required, strings.Join(f.Options, "/")))
	}
	want := `text|Full name|true|
email|Email|true|
file|Upload your CV|true|
choice|Country|true|Kenya/Uganda
choice|Have you baked before?|true|Yes/No
combo|City|true|Entebbe, Uganda/Kampala, Uganda/Nairobi, Kenya
long|Why do you want this job?|false|
tick|I agree to the privacy policy|true|`
	if got := strings.Join(seen, "\n"); got != want {
		t.Errorf("read:\n%s", got)
	}
	if result, _ := run(t, s.URL+"/form", true, "Country"); result.Status != NeedsAnswers || sent != nil {
		t.Errorf("sent without an answer: %s", result.Status)
	}
}

func TestFillsAFormInSteps(t *testing.T) {
	var sent map[string]string
	s := site(t, &sent)
	if result, _ := run(t, s.URL+"/steps", true, ""); result.Status != Sent || sent["pitch"] != "Hire me" {
		t.Fatalf("status %s (%s), sent %v", result.Status, result.Reason, sent)
	}
}

func TestStopsWhereAPersonIsNeeded(t *testing.T) {
	var sent map[string]string
	s := site(t, &sent)
	for path, want := range map[string]Result{
		"/login":   {Status: Blocked, Reason: signInReason},
		"/captcha": {Status: Blocked, Reason: captchaReason},
		"/closed":  {Status: Blocked, Reason: "Their page says this job is closed."},
		"/nothing": {Status: Failed, Reason: "Their page didn't open. Try again later."},
		"/silent":  {Status: Unsure, Reason: "It was sent, but their site didn't confirm it. Check before you apply again."},
	} {
		if got, _ := run(t, s.URL+path, true, ""); got.Status != want.Status || got.Reason != want.Reason || sent != nil {
			t.Errorf("%s: %s %q, sent %v", path, got.Status, got.Reason, sent)
		}
	}
}

func TestPagesCantReachThisNetwork(t *testing.T) {
	var sent map[string]string
	s := site(t, &sent)
	if _, err := chrome(t, false).Open(t.Context(), s.URL+"/form"); err == nil || !strings.Contains(err.Error(), "answered 502") {
		t.Fatalf("a page on this machine opened: %v", err)
	}
}
