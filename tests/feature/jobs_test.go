package feature_test

import (
	"slices"
	"testing"
	"time"

	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/models"
)

type jobsPage struct {
	Items []struct {
		ID      string   `json:"id"`
		Title   string   `json:"title"`
		Score   int      `json:"score"`
		Flags   []string `json:"flags"`
		State   string   `json:"state"`
		Blocker *string  `json:"blocker"`
	} `json:"items"`
	Counts     map[string]int `json:"counts"`
	NextCursor *string        `json:"nextCursor"`
}

func jobID(t *testing.T, page jobsPage, title string) string {
	t.Helper()
	for _, job := range page.Items {
		if job.Title == title {
			return job.ID
		}
	}
	t.Fatalf("no job titled %q", title)

	return ""
}

func TestJobsArePagedBestFirstWithCountsPerTab(t *testing.T) {
	client, _ := onboardedUser(t)

	first := client.GetJSON("/api/v1/jobs?limit=3").AssertOK().JSON[jobsPage]()
	if len(first.Items) != 3 || first.NextCursor == nil {
		t.Fatalf("expected 3 jobs and a next page, got %d and %v", len(first.Items), first.NextCursor)
	}
	if first.Items[0].Score < first.Items[2].Score {
		t.Errorf("jobs aren't sorted best first: %d then %d", first.Items[0].Score, first.Items[2].Score)
	}
	if first.Counts["flagged"] != 1 {
		t.Errorf("expected the scam posting in the flagged tab, got %d", first.Counts["flagged"])
	}

	second := client.GetJSON("/api/v1/jobs?limit=3&cursor=" + *first.NextCursor).AssertOK().JSON[jobsPage]()
	if second.Items[0].ID == first.Items[0].ID {
		t.Error("the second page repeated the first")
	}

	remote := client.GetJSON("/api/v1/jobs?limit=50&workModes=remote").AssertOK().JSON[jobsPage]()
	if len(remote.Items) != 2 {
		t.Errorf("expected 2 remote jobs, got %d", len(remote.Items))
	}
}

func TestFlaggedJobsAreNeverAppliedTo(t *testing.T) {
	client, _ := onboardedUser(t)
	page := client.GetJSON("/api/v1/jobs?filter=flagged").AssertOK().JSON[jobsPage]()

	client.PostJSON("/api/v1/jobs/"+page.Items[0].ID+"/apply", nil).
		AssertStatus(422).
		AssertJSONPath("error.code", "flagged")
}

func TestApplyingHoldsADraftUntilQuestionsAndDocumentsAreFilled(t *testing.T) {
	client, user := onboardedUser(t, laraveltest.FakeDisk("local"))
	page := client.GetJSON("/api/v1/jobs?limit=50").AssertOK().JSON[jobsPage]()
	id := jobID(t, page, "Software Engineer")

	client.PostJSON("/api/v1/jobs/"+id+"/apply", nil).AssertOK().AssertJSONPath("state", "applied")
	applications := client.GetJSON("/api/v1/applications").AssertOK().JSON[[]models.Application]()
	if len(applications) != 1 || applications[0].Stage != "draft" {
		t.Fatalf("expected one draft, got %+v", applications)
	}
	app := applications[0]
	if app.Missing != 5 {
		t.Errorf("expected 2 questions and 3 documents missing, got %d (%v)", app.Missing, *app.Needs)
	}

	client.PostJSON("/api/v1/applications/"+app.ID+"/send", map[string]any{"answers": map[string]string{}, "documents": map[string]any{}, "message": nil}).
		AssertStatus(422).
		AssertJSONPath("error.code", "incomplete")

	for _, kind := range []string{"transcript", "id"} {
		client.Upload("/api/v1/documents", map[string][]string{"kind": {kind}}, webtest.File{Field: "file", Name: kind + ".pdf", Content: pdf}).AssertCreated()
	}
	client.Upload("/api/v1/documents", map[string][]string{"kind": {"cv"}}, webtest.File{Field: "file", Name: "cv.pdf", Content: pdf}).AssertCreated()

	// Documents added after the draft was made count straight away in the list.
	client.GetJSON("/api/v1/applications").AssertOK().AssertJSONPath("0.missing", float64(2)).AssertJSONPath("0.needs", "2 questions")

	client.GetJSON("/api/v1/applications/"+app.ID+"/draft").
		AssertOK().
		AssertJSONPathWhere("documents.0.docId", func(id string) bool { return id != "" })

	client.PostJSON("/api/v1/applications/"+app.ID+"/send", map[string]any{
		"answers": map[string]string{"notice": "1 month", "salary": "4,500,000"}, "documents": map[string]any{}, "message": nil,
	}).AssertOK().AssertJSONPath("stage", "submitted")

	client.AssertDatabaseHas("applications", map[string]any{"id": app.ID, "user_id": user.ID, "stage": "submitted"})
}

func TestEarlierAnswersFillTheNextDraft(t *testing.T) {
	client, _ := onboardedUser(t)
	page := client.GetJSON("/api/v1/jobs?limit=50").AssertOK().JSON[jobsPage]()

	client.PostJSON("/api/v1/jobs/"+jobID(t, page, "Software Engineer")+"/apply", nil).AssertOK()
	first := client.GetJSON("/api/v1/applications").AssertOK().JSON[[]models.Application]()[0]
	client.PutJSON("/api/v1/applications/"+first.ID+"/draft", map[string]any{
		"answers": map[string]string{"notice": "2 weeks"}, "documents": map[string]any{}, "message": nil,
	}).AssertOK().AssertJSONPath("questions.0.answer", "2 weeks")

	client.PostJSON("/api/v1/jobs/"+jobID(t, page, "Graduate Trainee: Technology")+"/apply", nil).AssertOK()
	latest := client.GetJSON("/api/v1/applications").AssertOK().JSON[[]models.Application]()[0]
	client.GetJSON("/api/v1/applications/"+latest.ID+"/draft").AssertOK().AssertJSONPath("questions.0.answer", "2 weeks")
}

func TestUndoingAnApplyPutsTheJobBack(t *testing.T) {
	client, _ := onboardedUser(t)
	page := client.GetJSON("/api/v1/jobs?limit=50").AssertOK().JSON[jobsPage]()
	id := jobID(t, page, "Frontend Developer")

	client.PostJSON("/api/v1/jobs/"+id+"/apply", nil).AssertOK()
	client.DeleteJSON("/api/v1/jobs/"+id+"/apply").AssertOK().AssertJSONPath("state", "new")
	client.GetJSON("/api/v1/applications").AssertOK().AssertJSONCount("", 0)
}

func TestSavingAndRatingAJob(t *testing.T) {
	client, _ := onboardedUser(t)
	page := client.GetJSON("/api/v1/jobs").AssertOK().JSON[jobsPage]()
	id := page.Items[0].ID

	client.PatchJSON("/api/v1/jobs/"+id, map[string]any{"state": "saved", "feedback": "up"}).
		AssertOK().
		AssertJSONPath("state", "saved").
		AssertJSONPath("feedback", "up")
	client.PatchJSON("/api/v1/jobs/"+id, map[string]any{"feedback": nil}).AssertOK().AssertJSONPath("feedback", nil)
	client.GetJSON("/api/v1/jobs/"+id).AssertOK().AssertJSONPath("profile.openRoles", float64(2))
}

func TestOneUsersDataIsInvisibleToAnother(t *testing.T) {
	client, _ := onboardedUser(t)
	client.PostJSON("/api/v1/applications", map[string]any{"title": "Analyst", "company": "Somewhere", "stage": "submitted"}).AssertCreated()
	mine := client.GetJSON("/api/v1/applications").AssertOK().JSON[[]models.Application]()[0]

	stranger, err := factories.User.Create(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	other := client.NewBrowser().ActingAs(&stranger)
	other.GetJSON("/api/v1/applications").AssertOK().AssertJSONCount("", 0)
	other.PatchJSON("/api/v1/applications/"+mine.ID, map[string]any{"stage": "closed"}).AssertNotFound()
	other.DeleteJSON("/api/v1/applications/" + mine.ID).AssertNotFound()
}

func TestAppliedJobsAreHiddenUnlessAskedForAndJobsCanBeSorted(t *testing.T) {
	client, _ := onboardedUser(t, laraveltest.FakeDisk("local"))
	before := client.GetJSON("/api/v1/jobs?limit=50").AssertOK().JSON[jobsPage]()
	id := jobID(t, before, "Software Engineer")
	client.PostJSON("/api/v1/jobs/"+id+"/apply", nil).AssertOK()

	listed := func(query string) bool {
		page := client.GetJSON("/api/v1/jobs?limit=50" + query).AssertOK().JSON[jobsPage]()
		return slices.ContainsFunc(page.Items, func(j struct {
			ID      string   `json:"id"`
			Title   string   `json:"title"`
			Score   int      `json:"score"`
			Flags   []string `json:"flags"`
			State   string   `json:"state"`
			Blocker *string  `json:"blocker"`
		}) bool {
			return j.ID == id
		})
	}
	if listed("") || !listed("&showApplied=true") {
		t.Errorf("applied job listed: %v by default, %v when asked for", listed(""), listed("&showApplied=true"))
	}

	type dated struct {
		Items []struct {
			PostedAt time.Time  `json:"postedAt"`
			Deadline *time.Time `json:"deadline"`
		} `json:"items"`
	}
	newest := client.GetJSON("/api/v1/jobs?limit=50&sort=newest").AssertOK().JSON[dated]().Items
	for i := 1; i < len(newest); i++ {
		if newest[i].PostedAt.After(newest[i-1].PostedAt) {
			t.Errorf("job %d is newer than the one before", i)
		}
	}
	closing := client.GetJSON("/api/v1/jobs?limit=50&sort=closing").AssertOK().JSON[dated]().Items
	for i := 1; i < len(closing); i++ {
		if a, b := closing[i-1].Deadline, closing[i].Deadline; b != nil && (a == nil || b.Before(*a)) {
			t.Errorf("job %d closes before the one above it", i)
		}
	}
}
