package seeders

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

// demoJobs fills a development database with invented companies and postings,
// until the scraper sends real ones. Run it with: laravel db:seed demo-jobs
func demoJobs(ctx context.Context) error {
	now := date.Now(ctx)
	day := 24 * time.Hour

	notice := models.DraftQuestion{ID: "notice", Label: "What is your notice period?", Kind: "choice", Options: []string{"Available now", "2 weeks", "1 month", "2 months or more"}, Required: true}
	salary := models.DraftQuestion{ID: "salary", Label: "Expected monthly salary (UGX)", Kind: "text", Required: true}
	why := models.DraftQuestion{ID: "why", Label: "Why do you want to work here?", Hint: "Two or three sentences.", Kind: "long", Required: true}
	cv := models.RequiredDocument{Kind: "cv", Label: "CV", Required: true}
	transcript := models.RequiredDocument{Kind: "transcript", Label: "Academic transcript", Required: true}
	nationalID := models.RequiredDocument{Kind: "id", Label: "National ID", Required: true}
	reference := models.RequiredDocument{Kind: "reference", Label: "Reference letter", Required: false}
	coverLetter := models.RequiredDocument{Kind: "cover_letter", Label: "Cover letter", Required: false}

	type demo struct {
		company   models.Company
		title     string
		location  string
		mode      string
		salary    string
		source    string
		channel   string
		email     string
		posted    time.Duration
		closes    time.Duration
		skills    []string
		flags     []string
		questions []models.DraftQuestion
		documents []models.RequiredDocument
	}
	company := func(name, industry, size, hq string, founded int) models.Company {
		return models.Company{
			Name: name, Industry: industry, Size: size, Headquarters: hq, Founded: &founded, Verified: true,
			Tagline: industry + " company based in " + hq,
			About:   name + " is an invented company used for local development data.",
		}
	}
	lakeside := company("Lakeside Payments", "Fintech", "201–500", "Kampala", 2016)
	kanzu := company("Kanzu Logistics", "Logistics", "51–200", "Kampala", 2019)
	nile := company("Nile Health Systems", "Health tech", "11–50", "Jinja", 2021)
	savanna := company("Savanna Cloud", "Developer tools", "501–1000", "Nairobi", 2014)
	matooke := company("Matooke Media", "Media", "51–200", "Kampala", 2012)
	ridgeway := company("Ridgeway Bank", "Banking", "1000+", "Kampala", 1998)
	quick := company("QuickHire Overseas", "Recruitment", "1–10", "Unknown", 2024)
	quick.Verified = false

	demos := []demo{
		{lakeside, "Backend Engineer (Go)", "Kampala", "hybrid", "UGX 4.5M–6M / month", "Company careers page", "email", "careers@lakeside.example", day / 5, 9 * day, []string{"Go", "PostgreSQL", "Docker", "REST APIs", "Kafka"}, nil, []models.DraftQuestion{why}, []models.RequiredDocument{cv, reference}},
		{savanna, "Senior Frontend Engineer", "Remote, Africa", "remote", "USD 2,000–2,800 / month", "Remote board", "ats", "", day, 14 * day, []string{"TypeScript", "React", "GraphQL", "AWS"}, nil, []models.DraftQuestion{notice}, []models.RequiredDocument{cv, coverLetter}},
		{kanzu, "Software Engineer", "Kampala", "onsite", "", "Local job board", "form", "", 2 * day, 5 * day, []string{"Go", "Docker", "Linux", "Kubernetes"}, nil, []models.DraftQuestion{notice, salary}, []models.RequiredDocument{cv, transcript, nationalID}},
		{nile, "Full-stack Developer", "Jinja", "hybrid", "UGX 3M–4M / month", "Local job board", "email", "jobs@nilehealth.example", 3 * day, 12 * day, []string{"TypeScript", "React", "PostgreSQL", "Node.js"}, nil, []models.DraftQuestion{why}, []models.RequiredDocument{cv}},
		{ridgeway, "Graduate Trainee: Technology", "Kampala", "onsite", "UGX 2.5M / month", "Company careers page", "form", "", 4 * day, 3 * day, []string{"SQL", "Excel", "Python"}, nil, []models.DraftQuestion{notice}, []models.RequiredDocument{cv, transcript, nationalID, reference}},
		{matooke, "Frontend Developer", "Kampala", "onsite", "UGX 3.5M / month", "Local job board", "email", "hr@matooke.example", 6 * day, 20 * day, []string{"React", "TypeScript", "CSS"}, nil, nil, []models.RequiredDocument{cv, coverLetter}},
		{savanna, "DevOps Engineer", "Remote, worldwide", "remote", "USD 3,000 / month", "Remote board", "ats", "", 8 * day, 0, []string{"Kubernetes", "AWS", "Terraform", "Go"}, nil, nil, []models.RequiredDocument{cv}},
		{lakeside, "Data Analyst", "Kampala", "hybrid", "UGX 3M–3.8M / month", "Company careers page", "form", "", 10 * day, 10 * day, []string{"SQL", "Python", "Power BI"}, nil, []models.DraftQuestion{salary}, []models.RequiredDocument{cv, transcript}},
		{quick, "Software Developer (Dubai, visa sponsored)", "Dubai", "onsite", "USD 5,000 / month", "Social media post", "email", "apply.quickhire@example.com", day, 2 * day, []string{"Go", "React"}, []string{"Asks for a processing fee before an interview", "Agency isn't on the licensed list"}, nil, []models.RequiredDocument{cv, nationalID}},
	}

	for _, d := range demos {
		saved, _, err := model.UpdateOrCreate[models.Company](ctx, db.Values{"name": d.company.Name}, db.Values{
			"tagline": d.company.Tagline, "about": d.company.About, "industry": d.company.Industry, "size": d.company.Size,
			"founded": d.company.Founded, "headquarters": d.company.Headquarters, "verified": d.company.Verified,
		})
		if err != nil {
			return err
		}

		var salary, email *string
		if d.salary != "" {
			salary = &d.salary
		}
		if d.email != "" {
			email = &d.email
		}
		var deadline *time.Time
		if d.closes > 0 {
			deadline = new(now.Add(d.closes))
		}
		_, _, err = model.UpdateOrCreate[models.JobPosting](ctx, db.Values{"company_id": saved.ID, "title": d.title}, db.Values{
			"location": d.location, "work_mode": d.mode, "salary": salary, "source": d.source, "channel": d.channel,
			"apply_email": email, "posted_at": now.Add(-d.posted), "deadline": deadline,
			"summary":          "An invented " + d.title + " opening for local development.",
			"responsibilities": db.NewJSON([]string{"Build and maintain features end to end", "Review code and help teammates", "Work with product on what to build next"}),
			"requirements":     db.NewJSON(append([]string{"2+ years of relevant experience"}, d.skills...)),
			"benefits":         db.NewJSON([]string{"Health insurance", "Learning budget"}),
			"skills":           db.NewJSON(d.skills),
			"flags":            db.NewJSON(orNone(d.flags)),
			"questions":        db.NewJSON(orNone(d.questions)),
			"documents":        db.NewJSON(orNone(d.documents)),
		})
		if err != nil {
			return err
		}
	}

	return nil
}

func orNone[T any](items []T) []T {
	if items == nil {
		return []T{}
	}

	return items
}
