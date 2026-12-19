package feature_test

import (
	"slices"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/actions"
	"app/models"
	"app/support/fit"
)

func TestJobsTheUserCantGetAreRuledOut(t *testing.T) {
	client, user := onboardedUser(t)
	ctx := client.Context()

	posting, err := model.Query[models.JobPosting]().WhereEq("title", "Backend Engineer (Go)").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	_, err = model.Query[models.JobPosting]().WhereEq("id", posting.ID).
		Update(ctx, db.Values{"title": "Senior Backend Engineer (Go)", "location": "Remote · US only", "work_mode": "remote"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := actions.RescoreEveryone(ctx); err != nil {
		t.Fatal(err)
	}

	match, err := model.Query[models.JobMatch]().WhereEq("user_id", user.ID).WhereEq("job_posting_id", posting.ID).First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if match.Blocker == nil || match.Score >= actions.FairMatch {
		t.Fatalf("a senior job for people in the US scored %d with blocker %v", match.Score, match.Blocker)
	}
	for _, name := range []string{"Level", "Location"} {
		if !slices.ContainsFunc(match.Checks.V, func(c fit.Check) bool { return c.Name == name && c.Answer == fit.No }) {
			t.Errorf("the %s check doesn't say no: %+v", name, match.Checks.V)
		}
	}

	page := client.GetJSON("/api/v1/jobs?limit=50").AssertOK().JSON[jobsPage]()
	ruledOut := false
	for _, job := range page.Items {
		if ruledOut && job.Blocker == nil {
			t.Errorf("%q is listed below ruled-out jobs", job.Title)
		}
		ruledOut = ruledOut || job.Blocker != nil
	}
	if !ruledOut {
		t.Error("the list doesn't say which jobs are ruled out")
	}
	for _, job := range client.GetJSON("/api/v1/jobs?filter=new&limit=50").AssertOK().JSON[jobsPage]().Items {
		if job.Title == "Senior Backend Engineer (Go)" {
			t.Error("a ruled-out job is listed as new")
		}
	}
}

func TestTheAgentNeverAppliesToARuledOutJob(t *testing.T) {
	client, user := autonomousUser(t, "autonomous")
	ctx := client.Context()
	workspace, err := actions.WorkspaceOf(ctx, &user)
	if err != nil {
		t.Fatal(err)
	}
	posting, err := model.Query[models.JobPosting]().WhereEq("title", "Frontend Developer").First(ctx)
	if err != nil {
		t.Fatal(err)
	}

	picked := func(blocker *string) bool {
		t.Helper()
		_, err := model.Query[models.JobMatch]().WhereEq("user_id", user.ID).WhereEq("job_posting_id", posting.ID).
			Update(ctx, db.Values{"score": 95, "blocker": blocker})
		if err != nil {
			t.Fatal(err)
		}
		matches, err := actions.JobsToApplyTo(ctx, &user, workspace.SettingsOr(), 10)
		if err != nil {
			t.Fatal(err)
		}
		return slices.ContainsFunc(matches, func(m models.JobMatch) bool { return m.JobPostingID == posting.ID })
	}
	if !picked(nil) {
		t.Error("a strong match isn't applied to")
	}
	if picked(new("A senior role.")) {
		t.Error("a ruled-out job is applied to")
	}
}
