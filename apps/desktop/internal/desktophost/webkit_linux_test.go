//go:build linux

package desktophost

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/container"
)

func runWithSettings(t *testing.T, content string, external *string) (string, bool) {
	t.Helper()
	config := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", config)
	if content != "" {
		dir := filepath.Join(config, "numen")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "numen.json"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv(dmabufEnv, "")
	if external == nil {
		if err := os.Unsetenv(dmabufEnv); err != nil {
			t.Fatal(err)
		}
	} else {
		t.Setenv(dmabufEnv, *external)
	}
	ApplyWebviewEnvironment(container.Config{}, "numen")
	return os.LookupEnv(dmabufEnv)
}

func TestTheDmabufRendererIsLeftAloneWhenNothingIsSet(t *testing.T) {
	if _, isSet := runWithSettings(t, "", nil); isSet {
		t.Error("the variable is set though no setting asks for it")
	}
}

func TestTheDmabufRendererIsLeftAloneWhenTheFileNamesOtherSettingsOnly(t *testing.T) {
	if _, isSet := runWithSettings(t, `{"v":1,"app":{"performance":{"profile":"high"}}}`, nil); isSet {
		t.Error("the variable is set though the file does not name the setting")
	}
}

func TestTheDmabufRendererIsDisabledWhenTheFileTurnsTheSettingOn(t *testing.T) {
	got, isSet := runWithSettings(t, `{"v":1,"app":{"performance":{"disableDmabufRenderer":true}}}`, nil)
	if !isSet || got != "1" {
		t.Errorf("the variable is %q (set: %v), want 1", got, isSet)
	}
}

func TestTheDmabufRendererIsLeftAloneWhenTheFileTurnsTheSettingOff(t *testing.T) {
	if _, isSet := runWithSettings(t, `{"v":1,"app":{"performance":{"disableDmabufRenderer":false}}}`, nil); isSet {
		t.Error("the variable is set though the setting is off")
	}
}

func TestTheDmabufRendererIsLeftAloneWhenTheFileIsGarbage(t *testing.T) {
	if _, isSet := runWithSettings(t, `{"app": [`, nil); isSet {
		t.Error("the variable is set though the file cannot be read")
	}
}

func TestAVariableThatIsAlreadySetWinsOverTheSetting(t *testing.T) {
	external := "0"
	got, _ := runWithSettings(t, `{"v":1,"app":{"performance":{"disableDmabufRenderer":true}}}`, &external)
	if got != "0" {
		t.Errorf("the variable is %q, want the 0 already set", got)
	}
}

func TestTheSettingOffKeepsTheValueALaunchRuleSet(t *testing.T) {
	byRule := "1"
	got, isSet := runWithSettings(t, `{"v":1,"app":{"performance":{"disableDmabufRenderer":false}}}`, &byRule)
	if !isSet || got != "1" {
		t.Errorf("the variable is %q (set: %v), want the 1 the launch rule set", got, isSet)
	}
}

func TestReadingTheSettingWritesNoFile(t *testing.T) {
	runWithSettings(t, "", nil)
	if _, err := os.Stat(filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "numen", "numen.json")); err == nil {
		t.Error("the early read created the settings file")
	}
}

func runWithRegistry(t *testing.T, content string) (string, bool) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv(dmabufEnv, "")
	if err := os.Unsetenv(dmabufEnv); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if content != "" {
		if err := os.WriteFile(filepath.Join(dir, "numen.json"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ApplyWebviewEnvironment(container.Config{Paths: container.Paths{RegistryPath: filepath.Join(dir, "registry.json")}}, "numen")
	return os.LookupEnv(dmabufEnv)
}

func TestDmabufUnsetForRegistrySettingFalse(t *testing.T) {
	if _, isSet := runWithRegistry(t, `{"v":1,"app":{"performance":{"disableDmabufRenderer":false}}}`); isSet {
		t.Error("the variable is set though the file beside the registry turns the setting off")
	}
}

func TestRegistrySettingTrueSetsDmabufVariable(t *testing.T) {
	got, isSet := runWithRegistry(t, `{"v":1,"app":{"performance":{"disableDmabufRenderer":true}}}`)
	if !isSet || got != "1" {
		t.Errorf("the variable is %q (set: %v), want 1", got, isSet)
	}
}

func TestRegistryWithoutFileLeavesDmabufVariableUnset(t *testing.T) {
	if _, isSet := runWithRegistry(t, ""); isSet {
		t.Error("the variable is set though there is no settings file")
	}
}
