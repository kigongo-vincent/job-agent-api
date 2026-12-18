// Package cvparse turns an uploaded CV into a structured resume.
package cvparse

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"strings"

	"app/models"
	"app/support/ai"
)

// ErrUnsupported means the file's format can't be read. Legacy Word .doc files are
// binary, and neither our extractor nor the model reads them.
var ErrUnsupported = errors.New("cvparse: unsupported file format")

// ErrEmpty means the file holds no text to read, such as a scanned CV saved as
// images inside a DOCX.
var ErrEmpty = errors.New("cvparse: the file has no readable text")

// Parser reads a CV. Implementations must not invent anything the CV doesn't say.
type Parser interface {
	Parse(ctx context.Context, doc Document) (models.Resume, ai.Usage, error)
}

// Document is a CV ready for a parser: a PDF goes as-is, everything else as text.
type Document struct {
	Name string
	PDF  []byte
	Text string
}

// Read prepares an uploaded file for parsing, judging its format by content first
// and by extension second.
func Read(name string, data []byte) (Document, error) {
	doc := Document{Name: name}
	switch {
	case bytes.HasPrefix(data, []byte("%PDF-")):
		doc.PDF = data
		return doc, nil
	case bytes.HasPrefix(data, []byte("PK\x03\x04")):
		text, err := docxText(data)
		if err != nil {
			return doc, err
		}
		doc.Text = text
	case strings.EqualFold(filepath.Ext(name), ".txt"):
		doc.Text = string(data)
	default:
		return doc, ErrUnsupported
	}
	if strings.TrimSpace(doc.Text) == "" {
		return doc, ErrEmpty
	}
	return doc, nil
}
