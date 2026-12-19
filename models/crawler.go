package models

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/support/jobfeeds"
)

// CrawlerSettings is the single row of switches admins use to steer the job
// crawler.
type CrawlerSettings struct {
	model.Model
	ID          int64                             `json:"-"`
	Paused      bool                              `json:"paused" db:",default"`
	ExtraTitles db.JSON[[]string]                 `json:"extraTitles"`
	Sources     db.JSON[map[string]CrawlerSource] `json:"-"`
	CreatedAt   time.Time                         `json:"-"`
	UpdatedAt   time.Time                         `json:"updatedAt"`
}

// CrawlerSource is how one job board is crawled.
type CrawlerSource struct {
	Enabled    bool `json:"enabled"`
	EveryHours int  `json:"everyHours"`
}

// Crawl run statuses. A run asked to stop while running is "cancelling" until
// the worker notices.
const (
	CrawlQueued     = "queued"
	CrawlRunning    = "running"
	CrawlCancelling = "cancelling"
	CrawlSucceeded  = "succeeded"
	CrawlFailed     = "failed"
	CrawlCancelled  = "cancelled"
)

// CrawlActive lists the statuses of a run that hasn't finished.
var CrawlActive = []string{CrawlQueued, CrawlRunning, CrawlCancelling}

// CrawlerRun is one pass over one job board.
type CrawlerRun struct {
	model.Model
	ID         string                    `json:"id" db:",ulid"`
	Source     string                    `json:"source"`
	Trigger    string                    `json:"trigger"`
	Status     string                    `json:"status"`
	Found      int                       `json:"found" db:",default"`
	Imported   int                       `json:"imported" db:",default"`
	Error      *string                   `json:"error"`
	Log        db.JSON[[]CrawlerLogLine] `json:"log"`
	StartedAt  *time.Time                `json:"startedAt"`
	FinishedAt *time.Time                `json:"finishedAt"`
	CreatedAt  time.Time                 `json:"createdAt"`
	UpdatedAt  time.Time                 `json:"updatedAt"`
}

// CrawlerVisit is how a board looked on its last complete crawl, so the next one
// can skip what hasn't changed. Scope is what that crawl was looking for.
type CrawlerVisit struct {
	model.Model
	ID        string                            `json:"id"`
	Scope     string                            `json:"scope"`
	Pages     db.JSON[map[string]jobfeeds.Page] `json:"pages"`
	CreatedAt time.Time                         `json:"created_at"`
	UpdatedAt time.Time                         `json:"updated_at"`
}

// CrawlerLogLine is one line of a run's live log.
type CrawlerLogLine struct {
	At   time.Time `json:"at"`
	Text string    `json:"text"`
	Kind string    `json:"kind,omitempty"`
}
