package settings

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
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

func TestOpenAtPreservesJSONErrorsAndLocations(t *testing.T) {
	t.Parallel()
	files := NewFiles()
	path := filepath.Join(t.TempDir(), "numen.json")
	for input, cause := range map[string]any{
		`{"app":}`:        new(*json.SyntaxError),
		`{"v":"invalid"}`: new(*json.UnmarshalTypeError),
	} {
		if err := os.WriteFile(path, []byte(input), 0o600); err != nil {
			t.Fatal(err)
		}
		file := files.GetDeclaration().CreateDefaultFile()
		err := files.OpenAt(path, &file)
		if !errors.As(err, cause) || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), "byte") {
			t.Errorf("OpenAt(%q) = %v, want %T with the file and byte location", input, err, cause)
		}
	}
}

func TestOpenAtReturnsDirectoryReadError(t *testing.T) {
	t.Parallel()
	files := NewFiles()
	file := files.GetDeclaration().CreateDefaultFile()
	err := files.OpenAt(t.TempDir(), &file)
	var pathError *os.PathError
	if !errors.As(err, &pathError) {
		t.Errorf("OpenAt(directory) = %v, want a path error", err)
	}
}

func TestFileRejectsNullPluginAndRetainsValidSettings(t *testing.T) {
	t.Parallel()
	var file File
	if err := json.Unmarshal([]byte(`{"org.invalid":null,"org.valid":{"enabled":true}}`), &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Header.Notices) != 1 || len(file.Plugins) != 1 || file.Plugins["org.valid"]["enabled"] != true {
		t.Errorf("notices = %v, plugins = %v", file.Header.Notices, file.Plugins)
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
