package sourcebridge

import (
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/bridge"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/readstate"
)

// The outcome that WatchReadError replays and the outcome of a read that ends during the replay reach the handler
// one after the other, in the order the reads ended, so a health item is never recreated from an older error.
func TestWatchReadErrorPassesTheReplayAndALiveOutcomeInOrder(t *testing.T) {
	b := &Source{
		service: bridge.Service[numenv1connect.SearchSourceServiceClient]{
			Host: failingActivator{}, PluginID: embeddingPluginID, NewClient: numenv1connect.NewSearchSourceServiceClient,
		},
		reads: readstate.New(testsupport.NewClock(), time.Hour),
	}
	b.reportReadError(errors.New("first"))

	var mu sync.Mutex
	var active, longest int
	var seen []string
	entered, release := make(chan struct{}, 2), make(chan struct{})
	handle := func(err error) {
		mu.Lock()
		active++
		longest = max(longest, active)
		seen = append(seen, err.Error())
		first := len(seen) == 1
		mu.Unlock()
		entered <- struct{}{}
		if first {
			<-release
		}
		mu.Lock()
		active--
		mu.Unlock()
	}
	var done sync.WaitGroup
	done.Add(2)
	go func() { defer done.Done(); b.WatchReadError(handle) }()
	<-entered
	go func() { defer done.Done(); b.reportReadError(errors.New("second")) }()
	select {
	case <-entered:
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	done.Wait()

	if longest != 1 {
		t.Errorf("%d calls of the handler ran at once, want 1", longest)
	}
	if want := []string{"first", "second"}; !slices.Equal(seen, want) {
		t.Errorf("outcomes = %v, want %v", seen, want)
	}
}
