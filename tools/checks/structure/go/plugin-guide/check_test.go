// Package pluginguide is the check `go/plugin-guide`, run on the tree with the planted violations that prove it.
// The guide of plugin authors lists the names a manifest may declare, and the manifest reader refuses every other name.
package pluginguide

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
)

// The guide lists the permissions, the capabilities and the activation events the manifest reader accepts, and no other.
func TestThePluginGuideListsTheNamesTheManifestReaderAccepts(t *testing.T) {
	content, err := os.ReadFile(filepath.Join(load.RepoRootDir, "docs", "plugins", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	guide := string(content)
	for _, one := range []struct {
		field      string
		documented []string
		accepted   []string
	}{
		{
			"permissions", readFieldNames(guide, "permissions", "Any other value"),
			append(manifest.ListPluginPermissions(), manifest.FormatConnectionsUse("<operation>")),
		},
		{"capabilities", readFieldNames(guide, "capabilities", ""), manifest.ListPluginCapabilities()},
		{"activationEvents", readFieldPoints(guide, "activationEvents"), manifest.ListPluginActivationEvents()},
	} {
		if len(one.documented) == 0 || len(one.accepted) == 0 {
			t.Errorf("%s: the guide lists %d names and the manifest reader accepts %d: the rule is checked against nothing",
				one.field, len(one.documented), len(one.accepted))
		}
		for _, difference := range getNameDifferences(one.documented, one.accepted) {
			t.Errorf("%s: %s", one.field, difference)
		}
	}
}

// The rule rejects a name only the guide lists and a name the guide omits, and passes equal lists in another order.
func TestPluginGuideRule_RejectsPlantedViolations(t *testing.T) {
	accepted := []string{"vault:read", "index:read"}
	if got := getNameDifferences([]string{"index:read", "vault:read"}, accepted); len(got) != 0 {
		t.Errorf("equal lists differ: %q", got)
	}
	want := []string{"the guide lists root, which the manifest reader refuses", "the guide omits index:read"}
	if got := getNameDifferences([]string{"vault:read", "root"}, accepted); !slices.Equal(got, want) {
		t.Errorf("the rule rejects %q, want %q", got, want)
	}
}

func TestTheFieldsOfTheGuideAreReadToTheEndOfTheirLists(t *testing.T) {
	const guide = "- **`permissions`**: Whitelisted: `vault:read` and `index:read`. Any other value, such as `root`, is rejected.\n" +
		"- **`capabilities`**: Resolved by the host (`tools`, `search.source`).\n" +
		"- **`activationEvents`**: Each `{ \"event\", \"when\" }`:\n" +
		"  - `onIndexChanged` (delivered as `onIndexChanged:<vault id>`)\n" +
		"  - `onFilesChanged` (after a write)\n" +
		"- **`settings`**: Rows:\n" +
		"  - `boolean`\n"
	for _, one := range []struct {
		name string
		got  []string
		want []string
	}{
		{"a list with an end", readFieldNames(guide, "permissions", "Any other value"), []string{"vault:read", "index:read"}},
		{"a list to the end of the line", readFieldNames(guide, "capabilities", ""), []string{"tools", "search.source"}},
		{"the points below a field", readFieldPoints(guide, "activationEvents"), []string{"onIndexChanged", "onFilesChanged"}},
		{"a field the guide does not describe", readFieldNames(guide, "targets", ""), nil},
		{"the points of a field the guide does not describe", readFieldPoints(guide, "targets"), nil},
	} {
		if !slices.Equal(one.got, one.want) {
			t.Errorf("%s is read as %q, want %q", one.name, one.got, one.want)
		}
	}
}

func TestMain(m *testing.M) {
	os.Exit(load.RunTests(m))
}
