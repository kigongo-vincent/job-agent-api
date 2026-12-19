package jobs

import (
	"context"

	"go.laravel.com/queue"

	"app/actions"
	"app/services"
)

// LookForNewRoles sends the crawler and the web search out for roles a user has
// just asked for, instead of leaving them until the next scheduled run.
func LookForNewRoles(ctx context.Context, userID int64) error {
	if !services.From(ctx).Env.Bool("CRAWL_ON_SIGNUP", true) {
		return nil
	}
	runs, err := actions.StartEnabledCrawls(ctx, "new search")
	for _, run := range runs {
		if _, dispatchErr := queue.Dispatch(ctx, CrawlJobs{RunID: run.ID}); dispatchErr != nil {
			return dispatchErr
		}
	}
	if err != nil {
		return err
	}
	if running, err := actions.WebSearchRunning(ctx, userID); err != nil || running {
		return err
	}
	_, err = queue.Dispatch(ctx, SearchJobsWithAI{UserID: userID})

	return err
}
