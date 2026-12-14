package plugincommand_test

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultconfig"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/plugincommand"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/plugin/catalog/when"
)

func TestARunnerOverTheVaultFilesRunsACommandOverNotesOfItsTypeAlone(t *testing.T) {
	declared := &declaredCommands{entries: []plugin.CommandEntry{
		{PluginID: "md.numen.links", Command: manifest.Command{ID: "fetch", Title: "Fetch", When: "target.noteType == 'link'"}},
	}}
	v := domain.Vault{ID: "v-links", Name: "Links", Path: vaulttest.CreateVault(t, map[string]string{
		"links/talk.md":  "---\ntype: link\nurl: https://video.example/talk\n---\n",
		"notes/plain.md": "# A plain note\n",
	}, nil)}
	run := plugincommand.NewRunner(declared, declared, getTypes(), vaultreader.Readers{Options: vaultconfig.Options{}}, nil, when.NewConditions())

	if _, err := run.Run(t.Context(), v, plugin.CommandCall{PluginID: "md.numen.links", Command: "fetch", Path: "links/talk.md"}); err != nil {
		t.Fatalf("the link note answered %v", err)
	}
	if _, err := run.Run(t.Context(), v, plugin.CommandCall{PluginID: "md.numen.links", Command: "fetch", Path: "notes/plain.md"}); !errors.Is(err, plugin.ErrBadArguments) {
		t.Fatalf("the plain note answered %v, want %v", err, plugin.ErrBadArguments)
	}
	if len(declared.calls) != 1 || declared.calls[0].Path != "links/talk.md" {
		t.Errorf("ran %+v, want the link note alone", declared.calls)
	}
}
