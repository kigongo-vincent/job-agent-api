package actions

import "strings"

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
