// Package jobfeeds reads job listings from public job boards.
//
// Boards come in two shapes. A feed returns whole adverts in one response; it's
// skipped when it hasn't changed since the last visit. A page board lists links;
// only the pages of jobs that are new and wanted are opened.
package jobfeeds

import (
	"context"
	"time"
)

// Listing is one opening as a board publishes it.
type Listing struct {
	Source      string
	ExternalID  string
	Title       string
	Company     string
	CompanyLogo string
	CompanyURL  string
	Location    string
	// WorkMode is remote unless the board says otherwise; local boards list
	// onsite roles.
	WorkMode string
	Salary   string
	URL      string
	// Body is the whole advert, as the board's HTML. It's only parsed if the
	// listing is going to be saved.
	Body     string
	Tags     []string
	PostedAt time.Time
	Deadline *time.Time
}

// Feed reads one board. A feed may ignore terms it can't search by; the caller
// filters by title either way.
type Feed func(ctx context.Context, visit *Visit) ([]Listing, error)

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
	"Greenhouse":          Greenhouse,
	"Lever":               Lever,
	"Ashby":               Ashby,
}
