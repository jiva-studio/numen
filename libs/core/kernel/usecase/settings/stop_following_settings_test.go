package settings_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/settings"
)

// A host that stops following the settings has the batch it was sent delivered before the stop returns, and its
// subscription ends.
func TestAHostThatStopsFollowingTheSettingsHasItsBatchDeliveredFirst(t *testing.T) {
	hosts := &settings.HostSubscriptions{}
	key := &settings.HostKey{}
	feed := make(chan []settingsdomain.Setting, 1)
	ended := false
	subscribe := func() (<-chan []settingsdomain.Setting, func()) {
		return feed, func() { ended = true; close(feed) }
	}
	var delivered []string
	hosts.Subscribe(t.Context(), key, subscribe, func(_ context.Context, batch []settingsdomain.Setting) {
		for _, one := range batch {
			delivered = append(delivered, strings.Join(one.Path, "."))
		}
	})
	feed <- []settingsdomain.Setting{setting(`4`, "org.example.scans", "depth")}

	settings.NewStopFollowingSettings(hosts, key).Execute()

	if !ended || !slices.Equal(delivered, []string{"org.example.scans.depth"}) {
		t.Errorf("ended = %v, delivered = %v; want the subscription ended after the batch", ended, delivered)
	}
}
