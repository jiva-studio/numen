package editor_test

import (
	"encoding/json"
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

func writeSetting(t *testing.T, f *going, value string, path ...string) error {
	t.Helper()
	_, err := f.configuring.WriteSettings(t.Context(), connect.NewRequest(&v1.WriteSettingsRequest{
		Settings: []*v1.Setting{{KeyPath: path, Value: value}},
	}))
	return err
}
