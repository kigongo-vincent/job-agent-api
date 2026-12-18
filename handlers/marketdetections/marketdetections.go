package marketdetections

import (
	"cmp"
	"strings"

	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/support/markets"
)

type Hints struct {
	TZ     string `json:"tz"`
	Locale string `json:"locale"`
}

type Signal struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// Show guesses the user's country from their CV, browser timezone, and locale,
// strongest signal first.
func Show(r *web.Request) *web.Response {
	hints, err := r.Query[Hints]()
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)

	workspace, err := actions.WorkspaceOf(r, user)
	if err != nil {
		return web.Fail(err)
	}
	resume := workspace.ResumeOr(user)

	code, confidence := "", 0.4
	if _, ok := markets.Find(resume.CountryCode); ok && workspace.Resume != nil {
		code, confidence = resume.CountryCode, 0.95
	} else if byZone := markets.ForTimezone(hints.TZ); byZone != "" {
		code, confidence = byZone, 0.9
	} else if _, region, ok := strings.Cut(hints.Locale, "-"); ok {
		if _, known := markets.Find(strings.ToUpper(region)); known {
			code, confidence = strings.ToUpper(region), 0.7
		}
	}
	country, ok := markets.Find(code)
	if !ok {
		country = markets.Countries[0]
	}

	city := cmp.Or(resume.City, country.Capital)
	if resume.CountryCode != "" && resume.CountryCode != country.Code {
		city = country.Capital
	}

	return web.JSON(map[string]any{
		"country":    country,
		"city":       city,
		"confidence": confidence,
		"signals": []Signal{
			{"CV location", cmp.Or(resume.City, "n/a")},
			{"Phone", cmp.Or(prefix(resume.Phone, 4), "n/a")},
			{"Timezone", cmp.Or(hints.TZ, "unknown")},
		},
	})
}

func prefix(s string, n int) string {
	if len(s) <= n {
		return s
	}

	return s[:n]
}
