package fit

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Answer is yes, partly, no, or unknown.
type Answer string

const (
	Yes     Answer = "yes"
	Partly  Answer = "partly"
	No      Answer = "no"
	Unknown Answer = "unknown"
)

// countries are "CODE regions: names". Regions are af (Africa), eu (European
// Union), er (rest of Europe), me (Middle East), as (Asia), oc (Oceania), na
// (North America) and la (Latin America).
var countries = parseCountries(`
UG af: uganda, kampala; KE af: kenya, nairobi; TZ af: tanzania, dar es salaam; RW af: rwanda, kigali; NG af: nigeria, lagos; GH af: ghana, accra
ZA af: south africa, johannesburg, cape town; EG af me: egypt, cairo; MA af me: morocco; TN af me: tunisia; DZ af me: algeria; ET af: ethiopia; SN af: senegal; CM af: cameroon; ZM af: zambia; ZW af: zimbabwe; MU af: mauritius; CI af: ivory coast; SS af: south sudan; CD af: congo; BI af: burundi; MW af: malawi; BW af: botswana; NA af: namibia; MZ af: mozambique; AO af: angola; SO af: somalia; SD af: sudan
AE me: united arab emirates, uae, dubai, abu dhabi; SA me: saudi arabia, ksa; QA me: qatar; KW me: kuwait; BH me: bahrain; OM me: oman; IL me: israel; JO me: jordan; LB me: lebanon; TR me er: turkey, türkiye
GB er: united kingdom, uk, england, scotland, wales, london, britain; CH er: switzerland; NO er: norway; IS er: iceland; UA er: ukraine; RS er: serbia; MC er: monaco; AL er: albania; BA er: bosnia; MK er: macedonia; GE er: tbilisi; AM er: armenia; MD er: moldova
DE eu: germany, deutschland, berlin, munich; FR eu: france, paris; ES eu: spain, madrid, barcelona; PT eu: portugal, lisbon; IT eu: italy; NL eu: netherlands, amsterdam; BE eu: belgium; LU eu: luxembourg; IE eu: ireland, dublin; AT eu: austria; PL eu: poland, warsaw; CZ eu: czech republic, czechia; SK eu: slovakia; HU eu: hungary; RO eu: romania; BG eu: bulgaria; GR eu: greece; HR eu: croatia; SI eu: slovenia; DK eu: denmark; SE eu: sweden; FI eu: finland; EE eu: estonia; LV eu: latvia; LT eu: lithuania; CY eu: cyprus; MT eu: malta
IN as: india, bangalore, bengaluru; PK as: pakistan; BD as: bangladesh; LK as: sri lanka; NP as: nepal; PH as: philippines, manila; ID as: indonesia; VN as: vietnam; TH as: thailand; MY as: malaysia; SG as: singapore; CN as: china; HK as: hong kong; TW as: taiwan; JP as: japan; KR as: korea; KZ as: kazakhstan
AU oc: australia, sydney; NZ oc: new zealand
US na: united states, usa, united states of america, new york, san francisco, california, texas; CA na: canada, toronto
MX la: mexico; BR la: brazil; AR la: argentina; CO la: colombia; CL la: chile; PE la: peru; UY la: uruguay; CR la: costa rica; EC la: ecuador; VE la: venezuela; BO la: bolivia; PY la: paraguay; GT la: guatemala; PA la: panama; DO la: dominican republic; PR la: puerto rico; JM la: jamaica`)

// regions are the names boards use for many countries at once.
var regions = map[string][]string{
	"africa": {"af"}, "sub saharan africa": {"af"}, "east africa": {"af"}, "emea": {"af", "eu", "er", "me"}, "mena": {"me"}, "middle east": {"me"}, "gcc": {"me"},
	"europe": {"eu", "er"}, "european": {"eu", "er"}, "eu": {"eu"}, "european union": {"eu"}, "eea": {"eu"}, "cee": {"eu", "er"}, "dach": {"dach"}, "nordics": {"nordics"},
	"asia": {"as"}, "apac": {"as", "oc"}, "asia pacific": {"as", "oc"}, "oceania": {"oc"}, "anz": {"oc"},
	"north america": {"na"}, "northern america": {"na"}, "americas": {"na", "la"}, "amer": {"na", "la"}, "latam": {"la"}, "latin america": {"la"}, "south america": {"la"}, "caribbean": {"la"}, "central america": {"la"},
}

var everywhere = regexp.MustCompile(`(?i)\b(worldwide|anywhere|global(ly)?|any country|all countries|international)\b`)

type country struct {
	code    string
	regions []string
}

type place struct {
	// code is a country, or empty for a region.
	code    string
	regions []string
}

func parseCountries(table string) map[string]country {
	out := map[string]country{}
	for entry := range strings.FieldsFuncSeq(table, func(r rune) bool { return r == ';' || r == '\n' }) {
		head, names, _ := strings.Cut(entry, ":")
		fields := strings.Fields(head)
		for name := range strings.SplitSeq(names, ",") {
			out[strings.TrimSpace(name)] = country{fields[0], fields[1:]}
		}
	}

	return out
}

func regionsOf(code string) []string {
	for _, c := range countries {
		if c.code == code {
			return c.regions
		}
	}

	return nil
}

var (
	// "us" in lower case is a pronoun.
	states    = regexp.MustCompile(`\bU\.?S\.?(A\.?)?(\b|$|\s)`)
	separator = regexp.MustCompile(`[^\p{L}\p{N}]+`)
)

// placesIn lists the countries and regions a text names.
func placesIn(text string) []place {
	text = states.ReplaceAllString(text, "usa ")
	words := strings.Fields(separator.ReplaceAllString(strings.ToLower(text), " "))
	var found []place
	for i := 0; i < len(words); i++ {
		for n := min(4, len(words)-i); n > 0; n-- {
			name := strings.Join(words[i:i+n], " ")
			if c, ok := countries[name]; ok {
				found = append(found, place{c.code, c.regions})
			} else if r, ok := regions[name]; ok {
				found = append(found, place{"", r})
			} else {
				continue
			}
			i += n - 1
			break
		}
	}

	return found
}

func (p place) holds(code string) bool {
	if p.code != "" {
		return p.code == code
	}

	return slices.ContainsFunc(regionsOf(code), func(r string) bool { return slices.Contains(p.regions, r) })
}

var (
	zoneHours = map[string]int{"CET": 1, "CEST": 2, "EET": 2, "GMT": 0, "UTC": 0, "BST": 1, "WAT": 1, "CAT": 2, "EAT": 3, "EST": -5, "EDT": -4, "ET": -5, "CST": -6, "MST": -7, "PST": -8, "PT": -8, "IST": 5, "SGT": 8, "AEST": 10}
	zone      = regexp.MustCompile(`\b(CET|CEST|EET|GMT|UTC|BST|WAT|CAT|EAT|EST|EDT|ET|CST|MST|PST|PT|IST|SGT|AEST)\b\D{0,4}?(?:\+/-|±|\+-)\s*(\d{1,2})`)
)

// allows reports whether someone living in the country, at the given hours from
// UTC, is in one of the places a text names.
func allows(text, code string, utc int) Answer {
	if m := zone.FindStringSubmatch(text); m != nil {
		spread, _ := strconv.Atoi(m[2])
		if apart := utc - zoneHours[m[1]]; apart <= spread && -apart <= spread {
			return Yes
		}
		return No
	}
	places := placesIn(text)
	switch {
	case slices.ContainsFunc(places, func(p place) bool { return p.holds(code) }):
		return Yes
	case len(places) > 0:
		return No
	case everywhere.MatchString(text):
		return Yes
	}

	return Unknown
}

// NamesPlace reports whether a text names a country or region.
func NamesPlace(text string) bool { return len(placesIn(text)) > 0 }

// Covers reports whether a text names the country, or a region it's in.
func Covers(text, country string) bool {
	in := placesIn(country)

	return slices.ContainsFunc(placesIn(text), func(p place) bool {
		return slices.ContainsFunc(in, func(c place) bool { return c.code != "" && p.holds(c.code) })
	})
}
