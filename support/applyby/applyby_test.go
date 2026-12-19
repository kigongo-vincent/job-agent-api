package applyby

import (
	"strings"
	"testing"

	"app/support/jobpost"
)

func read(advert string) How { return Read(jobpost.Parse(advert).Sections) }

func TestReadFindsWhereApplicationsGo(t *testing.T) {
	for advert, want := range map[string]struct{ by, email string }{
		"<h3>How to apply</h3><p>Send your CV and cover letter to HR@Acme.co.ug before Friday.</p>":                           {"email", "hr@acme.co.ug"},
		"<p>We need a driver.</p><p>Contact: info@acme.co.ug</p>":                                                             {"email", "info@acme.co.ug"},
		"<p>We need a driver.</p><p>Email: hr@acme.co.ug</p><p>Apply online at https://acme.co.ug/jobs</p>":                   {"email", "hr@acme.co.ug"},
		`<h3>How to apply</h3><p>Email your CV <a href="mailto:jobs@acme.example?subject=Hi">here</a>.</p>`:                   {"email", "jobs@acme.example"},
		"<p>To apply, send a CV to jobs [at] acme [dot] com.</p>":                                                             {"email", "jobs@acme.com"},
		"<p>Send your CV to hr@acme.example. For any questions write to info@acme.example.</p>":                               {"email", "hr@acme.example"},
		"<p>For enquiries, write to info@acme.example. Send applications to hr@acme.example.</p>":                             {"email", "hr@acme.example"},
		"<p>How to Apply: Applications should be sent to Apply by Email with the position as the subject.</p>":                {"email", ""},
		"<p>If you need an accommodation to apply, email accommodations@big.example today.</p>":                               {"", ""},
		"<p>You may request an accommodation, or ask questions about AI. Contact recruiting@big.example.</p>":                 {"", ""},
		"<p>Our emails come from official addresses (e.g., name@big.example).</p>":                                            {"", ""},
		"<p>Acme builds phones. Press contact: press@acme.example</p>":                                                        {"", ""},
		"<p>Apply using the form below. We are unable to consider applications sent via email.</p>":                           {"site", ""},
		"<p>Apply through our portal. Contact: info@acme.example</p>":                                                         {"site", ""},
		"<h3>Job application procedure</h3><p>Submit your application in a sealed envelope.</p><p>P.O Box 1</p>":              {"hand", ""},
		"<h3>How to apply</h3><p>Click here to submit your application. The employer receives the application via email.</p>": {"site", ""},
		"<p>We sell shoes.</p>": {"", ""},
		"<h3>How to apply</h3><p>Email your portfolio to techjobs@acme.example, with a short note on a privacy problem you solved.</p>": {"email", "techjobs@acme.example"},
	} {
		if got := read(advert); got.By != want.by || got.Email != want.email {
			t.Errorf("%s\n got %q %q, want %q %q", advert, got.By, got.Email, want.by, want.email)
		}
	}
	if !read("<p>We need a driver.</p><p>Contact: info@acme.co.ug</p>").Unsure {
		t.Error("an address that's merely given counts as certain")
	}
	if read("<p>Send your CV to info@acme.co.ug</p>").Unsure {
		t.Error("an address applications are sent to counts as a guess")
	}
}

func TestSubjectFor(t *testing.T) {
	for line, want := range map[string]string{
		"Send your CV to a@b.com.": "Application: Driver · Amina",
		"Send your CV to a@b.com with the subject line “Driver 2026”.":                        "Driver 2026",
		"Send your CV to a@b.com with the subject “[Position] – [Your Name]”.":                "Driver – Amina",
		"Send your CV to a@b.com with the subject line as the position being applied for.":    "Driver",
		"Send your CV to a@b.com. Put the job title and your full name in the subject line.":  "Driver · Amina",
		"Send your CV to a@b.com. Include the word “mango” in the subject line.":              "Driver · Amina · mango",
		"Send your CV to a@b.com. Ref No: HR/2026/014":                                        "Application: Driver · Amina · Ref HR/2026/014",
		"Send your CV to a@b.com. If you are a student, write “student” in the subject line.": "Application: Driver · Amina",
	} {
		if got := read("<h3>How to apply</h3><p>"+line+"</p>").SubjectFor("Driver", "Amina"); got != want {
			t.Errorf("%s\n got %q, want %q", line, got, want)
		}
	}
}

func TestReadIgnoresOrdinaryWords(t *testing.T) {
	h := read("<p>You will write the code and use React in the application.</p><p>Employment is subject to the role being funded. You are a subject matter expert for the job.</p>")
	if h.Subject != "" || len(h.Asks) != 0 {
		t.Errorf("got %+v", h)
	}
	h = read("<h3>How to apply</h3><p>Email your portfolio and, as an optional bonus, a project to a@acme.example, along with a short note on privacy.</p>")
	if len(h.Links) != 1 || len(h.Asks) != 1 {
		t.Errorf("got %+v", h)
	}
}

func TestReadListsWhatToSend(t *testing.T) {
	h := read(`<p>Knowledge of certificates and portfolio management.</p><h3>How to apply</h3>
		<p>Submit your CV, certified copies of academic certificates, GitHub profile, and a brief note on why you want this job to jobs@acme.example.</p>
		<p>Shortlisted candidates will bring a national ID.</p>`)
	kinds := []string{}
	for _, d := range h.Documents {
		if d.Required {
			kinds = append(kinds, d.Kind)
		}
	}
	if strings.Join(kinds, ",") != "cv,certificate" || strings.Join(h.Links, ",") != "github" || len(h.Asks) != 1 {
		t.Errorf("got %+v", h)
	}
	if !strings.HasPrefix(h.Text, "Submit your CV") {
		t.Errorf("text = %q", h.Text)
	}
}

func TestReadKeepsTheAddresseeAndDeadline(t *testing.T) {
	h := read(`<strong>Job application procedure</strong><br><p>Submit your application in a sealed envelope. It must be received by 15th December 2026 at 5:00 p.m.</p>
		<p><strong>The Executive Director</strong></p><p>Plot 32 Nakasero Road</p><p>We are an equal opportunity employer.</p><p><strong>About us</strong></p><p>We lend money.</p>`)
	if !strings.HasSuffix(h.Text, "The Executive Director\nPlot 32 Nakasero Road") {
		t.Errorf("text = %q", h.Text)
	}
	if h.Deadline == nil || h.Deadline.Format("2006-01-02") != "2026-12-15" {
		t.Errorf("deadline = %v", h.Deadline)
	}
	if h := read("<h3>How to apply</h3><p>Apply by December 31st, 2026.</p>"); h.Deadline == nil || h.Deadline.Day() != 31 {
		t.Errorf("deadline = %v", h.Deadline)
	}
}
