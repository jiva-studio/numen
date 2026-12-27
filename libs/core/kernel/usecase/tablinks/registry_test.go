package tablinks

import (
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/tablink"
)

// timers is a Schedule that a test fires manually.
type timers struct {
	pending []*timer
}

type timer struct {
	after      time.Duration
	run        func()
	isCanceled bool
}

func (s *timers) schedule(d time.Duration, f func()) func() bool {
	one := &timer{after: d, run: f}
	s.pending = append(s.pending, one)
	return func() bool {
		was := !one.isCanceled
		one.isCanceled = true
		return was
	}
}

func (s *timers) fireAll() {
	for _, one := range s.pending {
		if !one.isCanceled {
			one.isCanceled = true
			one.run()
		}
	}
}

const grace = 30 * time.Second

func newTestRegistry(t *testing.T) (*registry, *timers) {
	t.Helper()
	clock := &timers{}
	r := newRegistry(grace, clock.schedule)
	return r, clock
}

func plex(id, title string) tablink.Tab { return tablink.Tab{ID: id, Kind: "plex", Title: title} }

func files(id, title string) tablink.Tab { return tablink.Tab{ID: id, Kind: "files", Title: title} }

func getTabIDs(s Snapshot) []string {
	out := make([]string, 0, len(s.Tabs))
	for _, one := range s.Tabs {
		out = append(out, one.ID)
	}
	return out
}

func getGroupTabs(s Snapshot) [][]string {
	out := make([][]string, 0, len(s.Groups))
	for _, one := range s.Groups {
		out = append(out, one.TabIDs)
	}
	return out
}

type received struct {
	links Snapshot
	sync  PathSync
}

func readUntilSync(t *testing.T, watch *Watch) received {
	t.Helper()
	var out received
	for {
		select {
		case event := <-watch.Events:
			if event.Snapshot != nil {
				out.links = *event.Snapshot
			}
			if event.Sync != nil {
				out.sync = *event.Sync
				return out
			}
		case <-time.After(5 * time.Second):
			t.Fatal("no sync arrived")
		}
	}
}

func writeTabs(r *registry, windowID string, tabs []tablink.Tab) {
	r.state.mu.Lock()
	isWatched := r.state.roster.windows[windowID].hasWatch()
	r.state.mu.Unlock()
	if !isWatched {
		r.watches[windowID] = r.Watch(windowID)
	}
	r.WriteTabs(Window{ID: windowID}, tabs)
}

// registry is the three use cases of a test over one state.
type registry struct {
	*Links
	*Windows
	*Transfers
	state   *state
	watches map[string]*Watch
}

func newRegistry(grace time.Duration, schedule Schedule) *registry {
	tabs := New(grace, schedule, &testEvents{})
	return &registry{Links: tabs.Links, Windows: tabs.Windows, Transfers: tabs.Transfers, state: getLockedState(tabs.Links.state), watches: map[string]*Watch{}}
}

// testEvents delivers every event to every subscriber in the order published.
type testEvents struct {
	mu          sync.Mutex
	subscribers map[chan Event]bool
}

func (e *testEvents) Publish(event Event) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for out := range e.subscribers {
		select {
		case out <- event:
		default:
		}
	}
}

func (e *testEvents) Subscribe() (<-chan Event, func()) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.subscribers == nil {
		e.subscribers = map[chan Event]bool{}
	}
	out := make(chan Event, 100000)
	e.subscribers[out] = true
	return out, func() {
		e.mu.Lock()
		defer e.mu.Unlock()
		if e.subscribers[out] {
			delete(e.subscribers, out)
			close(out)
		}
	}
}

func getLockedState(host stateHolder) *state {
	s, release := host.hold()
	release()
	return s
}

func (s *timers) getLast() *timer { return s.pending[len(s.pending)-1] }

func (s *timers) runLast() {
	last := s.getLast()
	last.isCanceled = true
	last.run()
}

func getWindowIDs(snapshot Snapshot) []string {
	ids := make([]string, 0, len(snapshot.Windows))
	for _, one := range snapshot.Windows {
		ids = append(ids, one.ID)
	}
	return ids
}

func getOwner(snapshot Snapshot, tabID string) string {
	for _, one := range snapshot.Tabs {
		if one.ID == tabID {
			return one.WindowID
		}
	}
	return ""
}

func countSnapshots(watch *Watch) int {
	count := 0
	for {
		select {
		case event := <-watch.Events:
			if event.Snapshot != nil {
				count++
			}
		default:
			return count
		}
	}
}

func newOrbits() tablink.SavedTab {
	return tablink.SavedTab{ID: "plex:2", Kind: "plex", Path: "notes/Orbits.md", Title: "Orbits", State: `{"focus":"Kepler"}`}
}

func readEvent(t *testing.T, watch *Watch, isWanted func(Event) bool) Event {
	t.Helper()
	timeout := time.After(5 * time.Second)
	for {
		select {
		case event := <-watch.Events:
			if isWanted(event) {
				return event
			}
		case <-timeout:
			t.Fatal("no wanted event arrived")
		}
	}
}

func readOutcome(t *testing.T, result <-chan tablink.MoveError) tablink.MoveError {
	t.Helper()
	select {
	case outcome := <-result:
		return outcome
	default:
		t.Fatal("the move has no outcome")
		return tablink.MoveErrorNone
	}
}

func isMoveFor(windowID string) func(Event) bool {
	return func(e Event) bool { return e.Move != nil && e.IsFor(windowID) }
}

func readDetachID(r *registry, windowID, tabID string) string {
	_, moveID, _ := r.ReadDetached(windowID, tabID)
	return moveID
}

func getMoveID(r *registry, tabID string) string {
	r.state.mu.Lock()
	defer r.state.mu.Unlock()
	if pending, ok := r.state.transit.getMove(tabID); ok {
		return pending.id
	}
	return ""
}
