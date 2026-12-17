package service

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm/llmtest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	modelprocess "github.com/jiva-studio/numen/libs/plugin/sdk-go/process"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/domain/settings"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/internal/adapter/engine"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/internal/adapter/hostclient"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/usecase/feed"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/usecase/model"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/usecase/transcribe"
)

type closingModel struct{ model.Model }

func (closingModel) Close() error { return nil }

func TestAppHandleEventAndMount(t *testing.T) {
	app := NewApp()
	if err := app.HandleEvent(t.Context(), "onFilesChanged:v1"); err != nil {
		t.Fatalf("HandleEvent before Mount = %v, want nil", err)
	}

	t.Setenv(hostcall.HostPortEnv, "")
	s := server.New()
	if err := app.Mount(s); !errors.Is(err, hostcall.ErrNoHost) {
		t.Fatalf("Mount without host port = %v, want ErrNoHost", err)
	}

	t.Setenv(hostcall.HostPortEnv, "19999")
	t.Setenv(hostcall.PluginTokenEnv, "tok")
	s2 := server.New()
	if err := app.Mount(s2); err != nil {
		t.Fatalf("Mount with host port = %v", err)
	}
	if err := app.HandleEvent(t.Context(), "onUnrelated"); err != nil {
		t.Errorf("HandleEvent after Mount = %v", err)
	}
	if err := s2.Close(); err != nil {
		t.Errorf("server Close = %v", err)
	}
}

func TestMountWithHostedVault(t *testing.T) {
	vault := hosttest.New("Lectures")
	vault.WriteFile("lectures/a.mp3", "bytes")
	texts := hosttest.NewTexts(vault.Vault().ID, transcribe.PluginID)
	hosted := hostclient.Host{
		GetVault:        func(id domain.VaultID) hostclient.VaultReader { return vault.With(id) },
		Store:           func(id domain.VaultID) transcribe.Folder { return vault.With(id).Store() },
		GetTexts:        func(id domain.VaultID) host.TextVersions { return texts.With(id) },
		Queue:           hosttest.NewQueue(),
		FetchDependency: func(context.Context, string) (string, error) { return "", errors.New("offline") },
	}
	s := server.New()
	auto, err := mount(s, hosted, llmtest.NewCaller(connection.Provider{}, connection.Call{}), settings.NewDefaultConfig())
	if err != nil {
		t.Fatalf("mount: %v", err)
	}
	if auto == nil {
		t.Fatal("mount returned nil Automatic")
	}
	if err := s.Close(); err != nil {
		t.Errorf("server Close = %v", err)
	}
}

func TestNewOpenerNonMockErrorAndActiveTranscriberClose(t *testing.T) {
	s := server.New()
	sessions := modelprocess.NewModelSessions(s, func(string, error) {})
	cfg := settings.NewDefaultConfig()
	cfg.Runtime = "/nonexistent/libonnxruntime.so"
	cfg.ShouldDownload = false

	opener := newOpener(engine.NewRuntime(), nil, sessions)
	if _, err := opener(t.Context(), cfg); err == nil {
		t.Fatal("non-mock opener with nonexistent runtime succeeded, want error")
	}

	released := false
	active := activeTranscriber{
		Model:   closingModel{},
		release: func() { released = true },
	}
	if err := active.Close(); err != nil {
		t.Errorf("activeTranscriber.Close = %v", err)
	}
	if !released {
		t.Error("activeTranscriber.Close did not call release")
	}
}

func TestRequestRunsStartErrorAndRunningStates(t *testing.T) {
	w := newWire(t)
	reqs := transcribe.NewRequests(w.transcriber, func(id domain.VaultID) transcribe.Vault { return w.vault.With(id) }, func(id domain.VaultID) host.TextVersions { return w.texts.With(id) })
	runs := requestRuns{requests: reqs}

	// Empty vault returns error.
	if _, err := runs.Start(t.Context(), "", lecture); err == nil {
		t.Error("Start with empty vault succeeded, want error")
	}

	// Start while already running returns StateRunning.
	state, err := runs.Start(t.Context(), w.vault.Vault().ID, lecture)
	if err != nil || state != feed.StateStarted {
		t.Fatalf("first Start = %v, %v; want StateStarted", state, err)
	}
	w.waitUntilStarted(t)

	state, err = runs.Start(t.Context(), w.vault.Vault().ID, lecture)
	if err != nil || state != feed.StateRunning {
		t.Errorf("second Start while running = %v, %v; want StateRunning", state, err)
	}

	close(w.recognizer.release)
	w.waitUntilNoTask(t)
}
