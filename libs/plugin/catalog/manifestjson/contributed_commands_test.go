package manifestjson_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifestjson"
)

const contributedManifestHead = `{"id":"a.b","name":"A","version":"1.0.0"`

func TestACommandAtTheTopLevelOfAManifestIsDroppedWithAWarning(t *testing.T) {
	text := contributedManifestHead + `,"backend":{"entrypoint":"bin/a"},"commands":[{"id":"deck.create","title":"Create deck"}]}`

	parsed, err := manifestjson.Read(strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}

	if len(parsed.Contributes.Commands) != 0 {
		t.Errorf("the top-level commands were read: %+v", parsed.Contributes.Commands)
	}
	if !slices.Contains(parsed.Warnings, `unknown key "commands"`) {
		t.Errorf("the warnings were %v", parsed.Warnings)
	}
}

func TestAPluginWithNeitherAFrontendNorABackendMayDeclareCommands(t *testing.T) {
	text := contributedManifestHead + `,"contributes":{"commands":[{"id":"tree.open","title":"Open file tree"}]}}`

	parsed, err := manifestjson.Read(strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}

	if len(parsed.Contributes.Commands) != 1 {
		t.Errorf("the commands came out as %+v", parsed.Contributes.Commands)
	}
}
