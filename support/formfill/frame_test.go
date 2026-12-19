package formfill

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestFramesAllowed(t *testing.T) {
	app, _ := url.Parse("https://app.njia.test")
	page, _ := url.Parse("https://jobs.acme.test/1")
	for _, c := range []struct {
		options, policy string
		want            bool
	}{
		{"", "", true},
		{"DENY", "", false},
		{"SAMEORIGIN, SAMEORIGIN", "", false},
		{"ALLOW-FROM https://x.test", "", true},
		{"", "default-src 'self'", true},
		{"", "frame-ancestors 'none'", false},
		{"", "default-src *; frame-ancestors 'self'", false},
		{"DENY", "frame-ancestors *", true},
		{"", "frame-ancestors https:", true},
		{"", "frame-ancestors https://*.njia.test", true},
		{"", "frame-ancestors app.njia.test", true},
		{"", "frame-ancestors https://njia.test", false},
		{"", "frame-ancestors *, frame-ancestors 'self'", false},
		{"", "frame-ancestors", false},
	} {
		h := http.Header{}
		if c.options != "" {
			h.Set("X-Frame-Options", c.options)
		}
		if c.policy != "" {
			h.Set("Content-Security-Policy", c.policy)
		}
		if got := framesAllowed(h, page, app); got != c.want {
			t.Errorf("%+v: got %v", c, got)
		}
	}
}

func TestFramedFollowsTheLinkButNotIntoThisNetwork(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/open", func(w http.ResponseWriter, _ *http.Request) { w.Header().Set("Content-Type", "text/html") })
	mux.HandleFunc("/shut", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Header().Set("X-Frame-Options", "DENY")
	})
	mux.Handle("/moved", http.RedirectHandler("/open", http.StatusFound))
	mux.Handle("/gone", http.NotFoundHandler())
	mux.Handle("/linkedin", http.RedirectHandler("https://www.linkedin.com/jobs/1", http.StatusFound))
	server := httptest.NewServer(mux)
	defer server.Close()
	ctx, sites := context.Background(), Sites{Private: true}

	for path, want := range map[string]bool{"/open": true, "/moved": true, "/shut": false, "/gone": false} {
		at, ok := sites.Framed(ctx, server.URL+path, "http://app.njia.test")
		if ok != want || ok && !strings.HasSuffix(at, "/open") {
			t.Errorf("%s: %s %v", path, at, ok)
		}
	}
	if _, ok := sites.Framed(ctx, server.URL+"/open", "https://app.njia.test"); ok {
		t.Error("http can't be shown inside https")
	}
	if _, ok := sites.Framed(ctx, server.URL+"/open", server.URL); ok {
		t.Error("the app may not frame itself")
	}
	if _, ok := (Sites{}).Framed(ctx, server.URL+"/open", "http://app.njia.test"); ok {
		t.Error("it reached a private address")
	}
}

func TestUnfillable(t *testing.T) {
	form := Page{URL: "https://acme.test/apply", Submit: "go", Captcha: true, Fields: []Field{{Kind: "file", Label: "CV"}, {Kind: "email", Label: "Email"}}}
	if reason := Unfillable(form); reason != "" {
		t.Errorf("the user can pass the captcha: %s", reason)
	}
	for name, change := range map[string]func(*Page){
		"sign-in":  func(p *Page) { p.Password = true },
		"linkedin": func(p *Page) { p.URL = "https://www.linkedin.com/x" },
		"money":    func(p *Page) { p.Fields = append(p.Fields[:1:1], Field{Kind: "text", Label: "Card number"}) },
		"no form":  func(p *Page) { p.Fields = nil },
	} {
		p := form
		change(&p)
		if Unfillable(p) == "" {
			t.Errorf("%s would be filled in", name)
		}
	}
}
