package jobfeeds

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"time"

	"go.laravel.com/httpclient"
)

const userAgent = "Njia job finder (+https://njia.it)"

// PoliteDelay is how far apart requests to one board should be.
const PoliteDelay = 1500 * time.Millisecond

// Page is what a feed's address looked like when it was last read.
type Page struct {
	ETag     string `json:"etag,omitempty"`
	Modified string `json:"modified,omitempty"`
	Digest   string `json:"digest"`
}

// Visit is one trip to a board: what to look for, and what the last trip saw.
type Visit struct {
	Terms []string
	// Delay spaces the requests, so crawling stays gentle.
	Delay time.Duration
	// Last is how each feed looked on the last complete visit. A feed that still
	// looks the same has nothing new in it.
	Last map[string]Page
	// Wants says whether a page board should open a job, given its link and the
	// title it's listed under. Nil wants everything.
	Wants func(id, title string) bool

	next      map[string]Page
	unchanged int
	partial   bool
	requested bool
}

// Seen is how every feed looked this time, to pass as Last next time. It's nil
// when part of the board couldn't be read, so that nothing is skipped for good.
func (v *Visit) Seen() map[string]Page {
	if v.partial {
		return nil
	}

	return v.next
}

// Unchanged is how many feeds were skipped because nothing in them changed.
func (v *Visit) Unchanged() int { return v.unchanged }

func (v *Visit) wants(id, title string) bool { return v.Wants == nil || v.Wants(id, title) }

// errUnchanged means a feed is the same as on the last visit.
var errUnchanged = errors.New("unchanged")

// feed requests an address, returning errUnchanged if it's as it was last time.
func (v *Visit) feed(ctx context.Context, url string) (*httpclient.Response, error) {
	last, known := v.Last[url]
	client := client()
	if last.ETag != "" {
		client = client.Header("If-None-Match", last.ETag)
	}
	if last.Modified != "" {
		client = client.Header("If-Modified-Since", last.Modified)
	}
	res, err := v.get(ctx, client, url)
	if v.next == nil {
		v.next = map[string]Page{}
	}
	var status *httpclient.StatusError
	if known && errors.As(err, &status) && status.Response.Status == http.StatusNotModified {
		v.next[url] = last
		v.unchanged++
		return nil, errUnchanged
	}
	if err != nil {
		v.partial = true
		return nil, err
	}

	sum := sha256.Sum256(res.Body)
	page := Page{ETag: res.Header.Get("ETag"), Modified: res.Header.Get("Last-Modified"), Digest: hex.EncodeToString(sum[:])}
	v.next[url] = page
	if known && page.Digest == last.Digest {
		v.unchanged++
		return nil, errUnchanged
	}

	return res, nil
}

// page requests a job's own page.
func (v *Visit) page(ctx context.Context, url string) (string, error) {
	res, err := v.get(ctx, client(), url)
	if err != nil {
		v.partial = true
		return "", err
	}

	return string(res.Body), nil
}

// get waits its turn, then sends the request.
func (v *Visit) get(ctx context.Context, client *httpclient.Client, url string) (*httpclient.Response, error) {
	if v.requested {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(v.Delay):
		}
	}
	v.requested = true

	return client.Get(ctx, url)
}

// client retries when a board is briefly down or asks to slow down, and gives
// up at once on anything else.
func client() *httpclient.Client {
	return httpclient.UserAgent(userAgent).
		Timeout(30*time.Second).
		Retry(3, 2*time.Second, 6*time.Second).
		RetryWhen(func(err error, _ int) bool {
			var status *httpclient.StatusError
			if errors.As(err, &status) {
				return status.Response.Status == http.StatusTooManyRequests || status.Response.Status >= 500
			}
			return true
		})
}

// decode reads a feed as JSON.
func decode[T any](ctx context.Context, v *Visit, url string) (T, error) {
	var body T
	res, err := v.feed(ctx, url)
	if err != nil {
		return body, err
	}
	body, err = res.JSON[T]()
	if err != nil {
		v.partial = true
		err = fmt.Errorf("reading %s: %w", url, err)
	}

	return body, err
}

// maxPages is how many job pages one visit opens. Any left over wait for the next.
const maxPages = 25

type link struct{ url, title string }

// open reads the pages of the jobs that are wanted.
func (v *Visit) open(ctx context.Context, links []link, read func(page string, l link) (Listing, bool)) ([]Listing, error) {
	var listings []Listing
	seen := map[string]bool{}
	opened := 0
	for _, l := range links {
		if seen[l.url] || !v.wants(l.url, l.title) {
			continue
		}
		seen[l.url] = true
		if opened == maxPages {
			v.partial = true
			break
		}
		opened++
		page, err := v.page(ctx, l.url)
		if ctx.Err() != nil {
			return listings, ctx.Err()
		}
		if err != nil {
			continue
		}
		if listing, ok := read(page, l); ok {
			listings = append(listings, listing)
		}
	}

	return listings, nil
}

// openAfter is open for a board whose other lists failed with err: what could
// be read still counts, and the error is reported with it.
func (v *Visit) openAfter(failed error) func(context.Context, []link, func(string, link) (Listing, bool)) ([]Listing, error) {
	return func(ctx context.Context, links []link, read func(string, link) (Listing, bool)) ([]Listing, error) {
		listings, err := v.open(ctx, links, read)
		return listings, errors.Join(failed, err)
	}
}
