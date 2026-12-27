package container

import (
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

func findPluginManifest(t *testing.T, id string) manifest.Manifest {
	t.Helper()
	for _, one := range getPluginManifests(t) {
		if one.ID == id {
			return one.Manifest
		}
	}
	t.Fatalf("plugin %s not found", id)
	return manifest.Manifest{}
}

func listFilesEvents(m manifest.Manifest) []manifest.ActivationEvent {
	var events []manifest.ActivationEvent
	for _, declared := range m.ActivationEvents {
		if declared.Event == manifest.ActivationEventFilesChanged || strings.HasPrefix(declared.Event, manifest.ActivationEventFilesChanged+":") {
			events = append(events, declared)
		}
	}
	return events
}

func TestPluginsThatWorkOnTheirOwnWakeOnFilesOnlyWhileTheirSwitchIsOn(t *testing.T) {
	t.Parallel()
	for id, key := range map[string]string{
		"md.numen.engines.ocr":           "recognizeAutomatically",
		"md.numen.engines.transcription": "transcribeAutomatically",
		"md.numen.tools.media.importer":  "downloadCaptionsAutomatically",
	} {
		m := findPluginManifest(t, id)
		index := slices.IndexFunc(m.Settings, func(one manifest.Setting) bool { return one.Key == key })
		if index < 0 {
			t.Errorf("%s declares no setting %s", id, key)
			continue
		}
		if switchSetting := m.Settings[index]; switchSetting.Type != "boolean" || switchSetting.Default != false {
			t.Errorf("%s setting %s is %s with default %v, want boolean with default false", id, key, switchSetting.Type, switchSetting.Default)
		}
		events := listFilesEvents(m)
		if len(events) == 0 {
			t.Errorf("%s declares no files event", id)
		}
		want := "config." + id + "." + key + " == true"
		for _, declared := range events {
			if declared.When != want {
				t.Errorf("%s wakes on %s when %q, want %q", id, declared.Event, declared.When, want)
			}
		}
	}
}

func TestPluginsThatKeepTheVaultCurrentWakeOnEveryFileChange(t *testing.T) {
	t.Parallel()
	for _, id := range []string{"md.numen.readers.epub", "md.numen.readers.pdf", "md.numen.tools.taxonomy", "md.numen.sync"} {
		m := findPluginManifest(t, id)
		if len(listFilesEvents(m)) == 0 {
			t.Errorf("%s declares no files event", id)
		}
		for _, declared := range m.ActivationEvents {
			if declared.When != "" {
				t.Errorf("%s wakes on %s only when %q, want always", id, declared.Event, declared.When)
			}
		}
	}
}
