package actions

import (
	"regexp"
	"strings"
)

var (
	emailAddress = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,}`)
	applyCue     = regexp.MustCompile(`(?i)\b(apply|applications?|send|submit|forward|e-?mail(ed)?|cvs?|resumes?|résumés?|cover letters?)\b`)
	// Postings also print addresses for accessibility, privacy and fraud reports.
	otherCue = regexp.MustCompile(`(?i)accommodat|disabilit|privacy|fraud|scam|phishing|unsubscribe|data protection|question|enquir|inquir`)
)

// ApplyEmail is the address a posting tells applicants to write to, if it
// prints one. It's nil unless the words just before it ask for applications.
func ApplyEmail(text string) *string {
	for _, at := range emailAddress.FindAllStringIndex(text, -1) {
		before := text[max(0, at[0]-160):at[0]]
		if cut := strings.LastIndex(before, "\n\n"); cut >= 0 && strings.TrimSpace(before[cut:]) != "" {
			before = before[cut:]
		}
		address := strings.ToLower(text[at[0]:at[1]])
		local, _, _ := strings.Cut(address, "@")
		if applyCue.MatchString(before) && !otherCue.MatchString(before+" "+local) && !strings.Contains(strings.ReplaceAll(local, "-", ""), "noreply") {
			return &address
		}
	}

	return nil
}

var freeMail = map[string]bool{
	"gmail.com": true, "googlemail.com": true, "yahoo.com": true, "yahoo.co.uk": true, "hotmail.com": true, "outlook.com": true,
	"live.com": true, "icloud.com": true, "aol.com": true, "proton.me": true, "protonmail.com": true, "mail.com": true, "yandex.com": true,
}

// isFreeMail reports whether anyone could have opened the address, so it says
// nothing about who is hiring.
func isFreeMail(address string) bool {
	_, host, _ := strings.Cut(strings.ToLower(address), "@")

	return freeMail[host]
}
