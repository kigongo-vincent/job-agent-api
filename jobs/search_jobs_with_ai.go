package jobs

import (
	"context"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/actions"
	"app/models"
)

// SearchJobsWithAI has Claude search the web for jobs for one user.
type SearchJobsWithAI struct {
	UserID int64
}

func (SearchJobsWithAI) JobName() string { return "jobs.ai-search" }

func (SearchJobsWithAI) JobOptions() queue.Options {
	// A failed search was already billed; retrying would bill it again.
	return queue.Options{Tries: 1, Timeout: 5 * time.Minute}
}

func (j SearchJobsWithAI) Handle(ctx context.Context) error {
	user, err := model.Query[models.User]().WhereEq("id", j.UserID).First(ctx)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = actions.SearchJobsWithAI(ctx, &user)

	return err
}
