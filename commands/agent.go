package commands

import (
	"context"
	"errors"
	"fmt"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/actions"
	"app/jobs"
	"app/models"
)

// FetchJobs crawls every enabled job board now, in this process.
type FetchJobs struct{}

func (*FetchJobs) Name() string        { return "jobs:fetch" }
func (*FetchJobs) Description() string { return "Crawl the enabled job boards now and score new jobs" }

func (*FetchJobs) Run(ctx context.Context, c *console.Console) error {
	settings, err := actions.CrawlerSettingsOf(ctx)
	if err != nil {
		return err
	}
	for _, name := range actions.SourceNames() {
		if !settings.Sources.V[name].Enabled {
			continue
		}
		run, err := actions.StartCrawl(ctx, name, "command")
		if errors.Is(err, actions.ErrCrawlRunning) {
			c.Line(name + ": already running.")
			continue
		}
		if err != nil {
			return err
		}
		if err := actions.RunCrawl(ctx, run.ID); err != nil {
			return err
		}
		c.Line(name + ": done.")
	}

	return nil
}

// RescoreJobs scores every recent job again for everyone.
type RescoreJobs struct{}

func (*RescoreJobs) Name() string        { return "jobs:rescore" }
func (*RescoreJobs) Description() string { return "Score all recent jobs again for every user" }

func (*RescoreJobs) Run(ctx context.Context, c *console.Console) error {
	n, err := actions.RescoreEveryone(ctx)
	if err != nil {
		return err
	}
	c.Line(fmt.Sprintf("%d jobs scored.", n))

	return nil
}

// SyncInbox reads employer replies in Gmail and moves applications along.
type SyncInbox struct{}

func (*SyncInbox) Name() string { return "mail:sync" }
func (*SyncInbox) Description() string {
	return "Read replies to sent applications and update their stages"
}

func (*SyncInbox) Run(ctx context.Context, c *console.Console) error {
	n, err := actions.SyncInbox(ctx)
	if err != nil {
		return err
	}
	c.Line(fmt.Sprintf("%d applications updated.", n))

	return nil
}

// Ticks run the agent's background work inside the queue worker, so a
// deployment that runs queue:work needs no cron entry for it.
var Ticks = []laravel.Tick{
	{
		Name:   "app.mail-sync",
		Every:  10 * time.Minute,
		Jitter: time.Minute,
		When:   onWorker,
		Run:    func(ctx context.Context) error { _, err := actions.SyncInbox(ctx); return err },
	},
	{
		Name:  "app.crawler",
		Every: time.Minute,
		When:  onWorker,
		Run:   queueDueCrawls,
	},
	{
		Name:   "app.auto-apply",
		Every:  5 * time.Minute,
		Jitter: 30 * time.Second,
		When:   onWorker,
		Run:    queueAutoApply,
	},
	{
		Name:   "app.ai-job-search",
		Every:  time.Hour,
		Jitter: 5 * time.Minute,
		When:   onWorker,
		Run:    queueDueWebSearches,
	},
}

func queueAutoApply(ctx context.Context) error {
	ids, err := actions.AutoApplyUsers(ctx)
	for _, id := range ids {
		if _, dispatchErr := queue.Dispatch(ctx, jobs.AutoApply{UserID: id}); dispatchErr != nil {
			err = errors.Join(err, dispatchErr)
		}
	}

	return err
}

func queueDueWebSearches(ctx context.Context) error {
	ids, err := actions.DueWebSearches(ctx)
	for _, id := range ids {
		if _, dispatchErr := queue.Dispatch(ctx, jobs.SearchJobsWithAI{UserID: id}); dispatchErr != nil {
			err = errors.Join(err, dispatchErr)
		}
	}

	return err
}

func queueDueCrawls(ctx context.Context) error {
	runs, err := actions.DueCrawls(ctx)
	for _, run := range runs {
		if _, dispatchErr := queue.Dispatch(ctx, jobs.CrawlJobs{RunID: run.ID}); dispatchErr != nil {
			err = errors.Join(err, dispatchErr)
		}
	}

	return err
}

func onWorker(host laravel.Host) bool { return host.Kind == laravel.HostWorker }

// RefreshDrafts recounts every draft against its owner's current documents.
type RefreshDrafts struct{}

func (*RefreshDrafts) Name() string { return "drafts:refresh" }
func (*RefreshDrafts) Description() string {
	return "Reattach documents to every draft and recount what's missing"
}

func (*RefreshDrafts) Run(ctx context.Context, c *console.Console) error {
	users, err := model.Query[models.User]().WhereRaw("id in (select user_id from applications where stage = 'draft')").Get(ctx)
	if err != nil {
		return err
	}
	for i := range users {
		if err := actions.RefreshDrafts(ctx, &users[i]); err != nil {
			return err
		}
	}
	c.Line(fmt.Sprintf("Refreshed drafts for %d people.", len(users)))

	return nil
}
