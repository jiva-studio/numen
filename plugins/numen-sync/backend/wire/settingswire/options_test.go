package settingswire

import (
	"testing"
	"time"
)

func TestGetSessionOptions_DifferWhenOnDemandChanges(t *testing.T) {
	t.Parallel()
	on := GetSessionOptions(map[string]string{SettingOnDemand: "true"})
	off := GetSessionOptions(map[string]string{SettingOnDemand: "false"})

	if on == off {
		t.Error("options of both settings are equal, want the sync loops to restart on the change")
	}
	if GetSessionOptions(map[string]string{}) != on {
		t.Error("a missing setting differs from true, want on by default")
	}
}

func TestOptions_GetInterval_ReturnsWholeSecondsOfAtLeastOneOrTheDefault(t *testing.T) {
	t.Parallel()
	options := NewOptions(30, 60)
	if got := options.GetInterval(); got != 30*time.Second {
		t.Fatalf("interval before the settings = %v, want 30s", got)
	}
	for text, want := range map[string]time.Duration{
		"1": time.Second, "90": 90 * time.Second, "9223372036": 9223372036 * time.Second,
		"0": 30 * time.Second, "-3": 30 * time.Second, "not-a-number": 30 * time.Second, "9223372037": 30 * time.Second,
	} {
		options.Set(map[string]string{SettingInterval: text})
		if got := options.GetInterval(); got != want {
			t.Errorf("interval of %q = %v, want %v", text, got, want)
		}
	}
}

func TestOptions_GetRemovalDelay_ReturnsTheSettingOrItsOwnDefault(t *testing.T) {
	t.Parallel()
	options := NewOptions(30, 60)

	options.Set(map[string]string{SettingRemovalDelay: "0"})

	if got := options.GetRemovalDelay(); got != time.Minute {
		t.Errorf("removal delay = %v, want the default of 1m", got)
	}
	options.Set(map[string]string{SettingRemovalDelay: "90"})
	if got := options.GetRemovalDelay(); got != 90*time.Second {
		t.Errorf("removal delay = %v, want the 90s of the setting", got)
	}
}

func TestOptions_TextsAreEmptyUntilSetAndKeepTheLastSettings(t *testing.T) {
	t.Parallel()
	options := NewOptions(30, 60)
	if options.GetReceivedFolder() != "" || options.GetEpochRoot() != "" || options.IsOnDemand() {
		t.Fatal("options before the settings are not empty")
	}

	options.Set(map[string]string{SettingReceivedFolder: "/shared", SettingEpochRoot: "root"})
	options.Set(map[string]string{SettingReceivedFolder: "/other", SettingEpochRoot: "root2"})

	if got := options.GetReceivedFolder(); got != "/other" {
		t.Errorf("received folder = %q, want the last one", got)
	}
	if got := options.GetEpochRoot(); got != "root2" {
		t.Errorf("epoch root = %q, want the last one", got)
	}
	if !options.IsOnDemand() {
		t.Error("on demand is off with no setting, want on by default")
	}
	options.Set(map[string]string{SettingOnDemand: "false"})
	if options.IsOnDemand() {
		t.Error("on demand is on, want off with the setting")
	}
}
