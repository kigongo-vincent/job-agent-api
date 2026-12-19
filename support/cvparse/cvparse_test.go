package cvparse

import (
	"archive/zip"
	"bytes"
	"errors"
	"strings"
	"testing"
)

func docx(t *testing.T, parts map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for name, body := range parts {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

const body = `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>
<w:p><w:r><w:t>Experience</w:t></w:r></w:p>
<w:p><w:r><w:t>Backend Engineer</w:t></w:r><w:r><w:tab/><w:t xml:space="preserve">2023 – present</w:t></w:r></w:p>
</w:body></w:document>`

const header = `<w:hdr xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:p><w:r><w:t>Amina Nakato</w:t></w:r></w:p></w:hdr>`

func TestReadExtractsDocxTextWithTheHeaderFirst(t *testing.T) {
	doc, err := Read("cv.docx", docx(t, map[string]string{"word/document.xml": body, "word/header1.xml": header}))
	if err != nil {
		t.Fatal(err)
	}
	want := "Amina Nakato\nExperience\nBackend Engineer\t2023 – present\n"
	if doc.Text != want {
		t.Fatalf("text = %q, want %q", doc.Text, want)
	}
	if doc.PDF != nil {
		t.Fatal("a docx isn't a PDF")
	}
}

func TestReadPassesPDFsThrough(t *testing.T) {
	data := []byte("%PDF-1.7\n...")
	doc, err := Read("cv.pdf", data)
	if err != nil || !bytes.Equal(doc.PDF, data) {
		t.Fatalf("doc = %+v, err = %v", doc, err)
	}
}

func TestReadRefusesWhatItCantRead(t *testing.T) {
	legacyDoc := []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}
	if _, err := Read("cv.doc", legacyDoc); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("legacy .doc: err = %v", err)
	}
	if _, err := Read("cv.docx", docx(t, map[string]string{"word/styles.xml": "<x/>"})); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("zip without a document: err = %v", err)
	}
	imagesOnly := `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p/></w:body></w:document>`
	if _, err := Read("cv.docx", docx(t, map[string]string{"word/document.xml": imagesOnly})); !errors.Is(err, ErrEmpty) {
		t.Fatalf("no text: err = %v", err)
	}
}

func TestTheModelsAnswerIsCleanedUp(t *testing.T) {
	var p parsed
	p.FullName = "  Amina   Nakato "
	p.CountryCode = "ug"
	p.Links = append(p.Links,
		struct {
			Label string `json:"label"`
			URL   string `json:"url"`
		}{"", "github.com/amina"},
		struct {
			Label string `json:"label"`
			URL   string `json:"url"`
		}{"Email", "amina@example.com"},
	)
	p.Skills = append(p.Skills,
		struct {
			Name  string  `json:"name"`
			Years float64 `json:"years"`
		}{"Go", 3},
		struct {
			Name  string  `json:"name"`
			Years float64 `json:"years"`
		}{"go", 0},
		struct {
			Name  string  `json:"name"`
			Years float64 `json:"years"`
		}{"Docker", 0},
	)
	p.Experience = append(p.Experience, struct {
		Title      string   `json:"title"`
		Company    string   `json:"company"`
		Start      string   `json:"start"`
		End        string   `json:"end"`
		Highlights []string `json:"highlights"`
	}{"Engineer", "Lakeside", "2023-01", "", []string{"Shipped payouts.", "  "}}, struct {
		Title      string   `json:"title"`
		Company    string   `json:"company"`
		Start      string   `json:"start"`
		End        string   `json:"end"`
		Highlights []string `json:"highlights"`
	}{"Intern", "Savanna", "June 2022", "2022-13", nil})

	r := p.resume()

	if r.FullName != "Amina Nakato" || r.CountryCode != "UG" || r.Source != "cv" {
		t.Fatalf("basics = %q %q %q", r.FullName, r.CountryCode, r.Source)
	}
	if len(r.Links) != 1 || r.Links[0].URL != "https://github.com/amina" || r.Links[0].Label != "Link" {
		t.Fatalf("links = %+v", r.Links)
	}
	if len(r.Skills) != 2 || *r.Skills[0].Years != 3 || r.Skills[1].Years != nil {
		t.Fatalf("skills = %+v", r.Skills)
	}
	current, intern := r.Experience[0], r.Experience[1]
	if current.End != nil || strings.Join(current.Highlights, "|") != "Shipped payouts." {
		t.Fatalf("current role = %+v", current)
	}
	if intern.Start != "" || intern.End != nil || intern.Highlights == nil {
		t.Fatalf("malformed dates should be dropped: %+v", intern)
	}
}
