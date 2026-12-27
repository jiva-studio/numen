package settings

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/logs"
)

/* -------------------------------- save.go --------------------------------- */

func TestSaveHelpersIndentRangeAndShape(t *testing.T) {
	t.Parallel()
	// isFieldCovered matches exact field and nested prefix, not partial segment.
	if !isFieldCovered([]string{"app", "appearance"}, "app.appearance") {
		t.Fatalf("exact match should be covered")
	}
	if !isFieldCovered([]string{"app", "appearance"}, "app.appearance.theme") {
		t.Fatalf("child field should be covered")
	}
	if isFieldCovered([]string{"app", "appear"}, "app.appearance.theme") {
		t.Fatalf("partial segment must not be covered")
	}

	// replaceRange guards invalid bounds and splices valid bounds.
	raw := []byte("abcdef")
	if got := string(replaceRange(raw, -1, 2, []byte("X"))); got != "abcdef" {
		t.Fatalf("negative from = %q", got)
	}
	if got := string(replaceRange(raw, 4, 2, []byte("X"))); got != "abcdef" {
		t.Fatalf("to < from = %q", got)
	}
	if got := string(replaceRange(raw, 2, 10, []byte("X"))); got != "abcdef" {
		t.Fatalf("to > len = %q", got)
	}
	if got := string(replaceRange(raw, 1, 4, []byte("XY"))); got != "aXYef" {
		t.Fatalf("valid replaceRange = %q", got)
	}

	// getIndent returns empty on single-line JSON and preserves leading spaces/tabs on multi-line JSON.
	if got := getIndent([]byte(`{"a":1}`), 5); got != "" {
		t.Fatalf("single line indent = %q", got)
	}
	multi := []byte("{\n  \t\"a\": 1\n}")
	if got := getIndent(multi, strings.Index(string(multi), "1")); got != "  \t" {
		t.Fatalf("multi line indent = %q", got)
	}

	// parseObjectShape rejects non-object and duplicate keys.
	if _, err := parseObjectShape([]byte(`[1, 2]`)); !errors.Is(err, errNotASection) {
		t.Fatalf("array shape = %v, want errNotASection", err)
	}
	if _, err := parseObjectShape([]byte(`{"a": 1, "a": 2}`)); !errors.Is(err, errRepeated) {
		t.Fatalf("duplicate key shape = %v, want errRepeated", err)
	}

	// applySetting rejects empty path, replaces existing value, appends to single-line & multi-line & empty object.
	if _, err := applySetting([]byte(`{}`), Setting{}); err == nil {
		t.Fatalf("empty setting path should fail")
	}
	patched, err := applySetting([]byte(`{}`), Setting{At: []string{"app", "theme"}, Written: "dark"})
	if err != nil || !strings.Contains(string(patched), `"theme": "dark"`) {
		t.Fatalf("append to empty = (%q, %v)", patched, err)
	}
	inlinePatched, err := applySetting([]byte(`{"a": 1}`), Setting{At: []string{"b", "c"}, Written: true})
	if err != nil || string(inlinePatched) != `{"a": 1, "b": {"c": true}}` {
		t.Fatalf("append to inline = (%q, %v)", inlinePatched, err)
	}
	replaced, err := applySetting([]byte("{\n  \"a\": {\n    \"x\": 1\n  }\n}"), Setting{At: []string{"a", "x"}, Written: 2})
	if err != nil || !strings.Contains(string(replaced), `"x": 2`) {
		t.Fatalf("replace nested = (%q, %v)", replaced, err)
	}
	if _, err := applySetting([]byte(`{"a": 1}`), Setting{At: []string{"a", "b"}, Written: 2}); !errors.Is(err, errNotASection) {
		t.Fatalf("nested under scalar = %v, want errNotASection", err)
	}

	// Files nil guards, log level clamping, and version increments.
	var nilFiles *Files
	if nilFiles.GetLogLevel() != logs.DefaultLevel || nilFiles.GetVersion() != 0 {
		t.Fatalf("nil Files defaults mismatch")
	}
	nilFiles.setLogLevel(logs.LevelError)
	if err := nilFiles.Save(filepath.Join(t.TempDir(), "s.json"), nil); !errors.Is(err, ErrNoFiles) {
		t.Fatalf("nil Files Save = %v, want ErrNoFiles", err)
	}

	files := NewFiles()
	if files.GetLogLevel() != logs.DefaultLevel {
		t.Fatalf("initial log level = %v", files.GetLogLevel())
	}
	files.setLogLevel(logs.LevelDebug)
	if files.GetLogLevel() != logs.LevelDebug {
		t.Fatalf("debug log level = %v", files.GetLogLevel())
	}
	files.setLogLevel(logs.Level(999))
	if files.GetLogLevel() != logs.DefaultLevel {
		t.Fatalf("out-of-range log level should fall back to default, got %v", files.GetLogLevel())
	}

	// isUnwritable matches ErrPermission and EROFS only.
	if !isUnwritable(fs.ErrPermission) || !isUnwritable(syscall.EROFS) || isUnwritable(fs.ErrNotExist) {
		t.Fatalf("isUnwritable mismatch")
	}

	// resolvePath follows relative symlinks to target file.
	dir := t.TempDir()
	realFile := filepath.Join(dir, "real.json")
	linkFile := filepath.Join(dir, "link.json")
	if err := os.WriteFile(realFile, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real.json", linkFile); err != nil {
		t.Fatal(err)
	}
	resolvedReal := resolvePath(realFile)
	if got := resolvePath(linkFile); got != resolvedReal {
		t.Fatalf("resolvePath(link) = %q, want %q", got, resolvedReal)
	}
}

/* -------------------------- document.go & search.go ----------------------- */

func TestDocumentLookupStoreAndUnmarshalNotices(t *testing.T) {
	t.Parallel()
	// lookupPath & storePath handle nested maps and non-object intermediate values.
	obj := map[string]any{"a": "scalar"}
	if _, ok := lookupPath(obj, []string{"a", "b"}); ok {
		t.Fatalf("scalar intermediate should return false")
	}
	if _, ok := lookupPath(obj, []string{"missing"}); ok {
		t.Fatalf("missing key should return false")
	}
	storePath(obj, []string{"a", "b", "c"}, 42)
	if got, ok := lookupPath(obj, []string{"a", "b", "c"}); !ok || got != 42 {
		t.Fatalf("lookupPath after storePath = (%v, %v)", got, ok)
	}

	// listUndeclaredKeys reports unknown top-level and nested keys in sorted order.
	undeclared := listUndeclaredKeys(NewAppDeclaration().manifest.Settings, map[string]any{
		"appearance": map[string]any{
			"bogus": 1,
		},
		"zzz": 2,
		"aaa": 3,
	})
	if !slices.Equal(undeclared, []string{"aaa", "appearance.bogus", "zzz"}) {
		t.Fatalf("undeclared = %v", undeclared)
	}

	// File.UnmarshalJSON records notices for non-object app, invalid plugin id, and non-object plugin.
	f := NewAppDeclaration().CreateDefaultFile()
	raw := `{"v":1,"app":123,"BAD ID":{},"valid.plugin":42,"ok.plugin":{"k":"v"}}`
	if err := json.Unmarshal([]byte(raw), &f); err != nil {
		t.Fatalf("UnmarshalJSON: %v", err)
	}
	if len(f.Header.Notices) != 3 {
		t.Fatalf("expected 3 notices, got %v", f.Header.Notices)
	}
	if f.Plugins["ok.plugin"]["k"] != "v" {
		t.Fatalf("ok.plugin = %+v", f.Plugins["ok.plugin"])
	}

	// WriteJSON round-trips version and plugins.
	written, err := f.WriteJSON()
	if err != nil || !strings.Contains(written, `"ok.plugin"`) {
		t.Fatalf("WriteJSON = (%q, %v)", written, err)
	}
}

func TestSearchMarshalUnmarshalResetAndLimits(t *testing.T) {
	t.Parallel()
	s := NewAppDeclaration().createSearch()
	s.Reranking = []any{map[string]any{"connection": "c1"}}
	s.Numbers["defaultLimit"] = 25
	s.Numbers["maxLimit"] = 100
	s.Numbers["rerankWindow"] = 40

	encoded, err := json.Marshal(&s)
	if err != nil {
		t.Fatalf("MarshalJSON: %v", err)
	}
	if !strings.Contains(string(encoded), `"reranking"`) || !strings.Contains(string(encoded), `"defaultLimit":25`) {
		t.Fatalf("encoded = %s", encoded)
	}

	var decoded Search
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("UnmarshalJSON: %v", err)
	}
	if len(decoded.Reranking) != 1 || decoded.Numbers["defaultLimit"] != 25 || decoded.Numbers["rerankWindow"] != 40 {
		t.Fatalf("decoded = %+v", decoded)
	}

	limits, stages := decoded.GetLimits()
	if limits.DefaultLimit != 25 || limits.MaxLimit != 100 || stages.RerankWindow != 40 {
		t.Fatalf("limits=(%+v), stages=(%+v)", limits, stages)
	}

	// reset clears reranking and restores numeric default.
	decoded.reset(keyReranking, 0)
	if decoded.Reranking != nil {
		t.Fatalf("reset reranking should nil slice, got %v", decoded.Reranking)
	}
	decoded.reset("search.defaultLimit", 7)
	if decoded.Numbers["defaultLimit"] != 7 {
		t.Fatalf("reset defaultLimit = %v, want 7", decoded.Numbers["defaultLimit"])
	}

	// Invalid JSON fails UnmarshalJSON.
	if err := decoded.UnmarshalJSON([]byte(`{"defaultLimit":"bad"}`)); err == nil {
		t.Fatalf("invalid number should fail UnmarshalJSON")
	}
}

// Two processes opening a fresh installation both find no file. The one that
// writes second must read what the first wrote and not write the defaults over it.
// The test holds the lock the first writer holds, so OpenAt has found no file
// and waits on the lock while the other process writes.
func TestOpenAtKeepsTheFileAnotherProcessWroteFirst(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "numen.json")
	release, err := lockFile(path + lockSuffix)
	if err != nil {
		t.Fatal(err)
	}
	target := NewAppDeclaration().CreateDefaultFile()
	opened := make(chan error, 1)
	locking := make(chan struct{})
	files := NewFiles()
	files.lock = func(path string) (func() error, error) {
		close(locking)
		return lockFile(path)
	}
	go func() { opened <- files.OpenAt(path, &target) }()
	<-locking

	written := "{\"md.numen.sample\": {\"written\": \"first\"}}\n"
	if err := os.WriteFile(path, []byte(written), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
	if err := <-opened; err != nil {
		t.Fatal(err)
	}

	if raw := readFileString(t, path); raw != written {
		t.Errorf("the file the other process wrote first was replaced with %d bytes of defaults", len(raw))
	}
	if got := target.Plugins["md.numen.sample"]["written"]; got != "first" {
		t.Errorf("OpenAt read %v from the file the other process wrote, want \"first\"", got)
	}
}

func readFileString(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
