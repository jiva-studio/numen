package screencontext_test

import (
	"testing"

	"github.com/jiva-studio/numen/plugins/agents-numen/backend/internal/adapter/screencontext"
)

func TestReadScreenContext(t *testing.T) {
	const note = `{"kind":"plex","notePath":"Notes/Index.md"}`
	for _, test := range []struct {
		name    string
		encoded string
		want    string
	}{
		{name: "valid Plex", encoded: note, want: note},
		{name: "unrecognized fields", encoded: `{"kind":"plex","notePath":"Notes/Index.md","text":"omitted"}`, want: note},
		{name: "empty"},
		{name: "outside vault", encoded: `{"kind":"plex","notePath":"../Index.md"}`},
		{name: "absolute path", encoded: `{"kind":"plex","notePath":"/Index.md"}`},
		{name: "other view", encoded: `{"kind":"notes","notePath":"Index.md"}`},
		{name: "control character", encoded: `{"kind":"plex","notePath":"Index.md\nmore"}`},
		{name: "malformed", encoded: "malformed"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := screencontext.ReadScreenContext(map[string]string{"app/screen": test.encoded}); got != test.want {
				t.Errorf("context = %q, want %q", got, test.want)
			}
		})
	}
}
