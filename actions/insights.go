package actions

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"

	"app/models"
)

// GhostAfter is how long without a reply before an application counts as ghosted.
const GhostAfter = 21 * 24 * time.Hour

type Kpi struct {
	Value    float64 `json:"value"`
	Previous float64 `json:"previous"`
}

type Tip struct {
	Tone string `json:"tone"`
	Text string `json:"text"`
}

type Insights struct {
	Kpis       map[string]Kpi `json:"kpis"`
	Tips       []Tip          `json:"tips"`
	Funnel     []FunnelStage  `json:"funnel"`
	Activity   []Activity     `json:"activity"`
	Outcomes   []Outcome      `json:"outcomes"`
	Sources    []Rate         `json:"sources"`
	ByFit      []LabelRate    `json:"byFit"`
	Timing     []Day          `json:"timing"`
	ReplyTimes []ReplyTime    `json:"replyTimes"`
	Salaries   Salaries       `json:"salaries"`
	SkillGaps  []SkillGap     `json:"skillGaps"`
}

type FunnelStage struct {
	Stage string `json:"stage"`
	Label string `json:"label"`
	Value int    `json:"value"`
}

type Activity struct {
	Key        string `json:"key"`
	Label      string `json:"label"`
	Sent       int    `json:"sent"`
	Responses  int    `json:"responses"`
	Interviews int    `json:"interviews"`
}

type Outcome struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Value int    `json:"value"`
}

type Rate struct {
	Name      string `json:"name"`
	Applied   int    `json:"applied"`
	Responses int    `json:"responses"`
}

type LabelRate struct {
	Label     string `json:"label"`
	Applied   int    `json:"applied"`
	Responses int    `json:"responses"`
}

type Day struct {
	Day   string `json:"day"`
	Slots []Slot `json:"slots"`
}

type Slot struct {
	Slot      string `json:"slot"`
	Applied   int    `json:"applied"`
	Responses int    `json:"responses"`
}

type ReplyTime struct {
	Label   string `json:"label"`
	Replies int    `json:"replies"`
}

type Salaries struct {
	Bands  []SalaryBand `json:"bands"`
	Target float64      `json:"target"`
}

type SalaryBand struct {
	Label string `json:"label"`
	Min   int    `json:"min"`
	Jobs  int    `json:"jobs"`
}

type SkillGap struct {
	Skill string `json:"skill"`
	Jobs  int    `json:"jobs"`
}

// PeriodDays maps the app's period names to days.
var PeriodDays = map[string]int{"7d": 7, "30d": 30, "90d": 90}

// InsightsFor measures the user's search over the period, from their own applications and matches.
func InsightsFor(ctx context.Context, user *models.User, w *models.Workspace, period string) (Insights, error) {
	now := date.Now(ctx)
	span := time.Duration(PeriodDays[period]) * 24 * time.Hour
	start, previousStart := now.Add(-span), now.Add(-2*span)

	applications, err := model.Query[models.Application]().
		WhereEq("user_id", user.ID).
		WhereNotNull("submitted_at").
		WhereGe("submitted_at", previousStart).
		Get(ctx)
	if err != nil {
		return Insights{}, fmt.Errorf("loading applications for insights: %w", err)
	}
	matches, err := model.Query[models.JobMatch]().With("job_posting").WhereEq("user_id", user.ID).Get(ctx)
	if err != nil {
		return Insights{}, fmt.Errorf("loading matches for insights: %w", err)
	}

	var current, previous []models.Application
	for _, application := range applications {
		if application.SubmittedAt.Before(start) {
			previous = append(previous, application)
		} else {
			current = append(current, application)
		}
	}
	byPosting := map[string]models.JobMatch{}
	discovered := 0
	for _, match := range matches {
		byPosting[match.JobPostingID] = match
		if !match.CreatedAt.Before(start) {
			discovered++
		}
	}

	now_, before := measure(current, now), measure(previous, start)
	insights := Insights{
		Kpis: map[string]Kpi{
			"applied":         {float64(now_.applied), float64(before.applied)},
			"responseRate":    {now_.rate(now_.responded), before.rate(before.responded)},
			"interviewRate":   {now_.rate(now_.interviewed), before.rate(before.interviewed)},
			"avgResponseDays": {now_.avgReplyDays, before.avgReplyDays},
			"ghostRate":       {now_.rate(now_.ghosted), before.rate(before.ghosted)},
			"offers":          {float64(now_.offered), float64(before.offered)},
		},
		Funnel: []FunnelStage{
			{"discovered", "Found", discovered},
			{"applied", "Applied", now_.applied},
			{"responded", "Replied", now_.responded},
			{"interview", "Interview", now_.interviewed},
			{"offer", "Offer", now_.offered},
		},
		Activity:   activity(current, period, now),
		Outcomes:   outcomes(current, now),
		Sources:    sources(current, byPosting),
		ByFit:      byFit(current, byPosting),
		Timing:     timing(current),
		ReplyTimes: replyTimes(current),
		Salaries:   salaries(matches, w.SearchOr()),
		SkillGaps:  skillGaps(slices.DeleteFunc(slices.Clone(matches), func(m models.JobMatch) bool { return m.Blocker != nil })),
	}
	insights.Tips = tips(insights, now_)

	return insights, nil
}

type tally struct {
	applied, responded, interviewed, offered, ghosted int
	avgReplyDays                                      float64
}

func (t tally) rate(n int) float64 {
	if t.applied == 0 {
		return 0
	}

	return float64(n) / float64(t.applied)
}

func measure(applications []models.Application, asOf time.Time) tally {
	var t tally
	var replyDays []float64
	for _, a := range applications {
		t.applied++
		if a.RespondedAt != nil {
			t.responded++
			replyDays = append(replyDays, a.RespondedAt.Sub(*a.SubmittedAt).Hours()/24)
		} else if asOf.Sub(*a.SubmittedAt) > GhostAfter {
			t.ghosted++
		}
		if a.InterviewedAt != nil {
			t.interviewed++
		}
		if a.OfferedAt != nil {
			t.offered++
		}
	}
	if len(replyDays) > 0 {
		sum := 0.0
		for _, d := range replyDays {
			sum += d
		}
		t.avgReplyDays = math.Round(sum / float64(len(replyDays)))
	}

	return t
}

func activity(applications []models.Application, period string, now time.Time) []Activity {
	days, step, buckets := 1, 24*time.Hour, 7
	if period != "7d" {
		days, step, buckets = 7, 7*24*time.Hour, PeriodDays[period]/7+1
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())

	result := make([]Activity, buckets)
	for i := range buckets {
		from := today.Add(-time.Duration((buckets-1-i)*days) * 24 * time.Hour)
		to := from.Add(step)
		label := from.Format("Mon")
		if days > 1 {
			label = from.Format("2 Jan")
		}
		bucket := Activity{Key: from.Format(time.DateOnly), Label: label}
		within := func(t *time.Time) bool { return t != nil && !t.Before(from) && t.Before(to) }
		for _, a := range applications {
			bucket.Sent += boolCount(within(a.SubmittedAt))
			bucket.Responses += boolCount(within(a.RespondedAt))
			bucket.Interviews += boolCount(within(a.InterviewedAt))
		}
		result[i] = bucket
	}

	return result
}

func outcomes(applications []models.Application, now time.Time) []Outcome {
	counts := map[string]int{}
	for _, a := range applications {
		switch {
		case a.OfferedAt != nil:
			counts["offer"]++
		case a.Stage == "closed" && a.RespondedAt != nil:
			counts["rejected"]++
		case a.InterviewedAt != nil:
			counts["interview"]++
		case a.RespondedAt != nil:
			counts["replied"]++
		case now.Sub(*a.SubmittedAt) > GhostAfter || a.Stage == "closed":
			counts["ghosted"]++
		default:
			counts["waiting"]++
		}
	}

	var result []Outcome
	for _, key := range []string{"waiting", "replied", "interview", "offer", "rejected", "ghosted"} {
		result = append(result, Outcome{Key: key, Label: strings.ToUpper(key[:1]) + key[1:], Value: counts[key]})
	}

	return result
}

func sources(applications []models.Application, byPosting map[string]models.JobMatch) []Rate {
	rates := map[string]*Rate{}
	var order []string
	for _, a := range applications {
		name := "Added by you"
		if a.JobPostingID != nil {
			if match, ok := byPosting[*a.JobPostingID]; ok && match.JobPosting != nil {
				name = match.JobPosting.Source
			}
		}
		if rates[name] == nil {
			rates[name] = &Rate{Name: name}
			order = append(order, name)
		}
		rates[name].Applied++
		rates[name].Responses += boolCount(a.RespondedAt != nil)
	}

	result := []Rate{}
	for _, name := range order {
		result = append(result, *rates[name])
	}
	slices.SortFunc(result, func(a, b Rate) int { return cmp.Compare(b.Applied, a.Applied) })

	return result
}

func byFit(applications []models.Application, byPosting map[string]models.JobMatch) []LabelRate {
	bands := []LabelRate{{Label: "Great fit"}, {Label: "Good fit"}, {Label: "Partial fit"}}
	for _, a := range applications {
		if a.JobPostingID == nil {
			continue
		}
		match, ok := byPosting[*a.JobPostingID]
		if !ok {
			continue
		}
		band := &bands[2]
		if match.Score >= 85 {
			band = &bands[0]
		} else if match.Score >= 70 {
			band = &bands[1]
		}
		band.Applied++
		band.Responses += boolCount(a.RespondedAt != nil)
	}

	return bands
}

func timing(applications []models.Application) []Day {
	names := []string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}
	days := make([]Day, 7)
	for i, name := range names {
		days[i] = Day{Day: name, Slots: []Slot{{Slot: "Morning"}, {Slot: "Afternoon"}, {Slot: "Evening"}}}
	}
	for _, a := range applications {
		at := *a.SubmittedAt
		day := (int(at.Weekday()) + 6) % 7
		slot := 2
		if at.Hour() < 12 {
			slot = 0
		} else if at.Hour() < 17 {
			slot = 1
		}
		days[day].Slots[slot].Applied++
		days[day].Slots[slot].Responses += boolCount(a.RespondedAt != nil)
	}

	return days
}

func replyTimes(applications []models.Application) []ReplyTime {
	labels := []string{"Same day", "1–2 days", "3–5 days", "6–10 days", "11–20 days", "21+ days"}
	limits := []float64{1, 3, 6, 11, 21, math.Inf(1)}
	result := make([]ReplyTime, len(labels))
	for i, label := range labels {
		result[i].Label = label
	}
	for _, a := range applications {
		if a.RespondedAt == nil {
			continue
		}
		days := a.RespondedAt.Sub(*a.SubmittedAt).Hours() / 24
		at := slices.IndexFunc(limits, func(limit float64) bool { return days < limit })
		result[at].Replies++
	}

	return result
}

var firstAmount = regexp.MustCompile(`\d[\d,.]*`)

// salaries groups matched jobs by the lower end of their listed monthly pay, in millions.
func salaries(matches []models.JobMatch, search models.Search) Salaries {
	result := Salaries{Bands: []SalaryBand{}}
	if search.SalaryFloor != nil {
		result.Target = float64(*search.SalaryFloor) / 1_000_000
	}
	for low := 2; low <= 8; low++ {
		result.Bands = append(result.Bands, SalaryBand{Label: fmt.Sprintf("%d–%dM", low, low+1), Min: low})
	}

	for _, match := range matches {
		if match.JobPosting == nil || match.JobPosting.Salary == nil || match.State == "skipped" {
			continue
		}
		amount, err := strconv.ParseFloat(strings.ReplaceAll(firstAmount.FindString(*match.JobPosting.Salary), ",", ""), 64)
		if err != nil || amount < 100_000 {
			continue
		}
		millions := int(amount / 1_000_000)
		if at := slices.IndexFunc(result.Bands, func(b SalaryBand) bool { return b.Min == min(max(millions, 2), 8) }); at >= 0 {
			result.Bands[at].Jobs++
		}
	}

	return result
}

func skillGaps(matches []models.JobMatch) []SkillGap {
	counts := map[string]int{}
	for _, match := range matches {
		if match.State == "skipped" {
			continue
		}
		for _, skill := range match.Missing.V {
			counts[skill]++
		}
	}

	gaps := []SkillGap{}
	for skill, n := range counts {
		gaps = append(gaps, SkillGap{Skill: skill, Jobs: n})
	}
	slices.SortFunc(gaps, func(a, b SkillGap) int { return cmp.Or(cmp.Compare(b.Jobs, a.Jobs), cmp.Compare(a.Skill, b.Skill)) })

	return gaps[:min(5, len(gaps))]
}

// tips turn the numbers into advice, and only once there's enough data to mean something.
func tips(insights Insights, t tally) []Tip {
	if t.applied < 3 {
		tips := []Tip{{Tone: "idea", Text: "Send a few applications and advice from your own numbers will appear here."}}
		if len(insights.SkillGaps) > 0 {
			gap := insights.SkillGaps[0]
			tips = append(tips, Tip{Tone: "idea", Text: fmt.Sprintf("Learn %s: %d of your matches ask for it.", gap.Skill, gap.Jobs)})
		}

		return tips
	}

	var tips []Tip
	pct := func(n, of int) int { return int(math.Round(100 * float64(n) / float64(max(of, 1)))) }

	var best *Rate
	for i, source := range insights.Sources {
		if source.Applied >= 2 && (best == nil || pct(source.Responses, source.Applied) > pct(best.Responses, best.Applied)) {
			best = &insights.Sources[i]
		}
	}
	if best != nil && best.Responses > 0 {
		tips = append(tips, Tip{Tone: "good", Text: fmt.Sprintf("%s reply %d%% of the time. Look for more there.", best.Name, pct(best.Responses, best.Applied))})
	}
	if partial := insights.ByFit[2]; partial.Applied >= 3 && pct(partial.Responses, partial.Applied) < 10 {
		tips = append(tips, Tip{Tone: "warn", Text: fmt.Sprintf("Partial fits rarely reply (%d%%). Skip them.", pct(partial.Responses, partial.Applied))})
	}
	if t.rate(t.ghosted) > 0.4 {
		tips = append(tips, Tip{Tone: "warn", Text: "Most applications get no reply. Tailor the first lines of each one to the job."})
	}
	if len(insights.SkillGaps) > 0 {
		gap := insights.SkillGaps[0]
		tips = append(tips, Tip{Tone: "idea", Text: fmt.Sprintf("Learn %s: %d of your matches ask for it.", gap.Skill, gap.Jobs)})
	}

	return tips
}

func boolCount(ok bool) int {
	if ok {
		return 1
	}

	return 0
}
