package skills

import (
	"slices"
	"testing"
)

func TestFindNamesSkillsOnce(t *testing.T) {
	got := Find(20, "Strong ReactJS, Node.js and React/TypeScript. PostgreSQL. Experience with AWS/GCP; C++ and C#.", "react, docker")
	for _, want := range []string{"React", "Node.js", "TypeScript", "PostgreSQL", "AWS", "Google Cloud", "C++", "C#", "Docker"} {
		if !slices.Contains(got, want) {
			t.Errorf("%s missing from %v", want, got)
		}
	}
	if len(got) != 9 {
		t.Errorf("found %v", got)
	}
}

func TestFindTellsSkillsFromOrdinaryWords(t *testing.T) {
	if got := Find(9, "Go the extra mile, excel at your work and rest well. You express ideas."); len(got) != 0 {
		t.Errorf("found %v in ordinary words", got)
	}
	if got := Find(9, "Python, Go, or Rust"); !slices.Contains(got, "Go") {
		t.Errorf("Go missing from %v", got)
	}
	if got := Find(9, "Senior Go Developer"); !slices.Equal(got, []string{"Go"}) {
		t.Errorf("found %v", got)
	}
}

func TestCanonicalJoinsSpellings(t *testing.T) {
	for in, want := range map[string]string{"react.js": "React", "Go": "Go", "golang": "Go", "postgres": "PostgreSQL", "Beekeeping": "Beekeeping"} {
		if got := Canonical(in); got != want {
			t.Errorf("%s = %s, want %s", in, got, want)
		}
	}
}
