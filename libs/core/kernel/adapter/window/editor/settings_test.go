package editor_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

func getSetting(t *testing.T, f *going, pos ...string) any {
	t.Helper()
	response, err := f.configuring.GetSettings(t.Context(), connect.NewRequest(&v1.GetSettingsRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	var target any
	if err := json.Unmarshal([]byte(response.Msg.GetSettingsJson()), &target); err != nil {
		t.Fatalf("the settings read out as %q: %v", response.Msg.GetSettingsJson(), err)
	}
	for _, step := range pos {
		section, is := target.(map[string]any)
		if !is {
			t.Fatalf("%s is not a section of the settings", strings.Join(pos, "."))
		}
		target = section[step]
	}
	return target
}

// The settings read out hold what the file leaves out, so the window draws what
// this installation is doing.
func TestTheSettingsReadOutStandOnTheDefaults(t *testing.T) {
	t.Parallel()
	f := opening(t, nil, nil, true)

	response, err := f.configuring.GetSettings(t.Context(), connect.NewRequest(&v1.GetSettingsRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if response.Msg.GetPath() == "" {
		t.Error("the settings stand nowhere")
	}

	var target map[string]any
	if err := json.Unmarshal([]byte(response.Msg.GetSettingsJson()), &target); err != nil {
		t.Fatalf("the settings read out as %q: %v", response.Msg.GetSettingsJson(), err)
	}
	if _, exists := target["app"]; !exists {
		t.Errorf("the settings read out as %v", target)
	}
}

// A written setting is returned by the next read.
func TestWriteSettings_NextGetSettingsReturnsSaved(t *testing.T) {
	t.Parallel()
	f := opening(t, nil, nil, true)

	_, err := f.configuring.WriteSettings(t.Context(), connect.NewRequest(&v1.WriteSettingsRequest{
		Settings: []*v1.Setting{
			{KeyPath: []string{"app", "appearance", "mode"}, Value: `"dark"`},
		},
	}))
	if err != nil {
		t.Fatal(err)
	}

	response, err := f.configuring.GetSettings(t.Context(), connect.NewRequest(&v1.GetSettingsRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(response.Msg.GetSettingsJson(), `"mode":"dark"`) {
		t.Errorf("the settings read out as %s", response.Msg.GetSettingsJson())
	}
}

// A value the settings could not be read out of again is the client's to
// correct, and nothing is written.
func TestAValueTheSettingsCannotHoldIsRefused(t *testing.T) {
	t.Parallel()
	for _, one := range []struct {
		what   string
		posVal []string
		value  string
	}{
		{"is not JSON at all", []string{"app", "appearance", "mode"}, `dark`},
		{"is of the wrong shape", []string{"app", "appearance", "mode"}, `7`},
		{"is past what the setting goes to", []string{"app", "appearance", "textScale"}, `5`},
	} {
		t.Run(one.what, func(t *testing.T) {
			f := opening(t, nil, nil, true)
			was, err := f.configuring.GetSettings(t.Context(), connect.NewRequest(&v1.GetSettingsRequest{}))
			if err != nil {
				t.Fatal(err)
			}

			_, err = f.configuring.WriteSettings(
				t.Context(),
				connect.NewRequest(&v1.WriteSettingsRequest{
					Settings: []*v1.Setting{{KeyPath: one.posVal, Value: one.value}},
				}),
			)
			if connect.CodeOf(err) != connect.CodeInvalidArgument {
				t.Fatalf("the value was taken as %v", err)
			}

			// The settings still read, and read as they did.
			now, err := f.configuring.GetSettings(t.Context(), connect.NewRequest(&v1.GetSettingsRequest{}))
			if err != nil {
				t.Fatal(err)
			}
			if now.Msg.GetSettingsJson() != was.Msg.GetSettingsJson() {
				t.Errorf("the settings read out as %s", now.Msg.GetSettingsJson())
			}
		})
	}
}

// Settings are written together or not at all, so one the settings cannot hold
// leaves the ones beside it where they were.
func TestSettingsSavedTogetherLeaveTheFileAloneWhereOneIsRefused(t *testing.T) {
	t.Parallel()
	f := opening(t, nil, nil, true)

	_, err := f.configuring.WriteSettings(t.Context(), connect.NewRequest(&v1.WriteSettingsRequest{
		Settings: []*v1.Setting{
			{KeyPath: []string{"app", "appearance", "mode"}, Value: `"dark"`},
			{KeyPath: []string{"app", "appearance", "textScale"}, Value: `5`},
		},
	}))
	if connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("the settings were taken as %v", err)
	}

	response, err := f.configuring.GetSettings(t.Context(), connect.NewRequest(&v1.GetSettingsRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(response.Msg.GetSettingsJson(), `"mode":"dark"`) {
		t.Errorf("the settings read out as %s", response.Msg.GetSettingsJson())
	}
}

func isSyncing(t *testing.T, f *going) bool {
	t.Helper()
	target, is := getSetting(t, f, "app", "naming", "syncTitleAndFilename").(bool)
	if !is {
		t.Fatal("the setting is not written as a switch")
	}
	return target
}

func writeSetting(t *testing.T, f *going, value string, path ...string) error {
	t.Helper()
	_, err := f.configuring.WriteSettings(t.Context(), connect.NewRequest(&v1.WriteSettingsRequest{
		Settings: []*v1.Setting{{KeyPath: path, Value: value}},
	}))
	return err
}

// GetSettings returns a value WriteSettings stored, without a restart.
func TestGetSettingsReturnsTheNewValueAfterWriteSettings(t *testing.T) {
	t.Parallel()
	f := opening(t, nil, nil, true)

	if !isSyncing(t, f) {
		t.Fatal("an installation nobody has configured keeps the names apart")
	}
	if err := writeSetting(t, f, "false", "app", "naming", "syncTitleAndFilename"); err != nil {
		t.Fatal(err)
	}
	if isSyncing(t, f) {
		t.Error("the setting was written and the names still sync")
	}
}

// A number the setting does not accept is not written, and the settings are left
// as they are.
func TestWriteSettingsRejectsANumberOutOfBounds(t *testing.T) {
	t.Parallel()
	f := opening(t, nil, nil, true)

	if err := writeSetting(t, f, "20", "app", "appearance", "textScale"); err == nil {
		t.Fatal("a text scale of twenty was written")
	}
	if got := getSetting(t, f, "app", "appearance", "textScale"); got != float64(1) {
		t.Errorf("the text scale is %v", got)
	}
}

// A written setting is stored at its path in the file, and every other byte of
// the file keeps its original formatting.
func TestWriteSettingsKeepsTheRestOfTheFile(t *testing.T) {
	t.Parallel()
	f := opening(t, nil, nil, true)
	path := filepath.Join(filepath.Dir(f.settings), "numen.json")
	if err := os.WriteFile(path, []byte("{\n  \"app\": {\"appearance\": {\"textScale\": 1.5}}\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := writeSetting(t, f, "false", "app", "naming", "syncTitleAndFilename"); err != nil {
		t.Fatal(err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"textScale": 1.5`) {
		t.Errorf("what the person typed was rewritten:\n%s", raw)
	}
	if !strings.Contains(string(raw), `"syncTitleAndFilename": false`) {
		t.Errorf("the setting is not in the file:\n%s", raw)
	}
}
