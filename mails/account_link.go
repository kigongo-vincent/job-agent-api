package mails

import (
	"fmt"

	"go.laravel.com/mail"
)

// AccountLink emails a one-time link that activates an account or resets its password.
type AccountLink struct {
	Name    string
	Link    string
	IsReset bool
}

func (m AccountLink) Build() mail.Message {
	if m.IsReset {
		return mail.Message{
			Subject: "Reset your Njia password",
			Text:    fmt.Sprintf("Hi %s,\n\nUse this link to choose a new password. It works once, for the next hour:\n\n%s\n\nIf you didn't ask for this, ignore this email. Your password stays the same.\n", m.Name, m.Link),
		}
	}

	return mail.Message{
		Subject: "Activate your Njia account",
		Text:    fmt.Sprintf("Hi %s,\n\nWelcome to Njia. Open this link to activate your account. It works once, for the next 24 hours:\n\n%s\n\nIf you didn't sign up, ignore this email.\n", m.Name, m.Link),
	}
}
