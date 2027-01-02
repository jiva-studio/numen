package settings

import (
	"encoding/json"
	"errors"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/connection"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/logs"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

func TestStorePropagatesPathFailuresAcrossAllOperations(t *testing.T) {
	failure := errors.New("path unavailable")
	store := NewStore(NewFiles(), func() (string, error) { return "", failure }, nil, nil)
	_, checked := store.ReadChecked()
	_, unchecked := store.ReadUnchecked()
	_, values := store.ReadUncheckedValues()
	_, host := store.ReadHostSettings()
	_, providers := store.ReadProviderSettings()
	_, snapshot := store.ReadJSON()
	_, _, writeJSON := store.WriteJSON(nil)
	_, connections := store.ListConnectionIDs()
	for name, err := range map[string]error{
		"checked": checked, "unchecked": unchecked, "values": values, "host": host, "providers": providers,
		"snapshot": snapshot, "write JSON": writeJSON, "write": store.Write(nil), "connections": connections,
	} {
		if !errors.Is(err, failure) {
			t.Errorf("%s = %v, want the path error", name, err)
		}
	}
	if got := NewHistoryLimits(store, 0, nil).readStamp(); got != (fileStamp{}) {
		t.Errorf("unavailable path stamp = %+v", got)
	}
}

func TestStorePropagatesMalformedFileErrors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "numen.json")
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	store := NewStore(NewFiles(), func() (string, error) { return path, nil }, nil, nil)
	_, checked := store.ReadChecked()
	_, unchecked := store.ReadUnchecked()
	_, values := store.ReadUncheckedValues()
	_, host := store.ReadHostSettings()
	_, providers := store.ReadProviderSettings()
	_, snapshot := store.ReadJSON()
	_, _, writeJSON := store.WriteJSON(nil)
	_, connections := store.ListConnectionIDs()
	for name, err := range map[string]error{
		"checked": checked, "unchecked": unchecked, "values": values, "host": host, "providers": providers,
		"snapshot": snapshot, "write JSON": writeJSON, "write": store.Write(nil), "connections": connections,
	} {
		if _, ok := errors.AsType[*json.SyntaxError](err); !ok {
			t.Errorf("%s = %v, want a syntax error", name, err)
		}
	}
	if ReadCredentialsFile(path) != CredentialsFileUnset || ReadLaunchRules(path) != nil {
		t.Error("malformed settings supplied a credential choice or launch rule")
	}
	var reported error
	history := NewHistoryLimits(store, 0, func(err error) { reported = err })
	history.GetLimits()
	if _, ok := errors.AsType[*json.SyntaxError](reported); !ok {
		t.Errorf("history error = %v, want a syntax error", reported)
	}
}

func TestSnapshotRetainsVersionAfterReadFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "numen.json")
	files := NewFiles()
	store := NewStore(files, func() (string, error) { return path, nil }, nil, nil)
	if err := store.Write(nil); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	snapshot, err := store.ReadJSON()
	if err == nil || snapshot.Version == 0 || snapshot.Version != files.GetVersion() || snapshot.Content != "" {
		t.Errorf("snapshot = %+v, error = %v", snapshot, err)
	}
}

func TestMissingFileDoesNotCreateSettingsOnRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "numen.json")
	store := NewStore(NewFiles(), func() (string, error) { return path, nil }, nil, nil)
	if _, err := store.ReadCheckedFile(); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ReadUncheckedFile(); err != nil {
		t.Fatal(err)
	}
	if ReadCredentialsFile(path) != CredentialsFileUnset || ReadLaunchRules(path) != nil {
		t.Error("missing settings supplied a credential choice or launch rule")
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("file after reads = %v, want missing", err)
	}
	if got := NewHistoryLimits(store, 0, nil).readStamp(); got.isFound {
		t.Errorf("missing file stamp = %+v", got)
	}
}

func TestHistoryDistinguishesMissingAndUnstatableFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "numen.json")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	store := NewStore(NewFiles(), func() (string, error) { return filepath.Join(path, "child"), nil }, nil, nil)
	if got := NewHistoryLimits(store, 0, nil).readStamp(); !got.isFound {
		t.Errorf("unstatable path stamp = %+v", got)
	}
}

func TestConnectionRepositoryPropagatesReadAndPathErrors(t *testing.T) {
	failure := errors.New("settings unavailable")
	repo := NewConnectionRepository(NewFiles(), func() (string, error) { return "", failure }, func() (File, error) {
		return File{}, failure
	})
	if _, err := repo.ListConnections(); !errors.Is(err, failure) {
		t.Errorf("list = %v", err)
	}
	if err := repo.ChangeConnections(nil); !errors.Is(err, failure) {
		t.Errorf("change = %v", err)
	}
	if _, err := writeConnectionsJSON([]connection.Connection{{Fields: map[string]any{"value": math.NaN()}}}); err == nil {
		t.Error("nonfinite connection field was encoded")
	}
}

func TestConnectionDecodingContinuesAfterAMalformedEntry(t *testing.T) {
	var file File
	file.readConnections([]byte(`[{"id":"first"},17,{"id":"last"}]`))
	if len(file.Header.Notices) != 1 || len(file.Connections) != 2 || file.Connections[1].ID != "last" || file.Connections[0].Fields == nil {
		t.Errorf("connections = %+v, notices = %v", file.Connections, file.Header.Notices)
	}
	if got := newConnectionEntries([]connection.Connection{{ID: "first"}}); got[0].Fields == nil {
		t.Error("missing fields should encode as an object")
	}
	file.readConnections([]byte(`{}`))
	if len(file.Connections) != 0 || len(file.Header.Notices) != 2 {
		t.Errorf("connections = %+v, notices = %v", file.Connections, file.Header.Notices)
	}
	file.readConnections([]byte("null"))
	if file.Connections != nil || len(file.Header.Notices) != 2 {
		t.Errorf("null connections = %+v, notices = %v", file.Connections, file.Header.Notices)
	}
}

func TestConnectionChangesPreserveJSONErrorsAndSkipNoops(t *testing.T) {
	path := filepath.Join(t.TempDir(), "numen.json")
	files := NewFiles()
	unchanged := func(in []connection.Connection) ([]connection.Connection, error) { return in, nil }
	if err := files.ChangeConnections(path, unchanged); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("unchanged list created a file: %v", err)
	}
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok := errors.AsType[*json.SyntaxError](files.ChangeConnections(path, unchanged)); !ok {
		t.Error("the connection change lost the JSON syntax error")
	}
	if err := files.ChangeConnections(t.TempDir(), unchanged); err == nil {
		t.Error("a directory was accepted as a settings file")
	}
}

func TestSettingsKeepTypedValuesAndSkipNullOverrides(t *testing.T) {
	file := NewAppDeclaration().CreateDefaultFile()
	if err := json.Unmarshal([]byte(`{"app":{"appearance":{"mode":null},"history":{"days":7},"performance":{"profile":"eco"}}}`), &file); err != nil {
		t.Fatal(err)
	}
	if file.Appearance.Mode != "system" || file.GetHistoryLimits().Age != 7*24*time.Hour || file.Performance.Profile != "eco" {
		t.Errorf("settings = %+v", file)
	}
	if err := file.UnmarshalJSON([]byte("{")); err == nil {
		t.Error("malformed JSON was accepted")
	}
	if _, ok := decodeObject([]byte("17")); ok {
		t.Error("a number was accepted as an object")
	}
	if got := listUndeclaredKeys(manifest.Settings{{Key: "a.b.c"}}, map[string]any{"a": map[string]any{"b": map[string]any{"c": 1, "d": 2}}}); !slices.Equal(got, []string{"a.b.d"}) {
		t.Errorf("undeclared = %v", got)
	}
}

func TestSettingsSerializationReportsInvalidValues(t *testing.T) {
	file := NewAppDeclaration().CreateDefaultFile()
	file.Appearance.InterfaceScale = math.NaN()
	if _, err := file.MarshalJSON(); err == nil {
		t.Error("nonfinite scale was accepted")
	}
	if _, err := file.WriteJSON(); err == nil {
		t.Error("invalid appearance was serialized")
	}
	if got := NewValues(&file).GetOwner(settingsdomain.AppOwner); got != nil {
		t.Errorf("invalid app = %v, want nil", got)
	}
	file.Appearance.InterfaceScale = 1
	file.Plugins = map[string]map[string]any{"org.demo": {"invalid": math.Inf(1)}}
	if _, err := file.MarshalJSON(); err == nil {
		t.Error("nonfinite plugin value was accepted")
	}
	file.Plugins = nil
	file.Sections[historySection]["days"] = math.NaN()
	if _, err := file.MarshalJSON(); err == nil {
		t.Error("nonfinite history value was accepted")
	}
	file.Sections = nil
	file.Texts[keyLaunchRules] = "{"
	if _, err := file.MarshalJSON(); err == nil {
		t.Error("malformed launch rules were accepted")
	}
}

func TestSettingsCodecPropagatesEncodingAndDecodingErrors(t *testing.T) {
	codec := JSONCodec{}
	if _, err := codec.Encode(math.Inf(1)); err == nil {
		t.Error("nonfinite number was encoded")
	}
	if _, err := codec.Decode("{"); err == nil {
		t.Error("malformed JSON was decoded")
	}
}

func TestValueLookupRequiresAnOwnerAndAKey(t *testing.T) {
	file := NewAppDeclaration().CreateDefaultFile()
	file.Plugins = map[string]map[string]any{"org.demo": {"option": nil, "enabled": false}}
	values := NewValues(&file)
	for _, path := range [][]string{nil, {"org.demo"}, {"org.demo", "option"}, {"org.demo", "missing"}} {
		if got, ok := values.GetValue(path...); ok || got != nil {
			t.Errorf("lookup %v = %v, %t", path, got, ok)
		}
	}
	if got, ok := values.GetValue("org.demo", "enabled"); !ok || got != false {
		t.Errorf("false setting = %v, %t", got, ok)
	}
	if _, ok := values.GetValue(settingsdomain.AppOwner, "unknown"); ok {
		t.Error("an unknown setting had a default")
	}
	if got, err := values.GetConnectionsJSON(); got != "" || err != nil {
		t.Errorf("empty connections = %q, %v", got, err)
	}
}

func TestSettingsNoticesIdentifyTheInvalidFieldAndRow(t *testing.T) {
	for cause, want := range map[error]string{
		settingsdomain.ErrExpectedString:            "settings.valueIgnored.expectedString",
		settingsdomain.ErrExpectedStrings:           "settings.valueIgnored.expectedStrings",
		&settingsdomain.OptionError{Value: "other"}: "settings.valueIgnored.notAnOption",
	} {
		var file File
		file.addValueNotice("key", cause)
		if got := file.Header.Notices; len(got) != 1 || got[0].Text != want {
			t.Errorf("notice for %v = %+v, want %s", cause, got, want)
		}
	}
	var file File
	file.addRowNotice("key", settingsdomain.RowIssue{Index: 3, Reason: &settingsdomain.RangeError{Max: "2"}})
	if got := file.Header.Notices; len(got) != 1 || got[0].Text != "settings.rowIgnored.tooMany" || got[0].Params["max"] != "2" {
		t.Errorf("row notice = %+v", got)
	}
}

func TestSettingsDefaultsAndRegistryFallbacks(t *testing.T) {
	var file *File
	if file.LogLevel() != logs.DefaultLevel {
		t.Error("a nil file should use the default log level")
	}
	declared := NewAppDeclaration()
	if err := declared.CheckAppearance(Appearance{InterfaceScale: -1, TextScale: 1}); err == nil {
		t.Error("negative interface scale was accepted")
	}
	if declared.getNumber("missing") != 0 || declared.getBool("missing") {
		t.Error("unknown settings should have zero defaults")
	}
	registry := BuildProviderRegistry(nil)
	if options, ok := registry("any"); ok || options != nil {
		t.Errorf("unknown registry = %v, %t", options, ok)
	}
	fallback := RegistryOptions(func(string) (manifest.SettingOptions, bool) {
		return manifest.SettingOptions{{Value: "fallback"}}, true
	})
	if options, ok := registry.AddFallback(fallback)("unknown"); !ok || len(options) != 1 || options[0].Value != "fallback" {
		t.Errorf("fallback = %v, %t", options, ok)
	}
}

func TestConditionalSettingsDoNotOverrideValidValues(t *testing.T) {
	config := BuildWhenConfig([]plugin.Setting{
		{Key: "editor", ValueJSON: "false"},
		{Key: "editor.enabled", ValueJSON: "true"},
		{Key: "editor.lines", ValueJSON: "3"},
		{Key: "editor.invalid", ValueJSON: "{"},
		{Key: "editor.default", DefaultJSON: "4"},
		{Key: "editor.empty"},
	}, nil)
	if value, ok := lookupPath(config, []string{"app", "editor", "enabled"}); !ok || value != true {
		t.Errorf("enabled = %v, %t", value, ok)
	}
	if value, ok := lookupPath(config, []string{"app", "editor", "lines"}); !ok || value != float64(3) {
		t.Errorf("lines = %v, %t", value, ok)
	}
	if value, ok := lookupPath(config, []string{"app", "editor", "default"}); !ok || value != float64(4) {
		t.Errorf("default = %v, %t", value, ok)
	}
	for _, key := range []string{"invalid", "empty"} {
		if _, ok := lookupPath(config, []string{"app", "editor", key}); ok {
			t.Errorf("unexpected setting %s", key)
		}
	}
}

func TestLockFailuresPreserveBothCauses(t *testing.T) {
	failure, releaseFailure := errors.New("work failed"), errors.New("release failed")
	err := withLock(func(string) (func() error, error) {
		return func() error { return releaseFailure }, nil
	}, "settings", func() error { return failure })
	if !errors.Is(err, failure) || !errors.Is(err, releaseFailure) {
		t.Errorf("lock error = %v, want both causes", err)
	}
	err = withLock(func(string) (func() error, error) {
		return nil, failure
	}, "settings", func() error {
		t.Fatal("work ran without a lock")
		return nil
	})
	if !errors.Is(err, failure) {
		t.Errorf("acquisition = %v", err)
	}
}

func TestSettingPatchesPreserveLayoutAndRejectBadPaths(t *testing.T) {
	for _, setting := range []Setting{{}, {At: []string{"app"}, Written: math.NaN()}} {
		if _, err := applySetting([]byte("{}"), setting); err == nil {
			t.Errorf("invalid setting = %+v", setting)
		}
	}
	raw := []byte("{\n  \"app\": {\n    \"first\": true\n  }\n}")
	patched, err := applySetting(raw, Setting{At: []string{"app", "second", "value"}, Written: 42})
	if err != nil || !strings.Contains(string(patched), "\n    \"second\": {\n      \"value\": 42\n    }") {
		t.Errorf("patched = %q, %v", patched, err)
	}
	for _, input := range []string{"", "[]", "{", `{"a":`, `{"a":1,"a":2}`} {
		if _, err := parseObjectShape([]byte(input)); err == nil {
			t.Errorf("invalid shape %q accepted", input)
		}
	}
	if _, err := applySetting([]byte(`{"app":false}`), Setting{At: []string{"app", "enabled"}, Written: true}); !errors.Is(err, errNotASection) {
		t.Errorf("nested scalar = %v", err)
	}
	if _, err := parseObjectShape([]byte(`{"a":1,"a":2}`)); !errors.Is(err, errRepeated) {
		t.Errorf("duplicate key = %v", err)
	}
}
