// Package jobpost turns the HTML of a job advert into the sections it was
// written in, so it reads the way the employer laid it out.
package jobpost

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Version changes whenever Parse reads adverts differently, so postings saved
// by an older version are read again on the next crawl.
const Version = "7"

// maxLength stops a runaway page from being stored whole.
const maxLength = 40_000

// Section is a heading and what's under it. The opening section often has no title.
type Section struct {
	Title  string  `json:"title"`
	Blocks []Block `json:"blocks"`
}

// Block is either a paragraph or a bullet list.
type Block struct {
	Text  string   `json:"text,omitempty"`
	Items []string `json:"items,omitempty"`
}

// Posting is a whole advert, with the lists people look for picked out.
type Posting struct {
	Sections         []Section
	Responsibilities []string
	Requirements     []string
	Benefits         []string
	// Needs and Extras are every line, bulleted or not, under the headings that
	// say what's required and what's only nice to have.
	Needs  []string
	Extras []string
}

// Parse reads an advert from HTML or plain text.
func Parse(body string) Posting {
	if !strings.Contains(body, "<") && strings.Contains(body, "&lt;") {
		body = html.UnescapeString(body)
	}
	r := &reader{}
	if strings.Contains(body, "<") {
		if doc, err := html.Parse(strings.NewReader(body)); err == nil {
			r.walk(doc, style{})
		}
		r.flush()
	} else {
		for text := range strings.Lines(html.UnescapeString(body)) {
			r.write(text, style{})
			r.flush()
		}
	}

	return assemble(r.lines)
}

// Text is the whole advert as plain text.
func Text(sections []Section) string {
	var b strings.Builder
	for _, s := range sections {
		if s.Title != "" {
			b.WriteString(s.Title + "\n")
		}
		for _, block := range s.Blocks {
			if block.Text != "" {
				b.WriteString(block.Text + "\n\n")
			}
			for _, item := range block.Items {
				b.WriteString("- " + item + "\n")
			}
			if len(block.Items) > 0 {
				b.WriteString("\n")
			}
		}
	}

	return strings.TrimSpace(b.String())
}

// Overview is the opening of the advert in a few sentences, preferring what it
// says about the role over what it says about the company.
func (p Posting) Overview() string {
	const enough, most = 240, 600
	var out string
	take := func(s Section) bool {
		for _, b := range s.Blocks {
			if b.Text == "" {
				continue
			}
			out = strings.TrimSpace(out + "\n\n" + b.Text)
			if utf8.RuneCountInString(out) >= enough {
				return true
			}
		}
		return false
	}
	for _, s := range p.Sections {
		if aboutRole.MatchString(s.Title) && take(s) {
			return shorten(out, most)
		}
	}
	if out == "" {
		for _, s := range p.Sections {
			if take(s) {
				break
			}
		}
	}
	if out == "" && len(p.Sections) > 0 && len(p.Sections[0].Blocks) > 0 {
		out = strings.Join(p.Sections[0].Blocks[0].Items, ". ")
	}

	return shorten(out, most)
}

// shorten cuts s after the last whole sentence that fits, or else the last word.
func shorten(s string, most int) string {
	runes := []rune(s)
	if len(runes) <= most {
		return s
	}
	cut := string(runes[:most])
	if end := strings.LastIndexAny(cut, ".!?"); end > len(cut)/3 {
		return cut[:end+1]
	}
	if end := strings.LastIndexByte(cut, ' '); end > 0 {
		cut = cut[:end]
	}

	return cut + "…"
}

type line struct {
	text string
	// level is 1 to 6 for a heading, 7 for a line in bold, 8 for a line ending in
	// a colon, which is only a heading if a list follows, and 0 for body text.
	level int
	item  bool
}

type style struct {
	bold    bool
	heading int
	li      *html.Node
}

// reader collects the advert's lines.
type reader struct {
	lines         []line
	buf           strings.Builder
	start         style
	letters, bold int
	lastItem      *html.Node
	length        int
}

func (r *reader) walk(n *html.Node, s style) {
	switch n.Type {
	case html.TextNode:
		r.write(n.Data, s)
		return
	case html.ElementNode:
		switch n.DataAtom {
		case atom.Script, atom.Style, atom.Head, atom.Img, atom.Svg, atom.Button, atom.Form, atom.Iframe, atom.Noscript:
			return
		case atom.Br, atom.Hr:
			r.flush()
			return
		case atom.B, atom.Strong:
			s.bold = true
		case atom.Li:
			s.li = n
		case atom.Td, atom.Th:
			r.buf.WriteByte(' ')
		}
		s.heading = max(s.heading, headingLevel(n))
		s.bold = s.bold || boldStyle.MatchString(attr(n, "style"))
	}
	block := isBlock(n.DataAtom)
	if block {
		r.flush()
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		r.walk(c, s)
	}
	// "Email us" linked to an address would lose the address.
	if to, ok := strings.CutPrefix(attr(n, "href"), "mailto:"); ok && n.DataAtom == atom.A {
		to, _, _ = strings.Cut(to, "?")
		if strings.Contains(to, "@") && !strings.Contains(strings.ToLower(r.buf.String()), strings.ToLower(to)) {
			r.write(" ("+to+")", s)
		}
	}
	if block {
		r.flush()
	}
}

func (r *reader) write(text string, s style) {
	seen := 0
	for _, c := range text {
		if unicode.IsLetter(c) || unicode.IsDigit(c) {
			seen++
		}
	}
	if r.letters == 0 && seen > 0 {
		r.start = s
	}
	r.letters += seen
	if s.bold {
		r.bold += seen
	}
	r.buf.WriteString(text)
}

var (
	boldStyle = regexp.MustCompile(`(?i)font-weight:\s*(bold|[6-9]00)`)
	bullet    = regexp.MustCompile(`^(?:[•·▪◦‣●○■✓✔➢➤*]\s*|[-–—]\s+)`)
)

func (r *reader) flush() {
	text := strings.Join(strings.Fields(r.buf.String()), " ")
	letters, bold, s := r.letters, r.bold, r.start
	r.buf.Reset()
	r.letters, r.bold, r.start = 0, 0, style{}
	if letters == 0 || r.length > maxLength {
		return
	}
	r.length += len(text)

	item := s.li != nil
	if mark := bullet.FindString(text); mark != "" && s.heading == 0 {
		text, item = strings.TrimSpace(text[len(mark):]), true
	}
	if item {
		if s.li != nil && s.li == r.lastItem {
			r.lines[len(r.lines)-1].text += " " + text
			return
		}
		r.lastItem = s.li
		r.lines = append(r.lines, line{text: text, item: true})
		return
	}
	r.lastItem = nil

	size := utf8.RuneCountInString(text)
	l := line{text: text}
	switch {
	case s.heading > 0 && size <= 140:
		l.level = s.heading
	case bold == letters && size <= 90 && !strings.HasSuffix(text, "."):
		l.level = 7
	case strings.HasSuffix(text, ":") && size <= 70:
		l.level = 8
	}
	r.lines = append(r.lines, l)
}

func isBlock(a atom.Atom) bool {
	switch a {
	case atom.P, atom.Div, atom.Ul, atom.Ol, atom.Li, atom.Section, atom.Article, atom.Header, atom.Footer, atom.Blockquote, atom.Table, atom.Tr,
		atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6, atom.Pre, atom.Dl, atom.Dt, atom.Dd:
		return true
	}

	return false
}

// headingLevel also reads class="h2", which some boards use in place of the tag.
func headingLevel(n *html.Node) int {
	switch n.DataAtom {
	case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
		return int(n.Data[1] - '0')
	}
	if class := attr(n, "class"); len(class) == 2 && class[0] == 'h' && class[1] >= '1' && class[1] <= '6' {
		return int(class[1] - '0')
	}

	return 0
}

func attr(n *html.Node, name string) string {
	for _, a := range n.Attr {
		if a.Key == name {
			return a.Val
		}
	}

	return ""
}

type kind int

const (
	other kind = iota
	duties
	needs
	perks
	extras
)

var (
	aboutRole = regexp.MustCompile(`(?i)\b(about (the|this) (role|job|position|opportunity)|the (role|position|opportunity)|job (purpose|summary|description|overview)|role (purpose|summary|overview)|position (summary|overview)|overview|your mission)\b`)
	// Checked in this order: "What you'll need" is a need, not a duty.
	kinds = []struct {
		kind  kind
		title *regexp.Regexp
	}{
		{extras, regexp.MustCompile(`(?i)nice to have|\bbonus( points)?\b|preferred|desired|desirable|plus(es)?$`)},
		{perks, regexp.MustCompile(`(?i)benefit|perks|what (we|you'll|you will|you) (offer|get|can expect)|we offer|why (join|work|you'll love)|compensation|beneficios|wir bieten`)},
		{needs, regexp.MustCompile(`(?i)require|qualif|what (you|you'll|you will) (bring|need|have)|who (you are|we're looking for)|(we're|are|we are) looking for|must.?have|skills|experience|about you|ideal candidate|eligib|competenc|requisit|habilidades|profil`)},
		{duties, regexp.MustCompile(`(?i)responsib|what (you'll|you will) (do|be doing|work on)|you will:?$|dut(y|ies)|day.to.day|tasks|your (role|impact)|responsabilidades|aufgaben`)},
	}
)

func kindOf(title string) (kind, bool) {
	title = strings.ReplaceAll(title, "’", "'")
	for _, k := range kinds {
		if k.title.MatchString(title) {
			return k.kind, true
		}
	}

	return other, false
}

func assemble(lines []line) Posting {
	var p Posting
	section := Section{}
	current, level, held := other, 0, false
	lists := map[kind]*[]string{duties: &p.Responsibilities, needs: &p.Requirements, perks: &p.Benefits}
	close := func() {
		// A heading with nothing under it is noise, unless it names a part of the
		// advert whose own headings come next.
		if len(section.Blocks) > 0 || held {
			p.Sections = append(p.Sections, section)
		}
	}

	for i, l := range lines {
		if l.level == 8 && (i+1 == len(lines) || !lines[i+1].item) {
			l.level = 0
		}
		if l.level > 0 {
			title := cleanTitle(l.text)
			k, known := kindOf(title)
			within := current != other && (l.level > level || held && len(section.Blocks) == 0)
			close()
			section = Section{Title: title}
			switch {
			case known:
				current, level, held = k, l.level, k != other
			case within:
				held = false
			default:
				current, level, held = other, l.level, false
			}
			continue
		}
		switch current {
		case needs:
			p.Needs = append(p.Needs, l.text)
		case extras:
			p.Extras = append(p.Extras, l.text)
		}
		last := len(section.Blocks) - 1
		switch {
		case !l.item:
			section.Blocks = append(section.Blocks, Block{Text: l.text})
		case last >= 0 && section.Blocks[last].Items != nil:
			section.Blocks[last].Items = append(section.Blocks[last].Items, l.text)
		default:
			section.Blocks = append(section.Blocks, Block{Items: []string{l.text}})
		}
		if list := lists[current]; l.item && list != nil && len(*list) < 40 {
			*list = append(*list, shorten(l.text, 290))
		}
	}
	if len(section.Blocks) > 0 {
		p.Sections = append(p.Sections, section)
	}

	return p
}

// cleanTitle drops the decoration around a heading: emoji, bullets and colons.
func cleanTitle(s string) string {
	s = strings.TrimLeftFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune(`"“'‘(¿¡`, r)
	})

	return strings.TrimSpace(strings.TrimRight(strings.TrimSpace(s), ":*"))
}
