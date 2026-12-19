// Package markets holds the countries the agent searches in and the role
// vocabulary onboarding suggests from.
package markets

import (
	"regexp"
	"slices"
	"strconv"
)

type Country struct {
	Code     string `json:"code"`
	Name     string `json:"name"`
	Flag     string `json:"flag"`
	Currency string `json:"currency"`
	Timezone string `json:"timezone"`
	Sources  int    `json:"sources"`
	Capital  string `json:"-"`
}

var utcOffset = regexp.MustCompile(`UTC([+-]\d+)`)

// UTC is how many hours the country is ahead of UTC.
func (c Country) UTC() int {
	m := utcOffset.FindStringSubmatch(c.Timezone)
	if m == nil {
		return map[string]int{"CA": -5}[c.Code]
	}
	hours, _ := strconv.Atoi(m[1])

	return hours
}

var Countries = []Country{
	{"UG", "Uganda", "🇺🇬", "UGX", "EAT (UTC+3)", 14, "Kampala"},
	{"KE", "Kenya", "🇰🇪", "KES", "EAT (UTC+3)", 18, "Nairobi"},
	{"TZ", "Tanzania", "🇹🇿", "TZS", "EAT (UTC+3)", 9, "Dar es Salaam"},
	{"RW", "Rwanda", "🇷🇼", "RWF", "CAT (UTC+2)", 8, "Kigali"},
	{"NG", "Nigeria", "🇳🇬", "NGN", "WAT (UTC+1)", 16, "Lagos"},
	{"GH", "Ghana", "🇬🇭", "GHS", "GMT (UTC+0)", 10, "Accra"},
	{"ZA", "South Africa", "🇿🇦", "ZAR", "SAST (UTC+2)", 17, "Johannesburg"},
	{"EG", "Egypt", "🇪🇬", "EGP", "EET (UTC+2)", 11, "Cairo"},
	{"AE", "United Arab Emirates", "🇦🇪", "AED", "GST (UTC+4)", 12, "Dubai"},
	{"GB", "United Kingdom", "🇬🇧", "GBP", "GMT (UTC+0)", 21, "London"},
	{"DE", "Germany", "🇩🇪", "EUR", "CET (UTC+1)", 19, "Berlin"},
	{"CA", "Canada", "🇨🇦", "CAD", "Various", 15, "Toronto"},
}

var timezones = map[string]string{
	"Africa/Kampala":       "UG",
	"Africa/Nairobi":       "KE",
	"Africa/Dar_es_Salaam": "TZ",
	"Africa/Kigali":        "RW",
	"Africa/Lagos":         "NG",
	"Africa/Accra":         "GH",
	"Africa/Johannesburg":  "ZA",
	"Africa/Cairo":         "EG",
	"Asia/Dubai":           "AE",
	"Europe/London":        "GB",
	"Europe/Berlin":        "DE",
}

// Find returns the country with code, or false.
func Find(code string) (Country, bool) {
	at := slices.IndexFunc(Countries, func(c Country) bool { return c.Code == code })
	if at < 0 {
		return Country{}, false
	}

	return Countries[at], true
}

// ForTimezone returns the country code an IANA timezone belongs to, or "".
func ForTimezone(tz string) string {
	return timezones[tz]
}

type Suggestions struct {
	Titles []string `json:"titles"`
	Skills []string `json:"skills"`
}

var roles = []struct {
	match  *regexp.Regexp
	titles []string
	skills []string
}{
	{
		regexp.MustCompile(`(?i)survey|construct|quantity|architect|estimator|(civil|site|structural|cost|building) eng`),
		[]string{"Quantity Surveyor", "Assistant Quantity Surveyor", "Cost Estimator", "Site Engineer", "Civil Engineer", "Construction Manager", "Land Surveyor", "Architect"},
		[]string{"Bills of quantities", "Cost estimation", "AutoCAD", "Contract administration"},
	},
	{
		regexp.MustCompile(`(?i)(mechanical|electrical|maintenance|field|production) eng|technician|electrician|mechanic`),
		[]string{"Electrical Engineer", "Mechanical Engineer", "Maintenance Engineer", "Field Technician", "Electrician"},
		[]string{"AutoCAD", "Health and safety"},
	},
	{
		regexp.MustCompile(`(?i)nurs|clinic|medic|pharm|health|midwi`),
		[]string{"Nurse", "Clinical Officer", "Midwife", "Pharmacist", "Laboratory Technician", "Public Health Officer"},
		[]string{"Nursing", "Public health", "First aid"},
	},
	{
		regexp.MustCompile(`(?i)teach|lectur|tutor`),
		[]string{"Teacher", "Primary Teacher", "Secondary Teacher", "Lecturer", "Tutor"},
		[]string{"Teaching"},
	},
	{
		regexp.MustCompile(`(?i)soft|develop|\bdev|engineer|programm|code|backend|frontend|full.?stack`),
		[]string{"Software Engineer", "Backend Developer", "Full-stack Developer", "Golang Engineer", "Frontend Developer", "Mobile Developer", "Software Developer Intern", "DevOps Engineer"},
		[]string{"Go", "TypeScript", "React", "PostgreSQL", "Docker"},
	},
	{
		regexp.MustCompile(`(?i)data|analy|scien`),
		[]string{"Data Analyst", "Data Scientist", "BI Analyst", "Analytics Engineer", "M&E Officer"},
		[]string{"SQL", "Python", "Power BI", "Excel"},
	},
	{
		regexp.MustCompile(`(?i)design|ui|ux|product`),
		[]string{"Product Designer", "UI/UX Designer", "Graphic Designer", "Product Manager"},
		[]string{"Figma", "Prototyping", "User research"},
	},
	{
		regexp.MustCompile(`(?i)account|financ|audit`),
		[]string{"Accountant", "Finance Officer", "Audit Associate", "Accounts Assistant"},
		[]string{"QuickBooks", "IFRS", "Excel"},
	},
}

// SuggestRoles returns job titles and skills related to what the user typed.
func SuggestRoles(q string) Suggestions {
	for _, role := range roles {
		if q != "" && role.match.MatchString(q) {
			return Suggestions{Titles: role.titles, Skills: role.skills}
		}
	}

	return Suggestions{Titles: []string{}, Skills: []string{}}
}
