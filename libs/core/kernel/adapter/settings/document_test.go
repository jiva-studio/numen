package settings_test

import (
	"math"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
)

func TestSyncTitleAndFilename_IsOnUnlessTheFileTurnsItOff(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		body       string
		shouldSync bool
	}{
		"no file":         {shouldSync: true},
		"no section":      {body: `{"app":{"appearance":{"textScale":1.5}}}`, shouldSync: true},
		"empty section":   {body: `{"app":{"naming":{}}}`, shouldSync: true},
		"the value true":  {body: `{"app":{"naming":{"syncTitleAndFilename":true}}}`, shouldSync: true},
		"the value null":  {body: `{"app":{"naming":{"syncTitleAndFilename":null}}}`, shouldSync: true},
		"the value false": {body: `{"app":{"naming":{"syncTitleAndFilename":false}}}`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "numen.json")
			if c.body != "" {
				path = write(t, c.body)
			}
			cfg, err := openAt(path)
			if err != nil {
				t.Fatal(err)
			}
			if cfg.Sync() != c.shouldSync {
				t.Errorf("the sync of title and filename is %v, want %v", cfg.Sync(), c.shouldSync)
			}
		})
	}
}

func TestWriteJSON_ReturnsNoContentForAScaleThatIsNoNumber(t *testing.T) {
	t.Parallel()
	target := newDocument()
	target.Appearance.InterfaceScale = math.NaN()

	content, err := target.WriteJSON()
	if err == nil {
		t.Fatal("no error")
	}
	if content != "" {
		t.Errorf("wrote %q", content)
	}
}

func TestAddNotice_KeepsTheEarlierNotices(t *testing.T) {
	t.Parallel()
	var target settings.File
	target.AddNotice("first", nil, nil)
	target.AddNotice("second", map[string]string{"path": "app"}, nil)
	want := []settingsdomain.Notice{{Text: "first"}, {Text: "second", Params: map[string]string{"path": "app"}}}
	if !reflect.DeepEqual(target.Header.Notices, want) {
		t.Errorf("the notices are %v", target.Header.Notices)
	}
}
