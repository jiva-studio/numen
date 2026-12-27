package service

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/domain/settings"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/usecase/engines"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/usecase/recognition"
)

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
		return fixedRecognizer{}, nil
	}, noopCloseReporter{})

	if _, err := mount(srv, recognition.Host{}, nil, holder); err == nil {
		t.Fatal("mount with empty Host succeeded")
	}

	space := testsupport.NewSpace("Physics")
	srv2 := server.New()
	auto, err := mount(srv2, newStubHost(space, testsupport.NewQueue()), newFeeds(space), holder)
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
