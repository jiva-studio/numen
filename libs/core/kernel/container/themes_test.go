package container

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/theme"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

func TestAnAppearanceChosenInTheWindowIsSavedToTheSettingsFile(t *testing.T) {
	t.Parallel()
	cfg := openThemesConfig(t, "desktop.notes", t.TempDir())
	const ownKey = `"key":"sk-the-persons-own"`
	if err := os.WriteFile(cfg.Paths.SettingsPath, []byte(
		`{"indexing":{"embedding":{"indexing":{"service":{`+ownKey+`}}}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	service, err := cfg.Themes(nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg.Paths.ThemesPath, "nord.css"), []byte(":root{--numen-surface:#2e3440}"), 0o644); err != nil {
		t.Fatal(err)
	}

	scale := 1.5
	written, err := service.WriteAppearance(t.Context(), connect.NewRequest(&v1.WriteAppearanceRequest{
		Name: "mine:nord", Mode: v1.Mode_MODE_DARK, InterfaceScale: &scale,
	}))
	if err != nil || written.Msg.GetError() != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		t.Fatalf("written: %v %v", written, err)
	}

	stored, err := cfg.Settings()
	if err != nil {
		t.Fatal(err)
	}
	want := settings.Appearance{Theme: "mine:nord", Mode: theme.SchemeDark, InterfaceScale: 1.5, TextScale: 1, TabsPosition: "top"}
	if stored.Appearance != want {
		t.Errorf("the settings file has %+v, want %+v", stored.Appearance, want)
	}
	raw, err := os.ReadFile(cfg.Paths.SettingsPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.ReplaceAll(string(raw), " ", ""), ownKey) {
		t.Errorf("the key of the user is missing from %s", raw)
	}
	listed, err := service.ListThemes(t.Context(), connect.NewRequest(&v1.ListThemesRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	answer := listed.Msg
	if answer.GetAppliedTheme() != "mine:nord" || answer.GetMode() != v1.Mode_MODE_DARK || answer.GetInterfaceScale() != 1.5 || answer.GetTextScale() != 1 {
		t.Errorf("the window lists %q, %v, %v and %v", answer.GetAppliedTheme(), answer.GetMode(), answer.GetInterfaceScale(), answer.GetTextScale())
	}
}
