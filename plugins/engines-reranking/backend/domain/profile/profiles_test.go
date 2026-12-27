package profile_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/plugins/engines-reranking/backend/domain/profile"
)

const lanternID = "Harbor/Lantern-Reranker"

func newTable() *profile.Profiles {
	table := profile.NewProfiles()
	table.Put(profile.Profile{ID: lanternID, Aliases: []string{"lantern"}, MaxTokens: 256, OnnxFile: "m.onnx",
		SHA256: map[string]string{"m.onnx": "s1"}, Dependencies: map[string]string{"m.onnx": "d1"}})
	table.Put(profile.Profile{ID: profile.DefaultModel, MaxTokens: 512, OnnxFile: "m.onnx"})
	return table
}

func getLocal(t *testing.T, table *profile.Profiles, name string) profile.Profile {
	t.Helper()
	found, err := table.GetLocal(name)
	if err != nil {
		t.Fatalf("GetLocal(%q): %v", name, err)
	}
	return found
}

func TestAnEmptyModelIsTheDefault(t *testing.T) {
	for _, name := range []string{"", "  "} {
		if found := getLocal(t, newTable(), name); found.ID != profile.DefaultModel {
			t.Errorf("GetLocal(%q) = %q, want the default %q", name, found.ID, profile.DefaultModel)
		}
	}
}

func TestAModelIsFoundByItsIDOrAnAliasInAnyCase(t *testing.T) {
	for _, name := range []string{"lantern", "LANTERN", " harbor/LANTERN-reranker "} {
		if found := getLocal(t, newTable(), name); found.ID != lanternID {
			t.Errorf("GetLocal(%q) = %q, want %q", name, found.ID, lanternID)
		}
	}
}

func TestTheErrorOfAnUnknownModelNamesTheFolderAndTheKnownModels(t *testing.T) {
	for folder, table := range map[string]*profile.Profiles{
		"/data/profiles": newTable().WithFolder("/data/profiles"),
		"the profiles folder of the plugin data directory": newTable(),
	} {
		_, err := table.GetLocal("owner/unknown")

		if !errors.Is(err, profile.ErrNoProfile) || !strings.Contains(err.Error(), folder) ||
			!strings.HasSuffix(err.Error(), "choose one of "+lanternID+", "+profile.DefaultModel) {
			t.Errorf("err = %v, want ErrNoProfile with %q and the two models", err, folder)
		}
	}
}

func TestAChangeOfAReturnedProfileDoesNotChangeTheTable(t *testing.T) {
	table := newTable()
	first := getLocal(t, table, lanternID)

	first.Aliases[0] = "changed"
	first.Dependencies["m.onnx"] = "changed"
	first.SHA256["m.onnx"] = "changed"

	second := getLocal(t, table, lanternID)
	if second.Aliases[0] != "lantern" || second.Dependencies["m.onnx"] != "d1" || second.SHA256["m.onnx"] != "s1" {
		t.Errorf("the table returns %+v after a change of a returned profile", second)
	}
}
