// Package users lets admins find, change, suspend and delete accounts.
package users

import (
	"net/http"
	"strconv"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/services"
	"app/support/apierror"
)

var errSelf = apierror.New(http.StatusConflict, "own_account", "You can't do that to your own account.")

type Filters struct {
	Q      string `json:"q"`
	Status string `json:"status"`
}

func (f *Filters) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Q, rule.Max(200)),
		rule.Field(&f.Status, rule.In("", "active", "pending", "suspended", "admins")),
	)
}

func Index(r *web.Request) *web.Response {
	form, err := r.Query[Filters]()
	if err != nil {
		return web.Fail(err)
	}
	page, err := actions.AdminUsers(r, r.Page(20), form.Q, form.Status)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(page)
}

// Detail is one account with what it has done in the product.
type Detail struct {
	actions.AdminUser
	Headline  string                     `json:"headline"`
	Location  string                     `json:"location"`
	Skills    []string                   `json:"skills"`
	Roles     []string                   `json:"roles"`
	Autonomy  string                     `json:"autonomy"`
	Documents int                        `json:"documents"`
	Stages    map[string]int             `json:"stages"`
	Recent    []actions.AdminApplication `json:"recentApplications"`
}

func Show(r *web.Request) *web.Response {
	user, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	view, err := actions.AdminUserOf(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}
	detail := Detail{AdminUser: view, Skills: []string{}, Roles: []string{}, Stages: map[string]int{}}

	if workspace, err := model.Query[models.Workspace]().WhereEq("user_id", user.ID).First(r); err == nil {
		resume, market, search := workspace.ResumeOr(&user), workspace.MarketOr(), workspace.SearchOr()
		detail.Headline = resume.Headline
		detail.Location = resume.City
		for _, s := range resume.Skills {
			detail.Skills = append(detail.Skills, s.Name)
		}
		detail.Roles = append(detail.Roles, search.Titles...)
		if workspace.Settings != nil {
			detail.Autonomy = workspace.Settings.V.Autonomy.Level
		}
		if detail.Location == "" {
			detail.Location = market.CountryCode
		}
	} else if !db.IsNotFound(err) {
		return web.Fail(err)
	}

	if detail.Documents, err = model.Query[models.Document]().WhereEq("user_id", user.ID).Count(r); err != nil {
		return web.Fail(err)
	}
	stages, err := db.Select[actions.LabelCount](r, "select stage as label, count(*)::int as count from applications where user_id = ? group by stage", user.ID)
	if err != nil {
		return web.Fail(err)
	}
	for _, s := range stages {
		detail.Stages[s.Label] = s.Count
	}
	recent, err := actions.AdminApplications(r, r.Page(8), "", "", strconv.FormatInt(user.ID, 10))
	if err != nil {
		return web.Fail(err)
	}
	detail.Recent = recent.Items

	return web.JSON(detail)
}

type Change struct {
	Name      *string `json:"name"`
	Role      *string `json:"role"`
	Suspended *bool   `json:"suspended"`
	Activated *bool   `json:"activated"`
}

func (f *Change) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Min(1), rule.Max(255)),
		rule.Field(&f.Role, rule.In("user", models.RoleAdmin)),
	)
}

func Update(r *web.Request) *web.Response {
	form, err := r.Validate[Change]()
	if err != nil {
		return web.Fail(err)
	}
	user, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	self := user.ID == models.CurrentUser(r).ID
	if self && (form.Role != nil || form.Suspended != nil) {
		return web.Fail(errSelf)
	}

	values := db.Values{}
	now := date.Now(r)
	if form.Name != nil {
		values["name"] = *form.Name
	}
	if form.Role != nil {
		values["role"] = *form.Role
	}
	if form.Suspended != nil {
		values["suspended_at"] = nil
		if *form.Suspended {
			values["suspended_at"] = now
		}
	}
	if form.Activated != nil && *form.Activated && !user.IsActivated() {
		values["email_verified_at"] = now
	}
	if len(values) > 0 {
		if err := model.Update(r, &user, values); err != nil {
			return web.Fail(err)
		}
	}
	if form.Suspended != nil && *form.Suspended {
		// Sign them out everywhere now rather than at their next request.
		if _, err := db.Exec(r, "delete from sessions where user_id = ?", user.ID); err != nil {
			return web.Fail(err)
		}
	}

	view, err := actions.AdminUserOf(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(view)
}

// Destroy deletes the account and everything in it, files included.
func Destroy(r *web.Request) *web.Response {
	user, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	if user.ID == models.CurrentUser(r).ID {
		return web.Fail(errSelf)
	}

	paths, err := model.Query[models.Document]().WhereEq("user_id", user.ID).Pluck[string](r, "path")
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &user); err != nil {
		return web.Fail(err)
	}
	for _, path := range paths {
		if err := services.From(r).Files.Delete(r, path); err != nil {
			r.Report(err)
		}
	}

	return web.NoContent()
}

func find(r *web.Request) (models.User, error) {
	id, err := strconv.ParseInt(r.PathValue("user"), 10, 64)
	if err != nil {
		return models.User{}, apierror.ErrNotFound
	}
	return model.Query[models.User]().WhereEq("id", id).First(r)
}
