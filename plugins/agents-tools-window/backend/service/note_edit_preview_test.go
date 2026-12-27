package service_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/agents-tools-window/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/agents-tools-window/backend/service"
)

func TestNoteEditPreviewComparesWithTheTextTheCallNames(t *testing.T) {
	getFiles := func(vault domain.VaultID) host.FileReader {
		return testsupport.Files{Texts: map[string]string{notePath: "Herons of the " + string(vault) + ".\n"}}
	}
	diff := "--- a/notes/Heron.md\n+++ b/notes/Heron.md\n@@ -1 +1 @@\n-Herons walk.\n+Herons fly.\n"
	for name, c := range map[string]struct {
		on        service.Host
		arguments string
		removed   string
	}{
		"the note of the vault of the call": {service.Host{GetFiles: getFiles}, `"proposedText":"Herons fly.\n"`, "-Herons of the marsh."},
		"the original text":                 {service.Host{GetFiles: getFiles}, `"originalText":"Herons sleep.\n","proposedText":"Herons fly.\n"`, "-Herons sleep."},
		"a diff":                            {service.Host{GetFiles: getFiles}, `"diff":` + strconv.Quote(diff), "-Herons walk."},
		"no text without a host":            {service.Host{}, `"proposedText":"Herons fly.\n"`, ""},
	} {
		t.Run(name, func(t *testing.T) {
			w := windowTools{registry: newRegistry(t, c.on)}
			var answer struct {
				Path      string `json:"path"`
				Diff      string `json:"diff"`
				Additions int    `json:"additions"`
				Deletions int    `json:"deletions"`
			}

			if failure := w.call(t, "note_edit_preview", `{"path":"`+notePath+`",`+c.arguments+`}`, nil, &answer); failure != "" {
				t.Fatal(failure)
			}

			deletions := 0
			if c.removed != "" {
				deletions = 1
			}
			if answer.Path != notePath || answer.Additions != 1 || answer.Deletions != deletions {
				t.Errorf("returned %+v, want %s with +1 -%d", answer, notePath, deletions)
			}
			if !strings.Contains(answer.Diff, "+Herons fly.") || !strings.Contains(answer.Diff, c.removed) {
				t.Errorf("the diff is %q, want Herons fly. added and %q", answer.Diff, c.removed)
			}
		})
	}
}

func TestNoteEditPreviewReportsAnErrorAsAToolError(t *testing.T) {
	w := newWindowTools(t)

	failure := w.call(t, "note_edit_preview", `{"path":"`+notePath+`"}`, nil, nil)

	if want := "either proposedText or diff is required"; !strings.Contains(failure, want) {
		t.Errorf("note_edit_preview with neither proposedText nor diff gave %q, want %q", failure, want)
	}
}

func TestNoteEditPreviewSchemaNamesTheTextArguments(t *testing.T) {
	w := newWindowTools(t)

	properties := getSchemaProperties(t, getToolSchema(t, w.registry, "note_edit_preview", false))

	requireKeys(t, "the input schema of note_edit_preview", properties,
		[]string{"path", "proposedText", "originalText", "diff"}, []string{"proposedContent", "originalContent"})
}
