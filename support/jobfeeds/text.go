package jobfeeds

import (
	"fmt"
	"html"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

var (
	tags   = regexp.MustCompile(`<[^>]*>`)
	spaces = regexp.MustCompile(`\s+`)
)

// PlainText turns a short field, like a title, from HTML into one line of text.
func PlainText(s string) string {
	s = html.UnescapeString(tags.ReplaceAllString(html.UnescapeString(s), ""))

	return strings.TrimSpace(spaces.ReplaceAllString(s, " "))
}

var doubled = regexp.MustCompile(`[\x{C2}-\x{F4}][\x{80}-\x{BF}]{1,3}`)

// undouble repairs text a board encoded as UTF-8 twice, like "Youâll".
func undouble(s string) string {
	return doubled.ReplaceAllStringFunc(s, func(m string) string {
		var raw []byte
		for _, r := range m {
			raw = append(raw, byte(r))
		}
		if !utf8.Valid(raw) {
			return m
		}
		return string(raw)
	})
}

func salaryOf(v any) string {
	amount, _ := v.(map[string]any)
	value, _ := amount["value"].(map[string]any)
	lo, hi := number(value["minValue"]), number(value["maxValue"])
	if hi <= 0 {
		return ""
	}
	period := strings.ToLower(text(value["unitText"]))
	if period == "" {
		period = "month"
	}

	return fmt.Sprintf("%s %s – %s a %s", orDefault(text(amount["currency"]), "UGX"), thousands(lo), thousands(hi), period)
}

func number(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case string:
		f, _ := strconv.ParseFloat(n, 64)
		return f
	}

	return 0
}

func text(v any) string {
	s, _ := v.(string)

	return strings.TrimSpace(s)
}

func thousands(f float64) string {
	s := strconv.FormatInt(int64(f), 10)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}

	return s
}

func remoteIn(places []string) string {
	if len(places) == 0 {
		return "Remote · Anywhere"
	}

	return "Remote · " + strings.Join(places, ", ")
}

func splitTags(s string) []string {
	var tags []string
	for t := range strings.SplitSeq(s, ",") {
		if t = strings.TrimSpace(t); t != "" {
			tags = append(tags, t)
		}
	}

	return tags
}

func splitLast(s, sep string) (string, string) {
	i := strings.LastIndex(s, sep)
	if i < 0 {
		return s, ""
	}

	return strings.TrimSpace(s[:i]), strings.TrimSpace(s[i+len(sep):])
}

func nonEmpty(values ...string) []string {
	var out []string
	for _, v := range values {
		if v != "" && !strings.EqualFold(v, "Uganda") && !slices.Contains(out, v) {
			out = append(out, v)
		}
	}

	return out
}

func orDefault(s, fallback string) string {
	if s = strings.TrimSpace(s); s == "" {
		return fallback
	}

	return s
}

// calmCaps turns an all-capitals title like "SOFTWARE DEVELOPER" into
// "Software Developer", leaving mixed case alone.
func calmCaps(s string) string {
	s = strings.TrimSpace(s)
	if s != strings.ToUpper(s) || s == strings.ToLower(s) {
		return s
	}
	words := strings.Fields(strings.ToLower(s))
	for i, w := range words {
		if len(w) <= 3 && i > 0 && (w == "and" || w == "of" || w == "the" || w == "for" || w == "in") {
			continue
		}
		words[i] = strings.ToUpper(w[:1]) + w[1:]
	}

	return strings.Join(words, " ")
}
