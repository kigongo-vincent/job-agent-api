package feature_test

import (
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/actions"
	"app/models"
	"app/support/applyby"
	"app/support/jobpost"
)

func TestApplicationsFollowTheAdvertsInstructions(t *testing.T) {
	client, user := autonomousUser(t, "autonomous")
	ctx := client.Context()
	start := func(advert string) models.Application {
		t.Helper()
		how := applyby.Read(jobpost.Parse(advert).Sections)
		channel, email := "ats", (*string)(nil)
		if how.Email != "" {
			channel, email = "email", &how.Email
		}
		if _, err := model.Query[models.JobPosting]().WhereEq("title", "Frontend Developer").
			Update(ctx, db.Values{"how_to_apply": db.NewJSON(how), "channel": channel, "apply_email": email}); err != nil {
			t.Fatal(err)
		}
		posting, err := model.Query[models.JobPosting]().WhereEq("title", "Frontend Developer").First(ctx)
		if err != nil {
			t.Fatal(err)
		}
		match, err := actions.MatchOf(ctx, &user, posting.ID)
		if err != nil {
			t.Fatal(err)
		}
		application, err := actions.StartApplication(ctx, &user, match)
		if err != nil {
			t.Fatal(err)
		}
		return *application
	}

	clear := start("<h3>How to apply</h3><p>Send your CV to jobs@matooke.example with the subject “[Position] - [Your Name]”.</p>")
	if d := clear.Draft.V; *d.To != "jobs@matooke.example" || *d.Subject != "Frontend Developer - "+user.Name || clear.Missing != 0 {
		t.Errorf("to %q, subject %q, missing %d", *d.To, *d.Subject, clear.Missing)
	}

	// Things only the user can do hold it back...
	extra := start("<h3>How to apply</h3><p>Send your CV, GitHub profile and a brief note on why you want this job to jobs@matooke.example.</p>")
	if extra.Missing != 1 || !strings.HasPrefix(extra.Draft.V.Instructions, "Send your CV") {
		t.Errorf("missing %d, draft %+v", extra.Missing, extra.Draft.V)
	}
	if unsure := start("<p>We build apps.</p><p>Contact: info@matooke.example</p>"); unsure.Missing != 1 {
		t.Errorf("an unclear address doesn't wait for the user: %+v", unsure.Draft.V)
	}

	paper := start("<h3>How to apply</h3><p>Deliver your CV in a sealed envelope to Plot 1, Kampala.</p>")
	if paper.Channel != "ats" || *paper.Needs != "Print and deliver it" {
		t.Errorf("channel %q, needs %q", paper.Channel, *paper.Needs)
	}
}
