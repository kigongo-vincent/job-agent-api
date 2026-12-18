package jobs

import (
	"context"
	"time"

	"go.laravel.com/queue"

	"app/actions"
)

// CrawlJobs performs one queued crawler run.
type CrawlJobs struct {
	RunID string
}

func (CrawlJobs) JobName() string { return "crawler.run" }

func (CrawlJobs) JobOptions() queue.Options {
	return queue.Options{Tries: 1, Timeout: 10 * time.Minute}
}

func (j CrawlJobs) Handle(ctx context.Context) error {
	return actions.RunCrawl(ctx, j.RunID)
}
