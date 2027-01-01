package plugin_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	catalogmanifest "github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifestjson"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/protocol"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/pluginhost"
)

const (
	ocrPlugin       = "md.numen.engines.ocr"
	ocrMode         = "recognizeMode"
	recognizeSwitch = "recognizeAutomatically"
	scansPlugin     = "org.example.scans"
	scansSwitch     = "config.org.example.scans.recognizeAutomatically == true"
	gatedPDF        = catalogmanifest.ActivationEventFilesChanged + ":application/pdf"
	ungatedNotes    = catalogmanifest.ActivationEventFilesChanged + ":text/markdown"
	changedVault    = "vault-1"
)

func readShippedManifest(t *testing.T, plugin string) catalogmanifest.Manifest {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "plugins", plugin, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := manifestjson.Read(strings.NewReader(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

func configOf(pluginID, key string, value any) map[string]any {
	config := map[string]any{}
	level := config
	for part := range strings.SplitSeq(pluginID, ".") {
		next := map[string]any{}
		level[part] = next
		level = next
	}
	level[key] = value
	return config
}

func addFile(t *testing.T, host *pluginhost.Host, content domain.ContentType) {
	t.Helper()
	host.Management.Events.EmitFilesChanged(changedVault, []domain.FileType{{Content: content}})
	if err := host.Management.Events.GetEventBus().Flush(t.Context()); err != nil {
		t.Fatalf("Flush failed: %v", err)
	}
}

func newOCRHost(t *testing.T, recorder *eventRecorder) *pluginhost.Host {
	t.Helper()
	ocr := readShippedManifest(t, "engines-ocr")
	return newEventHost(t,
		map[string]catalogmanifest.Manifest{ocr.ID: ocr},
		map[string]int{ocr.ID: servePlugin(t, recorder)},
	)
}

func isActive(host *pluginhost.Host, pluginID string) bool {
	status, ok := host.Management.Registry.GetPluginStatus(pluginID)
	return ok && status.IsActive
}

func TestAPDFAddedWhileRecognitionIsOffStartsNoOCR(t *testing.T) {
	recorder := &eventRecorder{}
	host := newOCRHost(t, recorder)
	host.Management.Events.SetWhenConfig(func() map[string]any { return configOf(ocrPlugin, ocrMode, "off") })

	addFile(t, host, "application/pdf")

	if got := recorder.getEvents(); len(got) != 0 {
		t.Errorf("OCR received %v, want nothing", got)
	}
	if isActive(host, ocrPlugin) {
		t.Error("OCR runs although automatic recognition is off")
	}
}

func TestAPDFAddedInEitherAutomaticModeWakesOCR(t *testing.T) {
	for _, mode := range []string{"whenNoTextLayer", "always"} {
		t.Run(mode, func(t *testing.T) {
			recorder := &eventRecorder{}
			host := newOCRHost(t, recorder)
			host.Management.Events.SetWhenConfig(func() map[string]any { return configOf(ocrPlugin, ocrMode, mode) })
			addFile(t, host, "application/pdf")
			if got, want := recorder.getEvents(), protocol.GetFilesChangedEvent(changedVault); !slices.Equal(got, []string{want}) {
				t.Errorf("OCR received %v, want [%s]", got, want)
			}
		})
	}
}

func TestEnablingAutomaticRecognitionActivatesOCROnTheNextImage(t *testing.T) {
	recorder := &eventRecorder{}
	host := newOCRHost(t, recorder)
	var mode atomic.Value
	mode.Store("off")
	host.Management.Events.SetWhenConfig(func() map[string]any { return configOf(ocrPlugin, ocrMode, mode.Load()) })

	addFile(t, host, "application/pdf")
	if got := recorder.getEvents(); len(got) != 0 {
		t.Fatalf("OCR received %v while automatic recognition is off, want nothing", got)
	}

	mode.Store("whenNoTextLayer")
	addFile(t, host, "image/png")

	if got, want := recorder.getEvents(), protocol.GetFilesChangedEvent(changedVault); !slices.Equal(got, []string{want}) {
		t.Errorf("OCR received %v, want the one event of the second file [%s]", got, want)
	}
}

func TestAnUngatedMaskWakesThePluginWhileItsGatedMaskDoesNot(t *testing.T) {
	recorder := &eventRecorder{}
	host := newEventHost(t,
		map[string]catalogmanifest.Manifest{scansPlugin: {ActivationEvents: []catalogmanifest.ActivationEvent{
			{Event: gatedPDF, When: scansSwitch},
			{Event: ungatedNotes},
		}}},
		map[string]int{scansPlugin: servePlugin(t, recorder)},
	)
	host.Management.Events.SetWhenConfig(func() map[string]any { return configOf(scansPlugin, recognizeSwitch, false) })

	addFile(t, host, "application/pdf")
	if got := recorder.getEvents(); len(got) != 0 {
		t.Fatalf("the plugin received %v for a pdf while its switch is off, want nothing", got)
	}

	addFile(t, host, "text/markdown")
	if got, want := recorder.getEvents(), protocol.GetFilesChangedEvent(changedVault); !slices.Equal(got, []string{want}) {
		t.Errorf("the plugin received %v for a note, want [%s]", got, want)
	}
}

func TestAGatedPluginIsNotWokenBeforeTheSettingsAreGiven(t *testing.T) {
	gated, ungated := &eventRecorder{}, &eventRecorder{}
	host := newEventHost(t,
		map[string]catalogmanifest.Manifest{
			scansPlugin:        {ActivationEvents: []catalogmanifest.ActivationEvent{{Event: gatedPDF, When: scansSwitch}}},
			"org.example.text": {ActivationEvents: []catalogmanifest.ActivationEvent{{Event: gatedPDF}}},
		},
		map[string]int{scansPlugin: servePlugin(t, gated), "org.example.text": servePlugin(t, ungated)},
	)

	addFile(t, host, "application/pdf")

	if got := gated.getEvents(); len(got) != 0 {
		t.Errorf("the gated plugin received %v with no settings given, want nothing", got)
	}
	if got, want := ungated.getEvents(), protocol.GetFilesChangedEvent(changedVault); !slices.Equal(got, []string{want}) {
		t.Errorf("the ungated plugin received %v, want [%s]", got, want)
	}
}

func TestAConditionOverANonBooleanSettingIsFalse(t *testing.T) {
	recorder := &eventRecorder{}
	host := newEventHost(t,
		map[string]catalogmanifest.Manifest{scansPlugin: {ActivationEvents: []catalogmanifest.ActivationEvent{{Event: gatedPDF, When: scansSwitch}}}},
		map[string]int{scansPlugin: servePlugin(t, recorder)},
	)
	host.Management.Events.SetWhenConfig(func() map[string]any { return configOf(scansPlugin, recognizeSwitch, "on") })

	addFile(t, host, "application/pdf")

	if got := recorder.getEvents(); len(got) != 0 {
		t.Errorf("the plugin received %v, want nothing", got)
	}
}
