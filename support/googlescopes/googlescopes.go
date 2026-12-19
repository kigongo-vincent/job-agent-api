// Package googlescopes maps the web app's grant names to Google OAuth scopes.
package googlescopes

import (
	"slices"

	"app/models"
)

const (
	GmailSend = "https://www.googleapis.com/auth/gmail.send"
	GmailRead = "https://www.googleapis.com/auth/gmail.readonly"
	Calendar  = "https://www.googleapis.com/auth/calendar.events"
	// Drive only reaches files the user picks or that Njia creates, which
	// Google treats as non-sensitive.
	Drive = "https://www.googleapis.com/auth/drive.file"
)

var byGrant = map[string]string{"gmailSend": GmailSend, "gmailRead": GmailRead, "calendar": Calendar, "drive": Drive}

// All names every grant the agent can use.
var All = []string{"gmailSend", "gmailRead", "calendar", "drive"}

// IsGrant reports whether name is one of gmailSend, gmailRead, calendar or drive.
func IsGrant(name string) bool {
	_, ok := byGrant[name]

	return ok
}

// For returns the Google scopes for the named grants, skipping unknown names.
func For(grants []string) []string {
	var scopes []string
	for _, grant := range grants {
		if scope, ok := byGrant[grant]; ok {
			scopes = append(scopes, scope)
		}
	}

	return scopes
}

// Grants reports which agent scopes a token carries.
func Grants(scopes []string) models.GoogleGrants {
	return models.GoogleGrants{
		GmailSend: slices.Contains(scopes, GmailSend),
		GmailRead: slices.Contains(scopes, GmailRead),
		Calendar:  slices.Contains(scopes, Calendar),
		Drive:     slices.Contains(scopes, Drive),
	}
}

// Names lists the grants that are on.
func Names(g models.GoogleGrants) []string {
	on := map[string]bool{"gmailSend": g.GmailSend, "gmailRead": g.GmailRead, "calendar": g.Calendar, "drive": g.Drive}

	return slices.DeleteFunc(slices.Clone(All), func(name string) bool { return !on[name] })
}

// Without switches the named grants off.
func Without(g models.GoogleGrants, off []string) models.GoogleGrants {
	return models.GoogleGrants{
		GmailSend: g.GmailSend && !slices.Contains(off, "gmailSend"),
		GmailRead: g.GmailRead && !slices.Contains(off, "gmailRead"),
		Calendar:  g.Calendar && !slices.Contains(off, "calendar"),
		Drive:     g.Drive && !slices.Contains(off, "drive"),
	}
}
