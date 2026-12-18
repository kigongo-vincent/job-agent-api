package actions

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/support/google"
)

// replyKinds run strongest first: an offer email often mentions an interview
// too, and a rejection rarely mentions either.
var replyKinds = []struct {
	stage string
	words []string
}{
	{"offer", []string{"offer letter", "pleased to offer", "happy to offer", "job offer", "extend an offer", "offer of employment"}},
	{"closed", []string{"unfortunately", "not be moving forward", "not moving forward", "other candidates", "not been successful", "unsuccessful", "regret to inform", "position has been filled", "decided not to proceed"}},
	{"interview", []string{"interview", "schedule a call", "book a time", "calendly.com", "availability", "meet with", "phone screen", "assessment"}},
}

var stageRank = map[string]int{"submitted": 1, "responded": 2, "interview": 3, "offer": 4}

// classifyReply reads one employer reply and returns the stage it points to.
func classifyReply(m google.Message) string {
	text := strings.ToLower(m.Subject + " " + m.Snippet)
	for _, kind := range replyKinds {
		for _, word := range kind.words {
			if strings.Contains(text, word) {
				return kind.stage
			}
		}
	}

	return "responded"
}

// SyncInbox reads replies to applications sent from Gmail and moves each one
// forward. It returns how many applications changed.
func SyncInbox(ctx context.Context) (int, error) {
	applications, err := model.Query[models.Application]().
		WhereNotNull("gmail_thread_id").
		WhereIn("stage", []string{"submitted", "responded", "interview"}).
		Get(ctx)
	if err != nil {
		return 0, fmt.Errorf("loading sent applications: %w", err)
	}

	users := map[int64]*models.User{}
	changed := 0
	for _, application := range applications {
		user, ok := users[application.UserID]
		if !ok {
			found, err := model.Query[models.User]().WhereEq("id", application.UserID).First(ctx)
			if err != nil {
				return changed, err
			}
			user = &found
			users[application.UserID] = user
		}
		if !user.GoogleGrants.V.GmailRead {
			continue
		}

		moved, err := syncApplication(ctx, user, application)
		if err != nil {
			// One user's expired Google access shouldn't stop everyone else's sync.
			slog.Warn("inbox sync skipped an application", "application", application.ID, "error", err)
			continue
		}
		if moved {
			changed++
		}
	}

	return changed, nil
}

func syncApplication(ctx context.Context, user *models.User, application models.Application) (bool, error) {
	replies, err := repliesTo(ctx, user, application)
	if err != nil {
		return false, err
	}

	now := date.Now(ctx)
	values := db.Values{"synced_at": now}
	moved := false
	stage := application.Stage
	for _, reply := range replies {
		next := classifyReply(reply)
		if !advances(stage, next) {
			continue
		}
		stage, moved = next, true
		values["stage"] = next
		values["detail"] = replyDetail(reply)
		values["updated_by"] = "inbox_ai"
		switch next {
		case "responded":
			values["responded_at"] = reply.Received
		case "interview":
			values["interviewed_at"] = reply.Received
		case "offer":
			values["offered_at"] = reply.Received
		}
		if application.RespondedAt == nil {
			values["responded_at"] = reply.Received
		}
	}

	return moved, model.Update(ctx, &application, values)
}

// repliesTo returns the messages, oldest first, that came back from the
// employer: the Gmail thread the application started, plus anything else
// sent from its address after it went out.
func repliesTo(ctx context.Context, user *models.User, application models.Application) ([]google.Message, error) {
	messages, err := google.Thread(ctx, user, *application.GmailThreadID)
	if err != nil {
		return nil, err
	}
	since := application.UpdatedAt
	if application.SubmittedAt != nil {
		since = *application.SubmittedAt
	}
	if application.SentTo != nil && *application.SentTo != "" {
		more, err := google.Search(ctx, user, fmt.Sprintf("from:%s after:%d", *application.SentTo, since.Add(-time.Minute).Unix()))
		if err != nil {
			return nil, err
		}
		messages = append(messages, more...)
	}

	seen := map[string]bool{}
	var replies []google.Message
	for _, m := range messages {
		if seen[m.ID] || strings.Contains(strings.ToLower(m.From), strings.ToLower(user.Email)) || m.Received.Before(since) {
			continue
		}
		seen[m.ID] = true
		replies = append(replies, m)
	}
	slices.SortFunc(replies, func(a, b google.Message) int { return a.Received.Compare(b.Received) })

	return replies, nil
}

func advances(from, to string) bool {
	if from == "closed" {
		return false
	}
	if to == "closed" {
		return from != "offer"
	}

	return stageRank[to] > stageRank[from]
}

func replyDetail(m google.Message) string {
	snippet := strings.TrimSpace(m.Snippet)
	if len([]rune(snippet)) > 90 {
		snippet = string([]rune(snippet)[:90]) + "…"
	}

	return "Reply: “" + snippet + "”"
}
