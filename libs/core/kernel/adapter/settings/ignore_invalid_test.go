package settings_test

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/locales"
)

func listNoticeTexts(notices []settingsdomain.Notice) []string {
	texts := make([]string, 0, len(notices))
	for _, notice := range notices {
		texts = append(texts, locales.GetEnglishText(notice.Text, notice.Params))
	}
	return texts
}

func hasNotice(notices []settingsdomain.Notice, words ...string) bool {
	for _, notice := range listNoticeTexts(notices) {
		found := true
		for _, word := range words {
			found = found && strings.Contains(notice, word)
		}
		if found {
			return true
		}
	}
	return false
}

func TestInvalidValue_IsIgnoredWithNoticeAndKeepsValidValues(t *testing.T) {
	t.Parallel()
	const speech = "md.numen.sample.speech"
	// A nil value in force is a value that is not there.
	for body, one := range map[string]struct {
		notice  string
		inForce map[string]any
	}{
		`{"app":{"appearance":{"textScale":9,"mode":"dark"}}}`: {
			`"app.appearance.textScale": 9 is out of range 0.8..1.75; the value is ignored`,
			map[string]any{"app/appearance/textScale": 1.0, "app/appearance/mode": "dark"},
		},
		`{"app":{"appearance":{"textScale":"big"}}}`: {
			`"app.appearance.textScale": wrong type: expected a number; the value is ignored`,
			map[string]any{"app/appearance/textScale": 1.0},
		},
		`{"app":{"history":{"days":-1,"maxNoteSize":4}}}`: {
			`"app.history.days": -1 is out of range 0..3650; the value is ignored`,
			map[string]any{"app/history/days": 0.0, "app/history/maxNoteSize": 4.0},
		},
		`{"app":{"naming":{"syncTitleAndFilename":"yes"}}}`: {
			`"app.naming.syncTitleAndFilename": wrong type: expected true or false; the value is ignored`,
			map[string]any{"app/naming/syncTitleAndFilename": true},
		},
		`{"app":{"appearance":{"tint":"warm","mode":"dark"}}}`: {
			`"app.appearance.tint": no such setting; the value is ignored`,
			map[string]any{"app/appearance/tint": nil, "app/appearance/mode": "dark"},
		},
		`{"app":{"appearance":{"theme":"mine:absent"}}}`: {
			`"app.appearance.theme": "mine:absent" is not one of the options listed in themes; the default preset:numen applies`,
			map[string]any{"app/appearance/theme": "preset:numen"},
		},
		`{"app":{"ai":{"default":{"agent":"a"}}}}`: {`"app.ai": no such setting; the value is ignored`, nil},
		`{"app":3}`: {`app is not a JSON object; its settings are ignored`, nil},
		`{"importing":{"ffmpeg":{"command":[]}}}`: {`importing is not a valid plugin id; its settings are ignored`, nil},
		`{"md.numen.sample.speech":3}`:            {`md.numen.sample.speech is not a JSON object; its settings are ignored`, nil},
		`{"md.numen.ghost":{"model":"small"}}`: {
			`no installed plugin md.numen.ghost; its settings are ignored`,
			map[string]any{"md.numen.ghost/model": nil},
		},
		`{"md.numen.sample.speech":{"mistyped":1,"model":"small"}}`: {
			`"md.numen.sample.speech.mistyped": no such setting; the value is ignored`,
			map[string]any{speech + "/mistyped": nil, speech + "/model": "small"},
		},
		`{"md.numen.sample.speech":{"maxTokens":"many","model":"small"}}`: {
			`"md.numen.sample.speech.maxTokens": wrong type: expected a number; the value is ignored`,
			map[string]any{speech + "/maxTokens": nil, speech + "/model": "small"},
		},
		`{"md.numen.sample.speech":{"enabled":"yes","model":"small"}}`: {
			`"md.numen.sample.speech.enabled": wrong type: expected true or false; the value is ignored`,
			map[string]any{speech + "/enabled": nil, speech + "/model": "small"},
		},
		`{"md.numen.sample.speech":{"model":"huge"}}`: {
			`"md.numen.sample.speech.model": "huge" is not one of the options; the value is ignored`,
			map[string]any{speech + "/model": nil},
		},
		`{"md.numen.sample.speech":{"discover":{"model":true}}}`: {
			`"md.numen.sample.speech.discover": model: no such setting that discovers connections; the value is ignored`,
			map[string]any{speech + "/discover": nil},
		},
		`{"md.numen.sample.speech":{"temperature":5}}`: {
			`"md.numen.sample.speech.temperature": 5 is out of range 0..2; the value is ignored`,
			map[string]any{speech + "/temperature": nil},
		},
	} {
		cfg, err := openAt(write(t, body))
		if err != nil {
			t.Fatalf("%s: the file was refused: %v", body, err)
		}
		settings.NewCheck(declaredSettings, installedThemes).DropInvalid(&cfg)
		if got, want := listNoticeTexts(cfg.Header.Notices), []string{"numen.json: " + one.notice}; !slices.Equal(got, want) {
			t.Errorf("%s: the notices are %q, want %q", body, got, want)
		}
		for path, want := range one.inForce {
			got, found := settings.NewValues(&cfg).GetValue(strings.Split(path, "/")...)
			if found != (want != nil) || got != want {
				t.Errorf("%s: %s in force is %v (found %v), want %v", body, path, got, found, want)
			}
		}
	}
}

func TestAFileWithInvalidValuesIsNotRewrittenBecauseOfThem(t *testing.T) {
	t.Parallel()
	const body = `{"app":{"appearance":{"textScale":9,"tint":"warm"}},"md.numen.ghost":{"x":1}}`
	path := write(t, body)
	cfg, err := openAt(path)
	if err != nil {
		t.Fatalf("the file was refused: %v", err)
	}
	settings.NewCheck(declaredSettings, installedThemes).DropInvalid(&cfg)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != body {
		t.Errorf("the file is now:\n%s", raw)
	}
}

func TestAValidFileProducesNoNotice(t *testing.T) {
	t.Parallel()
	cfg, err := openAt(write(t, `{"v":1,"app":{"appearance":{"textScale":1.5,"mode":"dark"}},"md.numen.sample.speech":{"model":"small"}}`))
	if err != nil {
		t.Fatal(err)
	}
	settings.NewCheck(declaredSettings, installedThemes).DropInvalid(&cfg)
	if len(cfg.Header.Notices) != 0 {
		t.Errorf("the notices are %q", cfg.Header.Notices)
	}
}

func TestAnEditorValueOutsideItsBoundsIsReadAndIgnoredWithANoticeThatNamesTheBound(t *testing.T) {
	t.Parallel()
	for _, body := range []string{
		`{"app":{"editor":{"fontSize":33}}}`,
		`{"app":{"editor":{"fontSize":9}}}`,
		`{"app":{"editor":{"lineHeight":1.1}}}`,
		`{"app":{"editor":{"lineHeight":2.5}}}`,
	} {
		cfg, err := openAt(write(t, body))
		if err != nil {
			t.Fatalf("%s: the file was refused: %v", body, err)
		}
		if len(cfg.Header.Notices) != 1 || hasNotice(cfg.Header.Notices, "no such setting") || !hasNotice(cfg.Header.Notices, "editor.") {
			t.Errorf("%s: the notices are %q, want one about the value out of range", body, cfg.Header.Notices)
		}
	}
}

func TestTheDefaultOfAnEditorSettingStaysInForceWhenItsValueIsIgnored(t *testing.T) {
	t.Parallel()
	cfg, err := openAt(write(t, `{"app":{"editor":{"fontSize":99,"lineHeight":"tall","softWrap":"yes","lineNumbers":1,"fontFamily":false}}}`))
	if err != nil {
		t.Fatalf("the file was refused: %v", err)
	}
	settings.NewCheck(declaredSettings, installedThemes).DropInvalid(&cfg)
	for key, want := range map[string]any{
		"fontSize":    14.0,
		"lineHeight":  1.6,
		"softWrap":    true,
		"lineNumbers": false,
		"fontFamily":  "",
	} {
		if got, _ := settings.NewValues(&cfg).GetValue("app", "editor", key); got != want {
			t.Errorf("editor.%s in force is %#v, want the default %#v", key, got, want)
		}
	}
	for _, key := range []string{"fontSize", "lineHeight", "softWrap", "lineNumbers", "fontFamily"} {
		if !hasNotice(cfg.Header.Notices, "editor."+key) || hasNotice(cfg.Header.Notices, "editor."+key, "no such setting") {
			t.Errorf("editor.%s has no notice about its value: %q", key, cfg.Header.Notices)
		}
	}
}

func TestAValidFileOfTheEditorGroupProducesNoNotice(t *testing.T) {
	t.Parallel()
	cfg, err := openAt(write(t, `{"v":1,"app":{"editor":{"fontSize":20,"fontFamily":"serif","lineHeight":1.8,"lineNumbers":true,"softWrap":false}}}`))
	if err != nil {
		t.Fatal(err)
	}
	settings.NewCheck(declaredSettings, installedThemes).DropInvalid(&cfg)
	if len(cfg.Header.Notices) != 0 {
		t.Errorf("the notices are %q", cfg.Header.Notices)
	}
}
