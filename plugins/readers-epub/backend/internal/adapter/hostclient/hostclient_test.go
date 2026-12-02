package hostclient_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/plugins/readers-epub/backend/internal/adapter/hostclient"
)

func TestOpenFromEnvAndAccessors(t *testing.T) {
	t.Setenv(hostcall.HostPortEnv, "")
	t.Setenv(hostcall.PluginTokenEnv, "")
	if _, err := hostclient.OpenFromEnv(); !errors.Is(err, hostcall.ErrNoHost) {
		t.Fatalf("OpenFromEnv without env = %v, want %v", err, hostcall.ErrNoHost)
	}

	t.Setenv(hostcall.HostPortEnv, "1")
	t.Setenv(hostcall.PluginTokenEnv, "test-token")
	h, err := hostclient.OpenFromEnv()
	if err != nil {
		t.Fatalf("OpenFromEnv with env failed: %v", err)
	}

	vid := domain.VaultID("v1")
	if h.OpenFiles(vid) == nil {
		t.Fatal("OpenFiles returned nil")
	}
	if h.OpenVault(vid) == nil {
		t.Fatal("OpenVault returned nil")
	}
	if h.OpenTexts(vid) == nil {
		t.Fatal("OpenTexts returned nil")
	}
	if h.OpenStore(vid) == nil {
		t.Fatal("OpenStore returned nil")
	}
	if h.GetQueue() == nil {
		t.Fatal("GetQueue returned nil")
	}
	feed := h.OpenFeed(vid)
	if feed.Changes == nil || feed.Store == nil {
		t.Fatalf("OpenFeed returned incomplete feed: %+v", feed)
	}

	// ReportError handles both nil and non-nil errors without panicking.
	h.ReportError("nothing", nil)
	h.ReportError("sample", errors.New("boom"))

	// GetShownVault returns an error immediately when the context is cancelled.
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := h.GetShownVault(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("GetShownVault(cancelled) = %v, want %v", err, context.Canceled)
	}
}
