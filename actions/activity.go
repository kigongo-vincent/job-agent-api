package actions

import (
	"context"
	"log/slog"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

// AgentTask records what the agent is doing for a user, a step at a time, so
// the app can stream it. Recording never fails the work itself: a nil
// *AgentTask, or one that couldn't be saved, quietly does nothing.
type AgentTask struct {
	ctx context.Context
	row *models.AgentActivity
}

// StartActivity begins an activity with its first step.
func StartActivity(ctx context.Context, userID int64, kind, title, firstStep string) *AgentTask {
	now := date.Now(ctx)
	row := models.AgentActivity{
		UserID: userID,
		Kind:   kind,
		Status: models.ActivityRunning,
		Title:  title,
		Steps:  db.NewJSON([]models.ActivityStep{{At: now, Text: firstStep}}),
	}
	if err := model.Create(ctx, &row); err != nil {
		slog.WarnContext(ctx, "The agent activity wasn't recorded.", "kind", kind, "error", err)
		return nil
	}

	return &AgentTask{ctx: ctx, row: &row}
}

// For links the activity to the application it's about.
func (a *AgentTask) For(applicationID string) *AgentTask {
	if a == nil {
		return nil
	}
	a.row.ApplicationID = &applicationID
	a.save(db.Values{"application_id": applicationID})

	return a
}

// Step adds what the agent is doing now.
func (a *AgentTask) Step(text string) {
	if a == nil {
		return
	}
	a.add(text)
	a.save(nil)
}

// Done finishes the activity with its outcome.
func (a *AgentTask) Done(outcome string) { a.finish(models.ActivityDone, outcome) }

// Fail finishes the activity with what went wrong.
func (a *AgentTask) Fail(reason string) { a.finish(models.ActivityFailed, reason) }

func (a *AgentTask) finish(status, text string) {
	if a == nil || a.row.Status != models.ActivityRunning {
		return
	}
	a.add(text)
	now := date.Now(a.ctx)
	a.row.Status, a.row.FinishedAt = status, &now
	a.save(db.Values{"status": status, "finished_at": now})
}

func (a *AgentTask) add(text string) {
	a.row.Steps.V = append(a.row.Steps.V, models.ActivityStep{At: date.Now(a.ctx), Text: text})
}

// save writes through the table: model.Update skips fields already changed
// on the struct, and steps change on every call.
func (a *AgentTask) save(values db.Values) {
	if values == nil {
		values = db.Values{}
	}
	values["steps"] = a.row.Steps
	values["updated_at"] = date.Now(a.ctx)
	if _, err := db.Table("agent_activities").WhereEq("id", a.row.ID).Update(a.ctx, values); err != nil {
		slog.WarnContext(a.ctx, "The agent activity wasn't updated.", "activity", a.row.ID, "error", err)
	}
}
