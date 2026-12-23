package screencontext_test

import (
	"encoding/json"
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
		{name: "open note", encoded: `{"kind":"note","notePath":"Notes/Index.md"}`, want: `{"kind":"note","notePath":"Notes/Index.md"}`},
		{name: "open recording", encoded: `{"kind":"recording","filePath":"Talks/Tide.m4a"}`, want: `{"kind":"recording","filePath":"Talks/Tide.m4a"}`},
		{
			name:    "note the person came from",
			encoded: `{"kind":"note","notePath":"Notes/Index.md","isPrevious":true}`,
			want:    `{"kind":"note","notePath":"Notes/Index.md","isPrevious":true}`,
		},
		{
			name:    "recording the person came from",
			encoded: `{"kind":"recording","filePath":"Talks/Tide.m4a","isPrevious":true}`,
			want:    `{"kind":"recording","filePath":"Talks/Tide.m4a","isPrevious":true}`,
		},
		{
			name:    "Plex the person came from",
			encoded: `{"kind":"plex","notePath":"Notes/Index.md","isPrevious":true}`,
			want:    `{"kind":"plex","notePath":"Notes/Index.md","isPrevious":true}`,
		},
		{
			name:    "note with the path of a recording",
			encoded: `{"kind":"note","notePath":"Notes/Index.md","filePath":"../Tide.m4a"}`,
			want:    `{"kind":"note","notePath":"Notes/Index.md"}`,
		},
		{
			name:    "recording with the path of a note",
			encoded: `{"kind":"recording","filePath":"Talks/Tide.m4a","notePath":"../Index.md"}`,
			want:    `{"kind":"recording","filePath":"Talks/Tide.m4a"}`,
		},
		{name: "note without its path", encoded: `{"kind":"note","filePath":"Talks/Tide.m4a"}`},
		{name: "recording without its path", encoded: `{"kind":"recording","notePath":"Notes/Index.md"}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := screencontext.ReadScreenContext(map[string]string{"app/screen": test.encoded}); got != test.want {
				t.Errorf("context = %q, want %q", got, test.want)
			}
		})
	}
}

func TestReadScreenContextRejectsAPathOutsideTheVaultForEveryKind(t *testing.T) {
	fields := map[string]string{"plex": "notePath", "note": "notePath", "recording": "filePath"}
	for kind, field := range fields {
		if got := readScreen(t, map[string]any{"kind": kind, field: "Talks/Tide"}); got == "" {
			t.Errorf("a %s with a path in the vault gives no context", kind)
		}
		for _, path := range []string{"", ".", "..", "../Tide", "/Tide", "Talks//Tide", "Talks/../Tide", `Talks\Tide`, "Tide\nmore"} {
			if got := readScreen(t, map[string]any{"kind": kind, field: path}); got != "" {
				t.Errorf("a %s at %q gives the context %q, want none", kind, path, got)
			}
		}
	}
}

func readScreen(t *testing.T, screen map[string]any) string {
	t.Helper()
	encoded, err := json.Marshal(screen)
	if err != nil {
		t.Fatal(err)
	}
	return screencontext.ReadScreenContext(map[string]string{"app/screen": string(encoded)})
}
