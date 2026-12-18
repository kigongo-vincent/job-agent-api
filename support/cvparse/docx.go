package cvparse

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
)

// The main document part plus headers, where many CVs keep the name and contact line.
func isTextPart(name string) bool {
	return name == "word/document.xml" ||
		(strings.HasPrefix(name, "word/header") && strings.HasSuffix(name, ".xml"))
}

// docxText pulls the visible text out of a Word document, one paragraph per line.
func docxText(data []byte) (string, error) {
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", ErrUnsupported
	}
	var out strings.Builder
	found := false
	// Headers first, so the name and contact details come before the body.
	for _, pass := range []func(string) bool{
		func(n string) bool { return isTextPart(n) && n != "word/document.xml" },
		func(n string) bool { return n == "word/document.xml" },
	} {
		for _, f := range archive.File {
			if !pass(f.Name) {
				continue
			}
			found = true
			if err := paragraphs(f, &out); err != nil {
				return "", fmt.Errorf("cvparse: reading %s: %w", f.Name, err)
			}
		}
	}
	if !found {
		return "", ErrUnsupported
	}
	return out.String(), nil
}

// Uncompressed parts larger than this are not a CV; the cap guards against zip bombs.
const maxPartBytes = 20 << 20

func paragraphs(f *zip.File, out *strings.Builder) error {
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()

	dec := xml.NewDecoder(io.LimitReader(rc, maxPartBytes))
	inText := false
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "t":
				inText = true
			case "tab":
				out.WriteByte('\t')
			case "br", "cr":
				out.WriteByte('\n')
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				inText = false
			case "p":
				out.WriteByte('\n')
			}
		case xml.CharData:
			if inText {
				out.Write(t)
			}
		}
	}
}
