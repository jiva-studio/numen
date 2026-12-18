package sourcebridge

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"

	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/bridge"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/readstate"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

const embeddingPluginID = "md.numen.embeddings"

// failingActivator is a plugin host that cannot start any plugin.
type failingActivator struct{}

func (failingActivator) EnsureActive(context.Context, string, plugindomain.Holder) (transport.Endpoint, error) {
	return transport.Endpoint{}, errors.New("the plugin did not start")
}

func (failingActivator) Release(string, string, plugindomain.Holder) {}

func (a failingActivator) EnsureActiveForQuestion(ctx context.Context, pluginID string, holder plugindomain.Holder) (transport.Endpoint, error) {
	return a.EnsureActive(ctx, pluginID, holder)
}

func (failingActivator) ReleaseQuestion(string, string, plugindomain.Holder) {}

func (failingActivator) ResolveCapability(string) (manifest.DiscoveredPlugin, error) {
	return manifest.DiscoveredPlugin{Manifest: manifest.Manifest{ID: embeddingPluginID}}, nil
}

func (failingActivator) WatchPluginConfig(string, func()) func() { return func() {} }

func (failingActivator) ListPlugins() []manifest.DiscoveredPlugin { return nil }

func TestWatchingReportsSourceActivationFailure(t *testing.T) {
	activator := failingActivator{}
	binding := Binding{
		Activator: activator,
		Plugins:   PluginAccess{CapabilityResolver: activator, PluginLister: activator, ConfigWatcher: activator},
		Clock:     testsupport.NewClock(),
	}
	source, closeSource, err := binding.OpenWatching(t.Context())
	t.Cleanup(func() {
		if closeErr := closeSource(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	var unavailable *plugindomain.UnavailableError
	if source != nil || !errors.As(err, &unavailable) || unavailable.Reason != plugindomain.Failed {
		t.Fatalf("opening a source that fails to start = %v, %v, want an activation failure", source, err)
	}
}

// A plugin that cannot be opened after a setting is reported with its id, and no listener runs.
func TestEmbedderReportsFailedOpenAfterSettingChange(t *testing.T) {
	b := &Source{
		service: bridge.Service[numenv1connect.SearchSourceServiceClient]{
			Host: failingActivator{}, PluginID: embeddingPluginID, NewClient: numenv1connect.NewSearchSourceServiceClient,
		},
		reads: readstate.New(testsupport.NewClock(), time.Hour),
	}
	var reports []error
	b.SetDescriptionReadErrorHandler(func(err error) { reports = append(reports, err) })
	ran := 0
	b.WatchDescription(func() { ran++ })

	b.announceDescriptionChange()

	if len(reports) != 1 {
		t.Fatalf("%d reports for one failed open, want 1", len(reports))
	}
	if !strings.Contains(reports[0].Error(), embeddingPluginID) {
		t.Errorf("the error %q does not name the plugin %s", reports[0], embeddingPluginID)
	}
	if ran != 0 {
		t.Errorf("a listener ran %d times for a plugin that was not opened", ran)
	}
}

// A setting given after a failed read leaves no error reported while the next read runs: the error of the
// earlier configuration is dropped before the read, and the outcome of the read follows.
func TestASettingDropsTheErrorOfTheEarlierReadBeforeTheNextRead(t *testing.T) {
	b := &Source{
		service: bridge.Service[numenv1connect.SearchSourceServiceClient]{
			Host: failingActivator{}, PluginID: embeddingPluginID, NewClient: numenv1connect.NewSearchSourceServiceClient,
		},
		reads: readstate.New(testsupport.NewClock(), time.Hour),
	}
	b.reportReadError(errors.New("choose a connection"))
	var reports []error
	b.SetDescriptionReadErrorHandler(func(err error) { reports = append(reports, err) })

	b.announceDescriptionChange()

	if len(reports) != 2 {
		t.Fatalf("%d reports, want the dropped error and the outcome of the read", len(reports))
	}
	if reports[0] != nil {
		t.Errorf("the first report is %q, want nil before the read", reports[0])
	}
	if reports[1] == nil || !strings.Contains(reports[1].Error(), embeddingPluginID) {
		t.Errorf("the second report is %v, want the failed open of %s", reports[1], embeddingPluginID)
	}
}

// A setting given after a read that succeeded reports only the outcome of the next read.
func TestASettingAfterAGoodReadReportsOnlyTheNextRead(t *testing.T) {
	b := &Source{
		service: bridge.Service[numenv1connect.SearchSourceServiceClient]{
			Host: failingActivator{}, PluginID: embeddingPluginID, NewClient: numenv1connect.NewSearchSourceServiceClient,
		},
		reads: readstate.New(testsupport.NewClock(), time.Hour),
	}
	b.reportReadError(nil)
	var reports []error
	b.SetDescriptionReadErrorHandler(func(err error) { reports = append(reports, err) })

	b.announceDescriptionChange()

	if len(reports) != 1 || reports[0] == nil {
		t.Fatalf("reports = %v, want only the failed open", reports)
	}
}
