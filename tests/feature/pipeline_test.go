package feature_test

import (
	"testing"

	"app/models"
)

func TestTheBoardTracksApplicationsMadeOutsideTheAgent(t *testing.T) {
	client, _ := onboardedUser(t)

	created := client.PostJSON("/api/v1/applications", map[string]any{"title": "Analyst", "company": "Somewhere", "stage": "submitted"}).
		AssertCreated().
		AssertJSONPath("channel", "manual").
		AssertJSONPath("detail", "Added by you").
		JSON[models.Application]()

	client.PatchJSON("/api/v1/applications/"+created.ID, map[string]any{"stage": "interview", "detail": "Panel interview"}).
		AssertOK().
		AssertJSONPath("stage", "interview")
	client.AssertDatabaseMissing("applications", map[string]any{"id": created.ID, "responded_at": nil})

	client.PatchJSON("/api/v1/applications/"+created.ID, map[string]any{"stage": "nowhere"}).AssertStatus(422)

	client.DeleteJSON("/api/v1/applications/" + created.ID).AssertNoContent()
	client.PostJSON("/api/v1/applications", map[string]any{"id": created.ID, "title": "Analyst", "company": "Somewhere", "stage": "interview", "channel": "manual"}).
		AssertCreated().
		AssertJSONPath("id", created.ID)
}

func TestClearingClosedApplicationsKeepsTheRest(t *testing.T) {
	client, _ := onboardedUser(t)
	client.PostJSON("/api/v1/applications", map[string]any{"title": "A", "company": "One", "stage": "closed"}).AssertCreated()
	client.PostJSON("/api/v1/applications", map[string]any{"title": "B", "company": "Two", "stage": "offer"}).AssertCreated()

	client.DeleteJSON("/api/v1/applications?stage=closed").AssertNoContent()
	client.GetJSON("/api/v1/applications").AssertOK().AssertJSONCount("", 1).AssertJSONPath("0.title", "B")
}

func TestInsightsCountWhatTheUserSent(t *testing.T) {
	client, _ := onboardedUser(t)
	client.PostJSON("/api/v1/applications", map[string]any{"title": "A", "company": "One", "stage": "submitted"}).AssertCreated()
	client.PostJSON("/api/v1/applications", map[string]any{"title": "B", "company": "Two", "stage": "interview"}).AssertCreated()

	client.GetJSON("/api/v1/insights?period=7d").
		AssertOK().
		AssertJSONPath("kpis.applied.value", float64(2)).
		AssertJSONPath("kpis.responseRate.value", 0.5).
		AssertJSONCount("activity", 7).
		AssertJSONCount("timing", 7)
	client.GetJSON("/api/v1/insights?period=90d").AssertOK().AssertJSONCount("activity", 13)
	client.GetJSON("/api/v1/insights?period=1y").AssertOK().AssertJSONCount("activity", 5)
}

func TestHomeSummarisesTheAgentAndWhatNeedsTheUser(t *testing.T) {
	client, _ := onboardedUser(t)

	client.GetJSON("/api/v1/home/summary").
		AssertOK().
		AssertJSONPath("firstName", "Amina").
		AssertJSONPath("agent.status", "running").
		AssertJSONPath("nextSteps.0.done", true).
		AssertJSONPathWhere("counts.discovered", func(n float64) bool { return n == 3 })
}
