// Package letterpdf typesets a cover letter as a clean, single-column A4 PDF
// that applicant tracking systems can read.
package letterpdf

import (
	"bytes"
	"strings"

	"github.com/go-pdf/fpdf"
)

// Letter is everything printed on the page.
type Letter struct {
	Name     string
	Headline string
	// Contact is shown under the name, e.g. email · phone · city.
	Contact []string
	Date    string
	To      []string
	Body    string
}

// Render returns the letter as PDF bytes.
func Render(l Letter) ([]byte, error) {
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(22, 22, 22)
	pdf.SetAutoPageBreak(true, 22)
	pdf.SetTitle(l.Name+" – Cover letter", true)
	pdf.SetAuthor(l.Name, true)
	pdf.AddPage()
	tr := pdf.UnicodeTranslatorFromDescriptor("")

	pdf.SetFont("Helvetica", "B", 18)
	pdf.SetTextColor(20, 20, 24)
	pdf.MultiCell(0, 8, tr(l.Name), "", "L", false)
	if l.Headline != "" {
		pdf.SetFont("Helvetica", "", 11)
		pdf.SetTextColor(80, 80, 90)
		pdf.MultiCell(0, 6, tr(l.Headline), "", "L", false)
	}
	if contact := strings.Join(nonEmpty(l.Contact), "  ·  "); contact != "" {
		pdf.SetFont("Helvetica", "", 9.5)
		pdf.SetTextColor(90, 90, 100)
		pdf.MultiCell(0, 5, tr(contact), "", "L", false)
	}
	pdf.Ln(10)

	pdf.SetFont("Helvetica", "", 10.5)
	pdf.SetTextColor(30, 30, 36)
	if l.Date != "" {
		pdf.MultiCell(0, 5.5, tr(l.Date), "", "L", false)
		pdf.Ln(4)
	}
	for _, line := range nonEmpty(l.To) {
		pdf.MultiCell(0, 5.5, tr(line), "", "L", false)
	}
	pdf.Ln(6)

	for i, para := range Paragraphs(l.Body) {
		if i > 0 {
			pdf.Ln(3.5)
		}
		pdf.MultiCell(0, 5.8, tr(para), "", "L", false)
	}

	var out bytes.Buffer
	if err := pdf.Output(&out); err != nil {
		return nil, err
	}

	return out.Bytes(), nil
}

// Paragraphs splits text on blank lines, joining wrapped lines inside each.
func Paragraphs(text string) []string {
	var paras []string
	for _, block := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n\n") {
		lines := strings.Split(strings.TrimSpace(block), "\n")
		for i := range lines {
			lines[i] = strings.TrimSpace(lines[i])
		}
		if p := strings.Join(lines, "\n"); p != "" {
			paras = append(paras, p)
		}
	}

	return paras
}

func nonEmpty(values []string) []string {
	var out []string
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}

	return out
}
