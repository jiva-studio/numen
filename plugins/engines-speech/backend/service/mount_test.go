package service

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/command"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server/servertest"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/usecase/hostsettings"
)

func TestTheBackendMountsOverAHost(t *testing.T) {
	silent := httptest.NewServer(http.NotFoundHandler())
	defer silent.Close()
	port := silent.URL[strings.LastIndex(silent.URL, ":")+1:]
	app := NewApp()
	if err := app.HandleEvent(t.Context(), "onFilesChanged:Lectures"); err != nil {
		t.Errorf("an event before the mount returned %v", err)
	}
	if _, err := servertest.NewHandler(map[string]string{hostcall.PluginTokenEnv: "token", hostcall.HostPortEnv: port}, app.Mount); err != nil {
		t.Fatal(err)
	}
	if err := app.HandleEvent(t.Context(), "onSomethingElse"); err != nil {
		t.Errorf("an event of another kind returned %v", err)
	}
}

func TestTheBackendIsNotMountedWithoutAHost(t *testing.T) {
	if _, err := servertest.NewHandler(map[string]string{hostcall.PluginTokenEnv: "token"}, NewApp().Mount); !errors.Is(err, hostcall.ErrNoHost) {
		t.Errorf("the mount without a host returned %v", err)
	}
}

func TestTheCommandOfARecordingThatCannotStartIsUnavailable(t *testing.T) {
	w := newWorld(t)
	run := newTranscribeCommand(w.transcriber)
	w.fetchErr = errOffline
	if _, err := run(t.Context(), command.Request{Path: heron}); !errors.Is(err, command.ErrUnavailable) {
		t.Errorf("the command without the model returned %v, want ErrUnavailable", err)
	}
	if _, err := run(t.Context(), command.Request{Path: heron, ItemID: "parrot"}); !errors.Is(err, command.ErrBadArguments) {
		t.Errorf("the command with an unknown item returned %v", err)
	}
	w.fetchErr = nil
	if result, err := run(t.Context(), command.Request{Path: heron}); err != nil || result.Message == "" {
		t.Errorf("the command returned %+v, %v", result, err)
	}
	w.waitForRuns()
	if !w.hasTranscript() {
		t.Error("the command wrote no transcript")
	}
}

func TestTheAgentIsOfferedTheToolOnlyWhileThePluginIsChosen(t *testing.T) {
	w := newWorld(t)
	registry, err := newTools(w.transcriber, w.settings.IsChosen)
	if err != nil {
		t.Fatal(err)
	}
	count := func() int {
		listed, err := registry.ListTools(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return len(listed.Tools)
	}
	if count() != 1 {
		t.Errorf("the chosen plugin offers %d tools", count())
	}
	w.settings.Apply(map[string]string{hostsettings.SettingProvider: "org.example.other"})
	if count() != 0 {
		t.Errorf("a plugin that is not chosen offers %d tools", count())
	}
}
