// Package onboarding saves each onboarding screen. Every action answers with
// the whole onboarding state, so the app can resume on any device.
package onboarding

import (
	"fmt"
	"net/http"
	"os"
	"strings"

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
	"app/support/forms"
)

type Step struct {
	Step string `json:"step"`
}

func (f *Step) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Step, rule.Required, rule.In(models.OnboardingSteps...)))
}

func Show(r *web.Request) *web.Response {
	workspace, err := actions.WorkspaceOf(r, models.CurrentUser(r))
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(actions.OnboardingStateOf(workspace))
}

// Update skips the connect step when the user moves on without granting Google.
func Update(r *web.Request) *web.Response {
	form, err := r.Validate[Step]()
	if err != nil {
		return web.Fail(err)
	}

	return save(r, func(w *models.Workspace) {
		if form.Step == "done" && w.OnboardingStep == "connect" {
			w.Advance("connect")
		}
	})
}

type CV struct {
	File *web.Upload `json:"file"`
}

func (f *CV) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.File, rule.Required, rule.File, rule.Mimes("pdf", "doc", "docx"), rule.Max(10*1024)))
}

// StoreCV keeps the uploaded CV in the user's documents and starts their
// profile from what it says; the profile step that follows lets them correct it.
func StoreCV(r *web.Request) *web.Response {
	form, err := r.Validate[CV]()
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	if user.OnboardedAt != nil {
		return web.Fail(errFinished)
	}

	data, err := os.ReadFile(form.File.Path())
	if err != nil {
		return web.Fail(err)
	}
	path, err := services.From(r).Files.Put(r, fmt.Sprintf("documents/%d", user.ID), form.File)
	if err != nil {
		return web.Fail(err)
	}

	return startFromCV(r, models.Document{FileName: form.File.Name, Mime: form.File.ContentType(), SizeBytes: form.File.Size, Path: path}, data)
}

type DriveCV struct {
	FileID string `json:"fileId"`
}

func (f *DriveCV) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.FileID, rule.Required, rule.Max(200)))
}

// StoreDriveCV is StoreCV for a file picked in Google Drive.
func StoreDriveCV(r *web.Request) *web.Response {
	form, err := r.Validate[DriveCV]()
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	if user.OnboardedAt != nil {
		return web.Fail(errFinished)
	}

	file, err := actions.DownloadFromDrive(r, user, form.FileID, "cv")
	if err != nil {
		return web.Fail(err)
	}
	path, err := services.From(r).Files.PutBytes(r, fmt.Sprintf("documents/%d", user.ID), file.Ext, file.Data)
	if err != nil {
		return web.Fail(err)
	}

	return startFromCV(r, models.Document{
		FileName: file.Name, Mime: file.Mime, SizeBytes: int64(len(file.Data)), Path: path,
		DriveFileID: &file.File.ID, DriveLink: &file.File.WebViewLink,
	}, file.Data)
}

// startFromCV replaces the user's CV with the stored document and fills their
// profile from its contents.
func startFromCV(r *web.Request, document models.Document, data []byte) *web.Response {
	user := models.CurrentUser(r)
	if _, err := model.Query[models.Document]().
		WhereEq("user_id", user.ID).
		WhereEq("kind", "cv").
		WhereNull("deleted_at").
		Update(r, db.Values{"deleted_at": date.Now(r)}); err != nil {
		return web.Fail(err)
	}
	document.UserID, document.Kind, document.Label, document.AutoAttach = user.ID, "cv", "CV", true
	if err := model.Create(r, &document); err != nil {
		return web.Fail(err)
	}

	workspace, err := actions.WorkspaceOf(r, user)
	if err != nil {
		return web.Fail(err)
	}
	resume := actions.ReadCV(r, user, document.FileName, data, workspace.ResumeOr(user))

	return save(r, func(w *models.Workspace) {
		w.Resume = new(db.NewJSON(resume))
		w.Advance("cv")
	})
}

type Manual struct {
	FullName string   `json:"fullName"`
	Headline string   `json:"headline"`
	Phone    string   `json:"phone"`
	City     string   `json:"city"`
	Skills   []string `json:"skills"`
	Story    string   `json:"story"`
}

func (f *Manual) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.FullName, rule.Required, rule.Max(255)),
		rule.Field(&f.Headline, rule.Max(255)),
		rule.Field(&f.Phone, rule.Max(40)),
		rule.Field(&f.City, rule.Max(120)),
		rule.Field(&f.Skills, rule.Max(50), rule.Each(rule.Max(80))),
		rule.Field(&f.Story, rule.Max(5000)),
	)
}

// StoreManual starts a profile for someone without a CV.
func StoreManual(r *web.Request) *web.Response {
	form, err := r.Validate[Manual]()
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)

	skills := []models.Skill{}
	for _, name := range form.Skills {
		skills = append(skills, models.Skill{Name: name})
	}
	summary := []rune(strings.TrimSpace(form.Story))
	if len(summary) > 280 {
		summary = summary[:280]
	}

	return save(r, func(w *models.Workspace) {
		w.Resume = new(db.NewJSON(models.Resume{
			FullName:    form.FullName,
			Headline:    form.Headline,
			Email:       user.Email,
			Phone:       form.Phone,
			City:        form.City,
			CountryCode: w.MarketOr().CountryCode,
			Summary:     string(summary),
			Links:       []models.Link{},
			Skills:      skills,
			Experience:  []models.Experience{},
			Education:   []models.Education{},
			Source:      "manual",
		}))
		w.Advance("cv")
	})
}

func UpdateProfile(r *web.Request) *web.Response {
	resume, err := r.Validate[forms.Resume]()
	if err != nil {
		return web.Fail(err)
	}

	return save(r, func(w *models.Workspace) {
		w.Resume = new(db.NewJSON(models.Resume(resume)))
		w.Advance("profile")
	})
}

func UpdateMarket(r *web.Request) *web.Response {
	market, err := r.Validate[forms.Market]()
	if err != nil {
		return web.Fail(err)
	}

	return save(r, func(w *models.Workspace) {
		w.Market = new(db.NewJSON(models.Market(market)))
		w.Advance("market")
	})
}

func UpdateSearch(r *web.Request) *web.Response {
	search, err := r.Validate[forms.Search]()
	if err != nil {
		return web.Fail(err)
	}

	return save(r, func(w *models.Workspace) {
		w.Search = new(db.NewJSON(models.Search(search)))
		w.Advance("roles")
	})
}

func UpdateAutonomy(r *web.Request) *web.Response {
	autonomy, err := r.Validate[forms.Autonomy]()
	if err != nil {
		return web.Fail(err)
	}

	return save(r, func(w *models.Workspace) {
		settings := w.SettingsOr()
		settings.Autonomy = models.Autonomy(autonomy)
		w.Settings = new(db.NewJSON(settings))
		w.Advance("autonomy")
		// Nothing left to ask for when sign-in already granted it all.
		if models.CurrentUser(r).GoogleGrants.V.All() && w.OnboardingStep == "connect" {
			w.Advance("connect")
		}
	})
}

// save changes the user's workspace and answers with the onboarding state.
// Once onboarding is finished, it can't be changed from here.
var errFinished = apierror.New(http.StatusConflict, "onboarding_finished", "Onboarding is already finished. Change this in your profile or settings.")

func save(r *web.Request, change func(*models.Workspace)) *web.Response {
	user := models.CurrentUser(r)
	if user.OnboardedAt != nil {
		return web.Fail(errFinished)
	}

	workspace, err := actions.WorkspaceOf(r, user)
	if err != nil {
		return web.Fail(err)
	}
	change(workspace)
	if err := model.Save(r, workspace); err != nil {
		return web.Fail(err)
	}

	return web.JSON(actions.OnboardingStateOf(workspace))
}
