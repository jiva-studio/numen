package toolarguments_test

import (
	"testing"

	"github.com/jiva-studio/numen/plugins/agents-claude/backend/internal/adapter/toolarguments"
)

func TestTheSubjectOfACallIsItsQueryElseItsPath(t *testing.T) {
	for _, tc := range []struct{ arguments, about, path string }{
		{`{"path":"Garden/Beds.md","start":4}`, "Garden/Beds.md", "Garden/Beds.md"},
		{`{"file":"Orchard.md","query":"pear trees"}`, "pear trees", "Orchard.md"},
		{`{"title":"Compost","about":"layers"}`, "layers", ""},
		{`{"query":"","title":"Seed list"}`, "Seed list", ""},
		{`{"count":3}`, "", ""},
		{`["Garden.md"]`, "", ""},
		{`{"path":"Garden.md","bad":1e1000}`, "", ""},
		{`{"path":`, "", ""},
		{``, "", ""},
	} {
		about, path := toolarguments.Codec{}.ReadSubject([]byte(tc.arguments))
		if about != tc.about || path != tc.path {
			t.Errorf("ReadSubject(%s) = %q, %q, want %q, %q", tc.arguments, about, path, tc.about, tc.path)
		}
	}
}

func TestTheTextOfAFieldIsReadAsFarAsItHasArrived(t *testing.T) {
	cases := []struct{ arguments, want string }{
		{`{"path":"Garden/Beds.md","text":"# Beds\n\nRaised beds of oak`, "# Beds\n\nRaised beds of oak"},
		{`{"path":"Garden/Beds.md","text":"Tomatoes \"cherry\""}`, `Tomatoes "cherry"`},
		{`{"path":"Garden/Beds.md","text":"Tomatoes \`, "Tomatoes "},
		{`{"path":"Garden/Beds.md","text":"Tomatoes \u00`, "Tomatoes "},
		{"{\"path\":\"Garden/Beds.md\",\"text\":\"Beet \xc3", "Beet "},
		{`{"path":"Garden/Beds.md","text":"a\`, "a"},
		{`{"path":"Garden/Beds.md","text":""}`, ""},
		{`{"path":"Garden/Beds.md","text" "missing colon"}`, ""},
		{`{"path":"Garden/Beds.md","te`, ""},
		{`{"path":"Garden/Beds.md","text":4}`, ""},
	}
	for _, one := range cases {
		if got := (toolarguments.Codec{}).ReadPartialText(one.arguments, "text"); got != one.want {
			t.Errorf("ReadPartialText(%q) = %q, want %q", one.arguments, got, one.want)
		}
	}
}
