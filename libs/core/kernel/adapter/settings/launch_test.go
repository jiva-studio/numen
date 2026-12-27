package settings_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
)

func TestLaunchRulesAreReadFromTheFileAsJSON(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "numen.json")
	body := `{"v":1,"app":{"launch":{"rules":[{"id":"ubuntu-unprivileged-userns","enabled":false}]}}}`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	want := `[{"enabled":false,"id":"ubuntu-unprivileged-userns"}]`
	if got := string(settings.ReadLaunchRules(path)); got != want {
		t.Fatalf("read %s, want %s", got, want)
	}
}

func TestReadLaunchRulesWithoutRules(t *testing.T) {
	t.Parallel()
	missing := filepath.Join(t.TempDir(), "numen.json")
	without := filepath.Join(t.TempDir(), "numen.json")
	wrong := filepath.Join(t.TempDir(), "numen.json")
	if err := os.WriteFile(without, []byte(`{"v":1,"app":{"logging":{"level":"debug"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(wrong, []byte(`{"v":1,"app":{"launch":{"rules":{"id":"a"}}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, path := range map[string]string{"missing file": missing, "no rules": without, "not a list": wrong} {
		if got := settings.ReadLaunchRules(path); got != nil {
			t.Errorf("%s: read %s", name, got)
		}
	}
}

func TestLaunchRulesAfterWriteOfAnotherSetting(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "numen.json")
	body := `{"v":1,"app":{"launch":{"rules":[{"id":"a","set":{"A":"1"}}]}}}`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := settings.WriteCredentialsFile(path, settings.CredentialsFilePlaintext); err != nil {
		t.Fatal(err)
	}
	want := `[{"id":"a","set":{"A":"1"}}]`
	if got := string(settings.ReadLaunchRules(path)); got != want {
		t.Fatalf("read %s after a write of another setting, want %s", got, want)
	}
}
