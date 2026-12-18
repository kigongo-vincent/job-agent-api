package feature_test

import (
	"testing"
)

type prepOverview struct {
	Stories []struct {
		ID string `json:"id"`
	} `json:"stories"`
	Topics []struct {
		ID   string `json:"id"`
		Done bool   `json:"done"`
	} `json:"topics"`
}

func TestStoriesAndTopicsKeepTheirPrepOverview(t *testing.T) {
	client, _ := onboardedUser(t)
	story := map[string]any{"title": "Fixed payments", "competency": "impact", "situation": "Late", "action": "Fixed", "result": "On time"}

	overview := client.PostJSON("/api/v1/prep/stories", story).AssertCreated().JSON[prepOverview]()
	story["title"] = "Fixed payment reconciliation"
	client.PutJSON("/api/v1/prep/stories/"+overview.Stories[0].ID, story).AssertOK().AssertJSONPath("stories.0.title", "Fixed payment reconciliation")
	client.DeleteJSON("/api/v1/prep/stories/"+overview.Stories[0].ID).AssertOK().AssertJSONCount("stories", 0)

	overview = client.PostJSON("/api/v1/prep/topics", map[string]any{"label": "System design"}).AssertCreated().JSON[prepOverview]()
	client.PatchJSON("/api/v1/prep/topics/"+overview.Topics[0].ID, map[string]any{"done": true}).AssertOK().AssertJSONPath("topics.0.done", true)

	client.PostJSON("/api/v1/prep/stories", map[string]any{"title": "x", "competency": "charisma"}).AssertStatus(422)
}

func TestSettingsSaveAndATimedPauseEnds(t *testing.T) {
	client, _ := onboardedUser(t)
	settings := client.GetJSON("/api/v1/settings").AssertOK().AssertJSONPath("paused", false).JSON[map[string]any]()

	settings["paused"] = true
	settings["pausedUntil"] = "2000-01-01T00:00:00Z"
	settings["blocklist"] = []string{"Matooke Media"}
	settings["hideBlocked"] = true
	client.PutJSON("/api/v1/settings", settings).AssertOK().AssertJSONPath("paused", true)

	client.GetJSON("/api/v1/settings").AssertOK().AssertJSONPath("paused", false).AssertJSONPath("pausedUntil", nil)
	page := client.GetJSON("/api/v1/jobs?limit=50").AssertOK().JSON[jobsPage]()
	for _, job := range page.Items {
		if job.Title == "Frontend Developer" {
			t.Error("a blocked company's job is still listed")
		}
	}
}

func TestDeletingTheAccountRemovesEverything(t *testing.T) {
	client, user := onboardedUser(t)

	client.DeleteJSON("/api/v1/account").AssertNoContent()
	client.AssertDatabaseMissing("users", map[string]any{"id": user.ID})
	client.AssertDatabaseMissing("workspaces", map[string]any{"user_id": user.ID})
}
