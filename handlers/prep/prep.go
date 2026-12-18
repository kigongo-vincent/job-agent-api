// Package prep is interview preparation: upcoming interviews, STAR stories, and study topics.
package prep

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

type Overview struct {
	Interviews []models.Interview `json:"interviews"`
	Stories    []models.Story     `json:"stories"`
	Topics     []models.Topic     `json:"topics"`
}

func Show(r *web.Request) *web.Response {
	return Respond(r)
}

// Respond answers with the whole prep overview, as every prep change does.
func Respond(r *web.Request) *web.Response {
	overview, err := overviewOf(r, models.CurrentUser(r))
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(overview)
}

func overviewOf(ctx context.Context, user *models.User) (Overview, error) {
	interviews, err := model.Query[models.Interview]().
		WhereEq("user_id", user.ID).
		WhereGe("at", date.Now(ctx).Add(-24*time.Hour)).
		OrderBy("at").
		Get(ctx)
	if err != nil {
		return Overview{}, err
	}

	stories, err := model.Query[models.Story]().WhereEq("user_id", user.ID).Latest().Get(ctx)
	if err != nil {
		return Overview{}, err
	}

	topics, err := model.Query[models.Topic]().WhereEq("user_id", user.ID).Oldest().Get(ctx)
	if err != nil {
		return Overview{}, err
	}

	return Overview{Interviews: interviews, Stories: stories, Topics: topics}, nil
}
