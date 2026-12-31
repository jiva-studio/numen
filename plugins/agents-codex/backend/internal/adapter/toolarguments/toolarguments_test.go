package toolarguments_test

import (
	"testing"

	"github.com/jiva-studio/numen/plugins/agents-codex/backend/internal/adapter/toolarguments"
)

func TestTheSubjectOfACallIsItsQueryElseItsPath(t *testing.T) {
	for _, tc := range []struct{ arguments, about, path string }{
		{`{"path":"Garden/Beds.md","start":4}`, "Garden/Beds.md", "Garden/Beds.md"},
		{`{"file":"Orchard.md","query":"pear trees"}`, "pear trees", "Orchard.md"},
		{`{"title":"Compost","about":"layers"}`, "layers", ""},
		{`{"query":"","title":"Seed list"}`, "Seed list", ""},
		{`{"path":4,"file":"Seeds.md","query":false,"about":"Sowing"}`, "Sowing", "Seeds.md"},
		{`{"path":"Beds.md","count":1e999}`, "", ""},
		{`{"count":3}`, "", ""},
		{`["Garden.md"]`, "", ""},
		{`{"path":"Garden.md","broken":`, "", ""},
		{`{"path":`, "", ""},
		{``, "", ""},
	} {
		about, path := toolarguments.Codec{}.ReadSubject([]byte(tc.arguments))
		if about != tc.about || path != tc.path {
			t.Errorf("ReadSubject(%s) = %q, %q, want %q, %q", tc.arguments, about, path, tc.about, tc.path)
		}
	}
}
