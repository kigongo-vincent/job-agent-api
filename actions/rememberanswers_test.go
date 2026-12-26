package actions

import (
	"testing"

	"app/models"
)

func TestAnswersAboutOneEmployerStayWithThem(t *testing.T) {
	for label, want := range map[string]bool{
		"What is your notice period?":             true,
		"Tell us your notice period":              true,
		"Do you know anyone who works for us?":    false,
		"Have you applied to Acme before?":        false,
		"Have you worked at this company before?": false,
	} {
		if got := reusable(models.DraftQuestion{Label: label, Kind: "text", Answer: "x"}, "Acme"); got != want {
			t.Errorf("%q: reusable = %v, want %v", label, got, want)
		}
	}
}
