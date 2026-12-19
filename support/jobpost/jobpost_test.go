package jobpost

import (
	"reflect"
	"testing"
)

func TestParseKeepsTheAdvertsOwnSections(t *testing.T) {
	p := Parse(`<p class="h1"><span style="font-weight: bold">About Mitre Media</span></p><p>We build <b>tools</b> for investors.</p>
		<h2>🚀 What you’ll do</h2><ul><li><p>Build APIs</p></li><li>Review code<ul><li>Daily</li></ul></li></ul>
		<p><strong>Requirements:</strong></p><p>• 5 years of Go<br>• PostgreSQL</p>
		<p><strong>Empty heading</strong></p><p><strong>What we offer</strong></p><ul><li>Remote work</li></ul><script>x()</script>`)

	want := []Section{
		{Title: "About Mitre Media", Blocks: []Block{{Text: "We build tools for investors."}}},
		{Title: "What you’ll do", Blocks: []Block{{Items: []string{"Build APIs", "Review code", "Daily"}}}},
		{Title: "Requirements", Blocks: []Block{{Items: []string{"5 years of Go", "PostgreSQL"}}}},
		{Title: "What we offer", Blocks: []Block{{Items: []string{"Remote work"}}}},
	}
	if !reflect.DeepEqual(p.Sections, want) {
		t.Fatalf("sections = %+v", p.Sections)
	}
	if len(p.Responsibilities) != 3 || len(p.Requirements) != 2 || len(p.Benefits) != 1 {
		t.Fatalf("lists = %v / %v / %v", p.Responsibilities, p.Requirements, p.Benefits)
	}
	if got := p.Overview(); got != "We build tools for investors." {
		t.Fatalf("overview = %q", got)
	}
}

func TestParseReadsHeadingsWithinADuty(t *testing.T) {
	p := Parse(`<div><b>Key responsibilities&nbsp;</b></div><div><b>1. Installation:</b></div><div>• Install hardware</div><div><b>2. Support:</b></div><div>• Help staff</div><div><b>Location</b></div><div>• Kampala</div>`)
	if !reflect.DeepEqual(p.Responsibilities, []string{"Install hardware"}) && !reflect.DeepEqual(p.Responsibilities, []string{"Install hardware", "Help staff"}) {
		t.Fatalf("responsibilities = %v", p.Responsibilities)
	}
	if p.Sections[0].Title != "Key responsibilities" || p.Sections[1].Title != "1. Installation" {
		t.Fatalf("sections = %+v", p.Sections)
	}
}

func TestParseReadsPlainAndEscapedText(t *testing.T) {
	plain := Parse("We need help.\n\nDuties:\n- Answer phones\n- File papers\n")
	if len(plain.Sections) != 2 || len(plain.Responsibilities) != 2 {
		t.Fatalf("plain = %+v", plain)
	}
	if escaped := Parse("&lt;p&gt;Build &amp;amp; ship&lt;/p&gt;"); Text(escaped.Sections) != "Build & ship" {
		t.Fatalf("escaped = %q", Text(escaped.Sections))
	}
	if empty := Parse(" "); len(empty.Sections) != 0 || empty.Overview() != "" {
		t.Fatalf("empty = %+v", empty)
	}
}
