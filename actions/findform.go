package actions

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/services"
	"app/support/applyby"
	"app/support/formfill"
	"app/support/jobfeeds"
	"app/support/jobpost"
)

// FindForm works out where an application really goes. Many links only lead to
// another advert. If that one asks for an email, the application becomes one,
// and emailed is true. Otherwise the job is looked up on the employer's own
// hiring page. What it finds is remembered.
func FindForm(ctx context.Context, user *models.User, application *models.Application) (place formfill.Place, emailed bool, err error) {
	s := services.From(ctx)
	address := FormAddress(application)
	place = s.Sites.Find(ctx, address, s.FrontendURL)
	if application.Stage != "draft" || FormFree(ctx, application) != nil {
		return place, false, nil
	}

	if how, ok := emailOn(place, application.Company); ok {
		emailed, err = moveToEmail(ctx, user, application, how)
		if emailed || err != nil {
			return place, emailed, err
		}
	}
	if place.Advert {
		posting, err := postingOf(ctx, application)
		if err != nil {
			return place, false, err
		}
		location := ""
		if posting != nil {
			location = posting.Location
		}
		if form := jobfeeds.EmployersForm(ctx, application.Company, application.Title, location); form != "" {
			place = s.Sites.Find(ctx, form, s.FrontendURL)
		}
	}
	if !place.Advert && place.URL != address {
		err = KeepFormAddress(ctx, user, application.ID, place.URL)
	}

	return place, false, err
}

// emailOn reads the advert a link led to, for an address it tells people to
// apply to. The advert must be the same company's.
func emailOn(place formfill.Place, company string) (applyby.How, bool) {
	advert, ok := jobfeeds.AdvertOn(place.Page, place.URL)
	if !ok || !sameCompany(advert.Company, company) {
		return applyby.How{}, false
	}
	how := applyby.Read(jobpost.Parse(advert.Body).Sections)

	return how, how.Email != "" && !how.Unsure
}

func sameCompany(a, b string) bool {
	a, b = strings.ToLower(strings.TrimSpace(a)), strings.ToLower(strings.TrimSpace(b))

	return a != "" && b != "" && (strings.Contains(a, b) || strings.Contains(b, a))
}

// moveToEmail turns a web form application into an email, for this user and
// for everyone who applies to the job after them.
func moveToEmail(ctx context.Context, user *models.User, application *models.Application, how applyby.How) (bool, error) {
	posting, err := postingOf(ctx, application)
	if err != nil || posting == nil {
		return false, err
	}
	how.By = "email"
	if err := model.Update(ctx, posting, db.Values{"channel": "email", "apply_email": how.Email, "how_to_apply": db.NewJSON(how)}); err != nil {
		return false, fmt.Errorf("moving posting %s to email: %w", posting.ID, err)
	}

	err = db.Transaction(ctx, func(ctx context.Context) error {
		fresh, err := model.Query[models.Application]().WhereEq("user_id", user.ID).WhereEq("id", application.ID).LockForUpdate().First(ctx)
		if err != nil || fresh.Draft == nil {
			return err
		}
		draft := cloneDraft(fresh.Draft.V)
		draft.Channel, draft.By, draft.Instructions, draft.ApplyURL, draft.Form = "email", "email", how.Text, nil, nil
		// What only their form asked no longer matters.
		draft.Questions = slices.DeleteFunc(draft.Questions, func(q models.DraftQuestion) bool { return strings.TrimSpace(q.Answer) == "" })
		for _, doc := range how.Documents {
			if !slices.ContainsFunc(draft.Documents, func(d models.DraftDocument) bool { return d.Kind == doc.Kind }) {
				draft.Documents = append(draft.Documents, models.DraftDocument{ID: fmt.Sprintf("d%d", len(draft.Documents)+1), Kind: doc.Kind, Label: doc.Label, Required: doc.Required})
			}
		}
		if err := writeEmail(ctx, user, posting, fresh.Company, how, &draft); err != nil {
			return err
		}
		if err := saveDraft(ctx, user, &fresh, draft, fresh.UpdatedBy); err != nil {
			return err
		}
		if _, err := db.Table("applications").WhereEq("id", fresh.ID).Update(ctx, db.Values{"channel": "email", "updated_at": date.Now(ctx)}); err != nil {
			return err
		}
		fresh.Channel = "email"
		*application = fresh

		return nil
	})

	return err == nil && application.Channel == "email", err
}
