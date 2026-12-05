package service

import (
	"context"
	"errors"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/internal/adapter/pendingjson"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/internal/adapter/progressjson"
	"image"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/domain/settings"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/internal/adapter/engine"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/ports"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/usecase/engines"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/usecase/feed"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/usecase/recognition"
)

type stubServiceDoc struct{}

func (stubServiceDoc) GetPageCount() int  { return 1 }
func (stubServiceDoc) HasTextLayer() bool { return false }
func (stubServiceDoc) RenderPage(int, int) (image.Image, error) {
	return image.NewRGBA(image.Rect(0, 0, 100, 100)), nil
}
func (stubServiceDoc) Close() error { return nil }

type stubServiceDocs struct{}

func (stubServiceDocs) Prepare(func(error)) {}
func (stubServiceDocs) Open(string, []byte) (recognition.Document, error) {
	return stubServiceDoc{}, nil
}

type noopCloseReporter struct{}

func (noopCloseReporter) ReportCloseError(error) {}

func TestAppHandleEventAndMount(t *testing.T) {
	app := NewApp()
	if err := app.HandleEvent(t.Context(), "onFilesChanged:Physics"); err != nil {
		t.Fatalf("HandleEvent before Mount = %v, want nil", err)
	}

	t.Setenv(hostcall.HostPortEnv, "")
	t.Setenv(hostcall.PluginTokenEnv, "")
	srv := server.New()
	if err := app.Mount(srv); err == nil {
		t.Fatal("Mount without host environment succeeded")
	}

	t.Setenv(hostcall.HostPortEnv, "12345")
	t.Setenv(hostcall.PluginTokenEnv, "test-token")
	srv2 := server.New()
	if err := app.Mount(srv2); err != nil {
		t.Fatalf("Mount with host environment = %v, want nil", err)
	}
	if err := app.HandleEvent(t.Context(), "onVaultOpened"); err != nil {
		t.Fatalf("HandleEvent after Mount = %v, want nil", err)
	}
	if err := srv2.Close(); err != nil {
		t.Fatalf("server Close = %v, want nil", err)
	}
}

func TestMountErrorAndLifecycle(t *testing.T) {
	srv := server.New()
	holder := engines.NewHolder(settings.NewDefaultConfig(), func(context.Context, settings.Config) (engines.Recognizer, error) {
		return engine.MockRecognizer{}, nil
	}, noopCloseReporter{})

	if _, err := mount(srv, recognition.Host{}, nil, holder); err == nil {
		t.Fatal("mount with empty Host succeeded")
	}

	vault := hosttest.New("Physics")
	vault.WriteFile("books/scan.pdf", "fake pdf")
	texts := hosttest.NewTexts("Physics", PluginID)
	feeds := func(id domain.VaultID) feed.Vault {
		return feed.Vault{Feed: vault.With(id), Store: vault.Store().With(id), Pending: pendingjson.Codec{}}
	}
	h := recognition.Host{Records: progressjson.Codec{},
		GetVault:  func(id domain.VaultID) recognition.Files { return vault.With(id) },
		Store:     func(id domain.VaultID) recognition.Folder { return vault.Store().With(id) },
		GetTexts:  func(id domain.VaultID) host.TextVersions { return texts.With(id) },
		Queue:     hosttest.NewQueue(),
		Documents: stubServiceDocs{},
		Report:    nil,
	}
	srv2 := server.New()
	auto, err := mount(srv2, h, feeds, holder)
	if err != nil || auto == nil {
		t.Fatalf("mount = %v, %v; want non-nil auto", auto, err)
	}
	if err := srv2.Close(); err != nil {
		t.Fatalf("srv2.Close = %v, want nil", err)
	}
}

func TestGetReportHandlesNil(t *testing.T) {
	fn := getReport(nil)
	fn("anything", errors.New("ignored"))

	called := false
	fn2 := getReport(func(string, error) { called = true })
	fn2("something", errors.New("boom"))
	if !called {
		t.Fatal("getReport did not return provided reporter")
	}
}

func TestLaunchRunsStartStatesAndError(t *testing.T) {
	vault := hosttest.New("Physics")
	vault.WriteFile("books/scan.pdf", "fake pdf")
	texts := hosttest.NewTexts("Physics", PluginID)
	rec, err := recognition.New(recognition.Host{Records: progressjson.Codec{},
		GetVault:  func(id domain.VaultID) recognition.Files { return vault.With(id) },
		Store:     func(id domain.VaultID) recognition.Folder { return vault.Store().With(id) },
		GetTexts:  func(id domain.VaultID) host.TextVersions { return texts.With(id) },
		Queue:     hosttest.NewQueue(),
		Documents: stubServiceDocs{},
	}, func(context.Context) (ports.Recognizer, error) {
		return engine.MockRecognizer{}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	launcher := recognition.NewLauncher(rec, PluginID)
	defer launcher.Close()

	runs := launchRuns{launcher: launcher}
	if _, err := runs.Start(t.Context(), "Physics", "books/missing.pdf"); err == nil {
		t.Fatal("Start on missing file succeeded")
	}
}
