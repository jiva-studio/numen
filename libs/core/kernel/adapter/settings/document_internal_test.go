package settings

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestStorePath_ReplacesScalarOnThePath(t *testing.T) {
	t.Parallel()
	object := map[string]any{"a": "scalar"}
	for _, path := range [][]string{{"a", "b"}, {"missing"}} {
		if value, found := lookupPath(object, path); found {
			t.Errorf("lookupPath(%v) = %v, want nothing", path, value)
		}
	}

	storePath(object, []string{"a", "b", "c"}, 42)

	if got, found := lookupPath(object, []string{"a", "b", "c"}); !found || got != 42 {
		t.Errorf("lookupPath after storePath = %v, %v, want 42", got, found)
	}
}

func TestListUndeclaredKeys_ReturnsSortedPaths(t *testing.T) {
	t.Parallel()
	got := listUndeclaredKeys(NewAppDeclaration().manifest.Settings, map[string]any{"appearance": map[string]any{"bogus": 1}, "zzz": 2, "aaa": 3})

	if want := []string{"aaa", "appearance.bogus", "zzz"}; !slices.Equal(got, want) {
		t.Errorf("undeclared = %v, want %v", got, want)
	}
}

func TestFile_ReadsAndWritesValidPluginNextToInvalidEntries(t *testing.T) {
	t.Parallel()
	file := NewAppDeclaration().CreateDefaultFile()
	if err := json.Unmarshal([]byte(`{"v":1,"app":123,"BAD ID":{},"valid.plugin":42,"ok.plugin":{"k":"v"}}`), &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Header.Notices) != 3 {
		t.Errorf("the notices are %q, want one for each of the 3 invalid entries", file.Header.Notices)
	}
	if file.Plugins["ok.plugin"]["k"] != "v" {
		t.Errorf("ok.plugin = %v", file.Plugins["ok.plugin"])
	}

	written, err := file.WriteJSON()
	if err != nil || !strings.Contains(written, `"ok.plugin"`) {
		t.Errorf("WriteJSON = %q, %v", written, err)
	}
}
