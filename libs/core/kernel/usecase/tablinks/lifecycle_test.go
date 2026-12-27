package tablinks

import (
	"reflect"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/tablink"
)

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

func TestARemovalThatRunsAfterTheWindowWatchedAgainKeepsTheWindow(t *testing.T) {
	r, clock := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "Orbits")})
	r.watches["window-a"].Close()
	removal := clock.getLast()
	again := r.Watch("window-a")
	defer again.Close()

	removal.run()

	if got := getTabIDs(r.GetSnapshot()); !reflect.DeepEqual(got, []string{"plex:1"}) {
		t.Errorf("tabs are %v, want plex:1 of the window that watched again", got)
	}
}

func TestADetachTimeoutThatRunsAfterANewerDetachKeepsTheNewerOne(t *testing.T) {
	r, clock := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:2", "Orbits")})
	first := r.Detach(newOrbits())
	timeout := clock.getLast()
	second := r.Detach(newOrbits())
	if got := readOutcome(t, first); got != tablink.MoveErrorCanceled {
		t.Fatalf("the first detach ended with %v, want canceled", got)
	}

	timeout.run()

	if _, _, ok := r.ReadDetached("window-b", "plex:2"); !ok {
		t.Error("the newer detach ended with the timeout of the first")
	}
	select {
	case outcome := <-second:
		t.Errorf("the newer detach ended with %v, want it pending", outcome)
	default:
	}
}

func TestCancelOfAWindowThatNeverWatchedDoesNothing(t *testing.T) {
	r, _ := newTestRegistry(t)
	watch := r.Watch("window-a")
	defer watch.Close()

	r.Cancel("window-b")

	select {
	case <-watch.Stop:
		t.Error("the watch of window-a stopped")
	default:
	}
}

func TestNextEndsWhenTheSubscriptionCloses(t *testing.T) {
	r, _ := newTestRegistry(t)
	watch := r.Watch("window-a")
	defer watch.Close()

	watch.unsubscribe()

	if event, isOpen := watch.Next(t.Context()); isOpen {
		t.Errorf("a closed subscription gave %+v", event)
	}
}

func TestWindowsAreListedMainFirstAndOtherwiseInTheOrderTheyWereListed(t *testing.T) {
	r, _ := newTestRegistry(t)
	for _, id := range []string{"window-x", "window-y", "window-m"} {
		r.Watch(id)
	}
	r.WriteTabs(Window{ID: "window-x", ActiveTitle: "Tides", ActiveKind: "plex", TabCount: 3}, nil)
	r.WriteTabs(Window{ID: "window-y"}, nil)
	r.WriteTabs(Window{ID: "window-m", IsMain: true, ActiveTitle: "Orbits", ActiveKind: "note", TabCount: 1}, nil)

	want := []Window{
		{ID: "window-m", IsMain: true, ActiveTitle: "Orbits", ActiveKind: "note", TabCount: 1},
		{ID: "window-x", ActiveTitle: "Tides", ActiveKind: "plex", TabCount: 3},
		{ID: "window-y"},
	}
	if got := r.GetSnapshot().Windows; !reflect.DeepEqual(got, want) {
		t.Errorf("windows are %+v, want %+v", got, want)
	}
}

func TestAWindowThatWritesTwiceIsListedOnce(t *testing.T) {
	r, _ := newTestRegistry(t)
	r.Watch("window-a")

	r.WriteTabs(Window{ID: "window-a", TabCount: 1}, nil)
	r.WriteTabs(Window{ID: "window-a", TabCount: 2}, nil)

	want := []Window{{ID: "window-a", TabCount: 2}}
	if got := r.GetSnapshot().Windows; !reflect.DeepEqual(got, want) {
		t.Errorf("windows are %+v, want %+v", got, want)
	}
}

func TestAWindowBackAfterItsRemovalIsListedOnceAfterTheOthers(t *testing.T) {
	r, clock := newTestRegistry(t)
	writeTabs(r, "window-a", nil)
	writeTabs(r, "window-b", nil)
	r.watches["window-a"].Close()
	clock.runLast()

	writeTabs(r, "window-a", nil)

	if got, want := getWindowIDs(r.GetSnapshot()), []string{"window-b", "window-a"}; !reflect.DeepEqual(got, want) {
		t.Errorf("windows are %v, want %v", got, want)
	}
}

func TestTheRemovalOfAWindowThatNeverWroteItsTabsPublishesNothing(t *testing.T) {
	r, clock := newTestRegistry(t)
	observer := r.Watch("window-o")
	defer observer.Close()
	r.Watch("window-a").Close()
	countSnapshots(observer)

	clock.runLast()

	if got := countSnapshots(observer); got != 0 {
		t.Errorf("%d snapshots were published, want none", got)
	}
}

func TestATabOfARemovedWindowCanNoLongerBeLinked(t *testing.T) {
	r, clock := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "Orbits")})
	writeTabs(r, "window-b", []tablink.Tab{files("files:1", "Files")})
	r.watches["window-a"].Close()
	clock.runLast()

	r.Link("plex:1", "files:1")

	if groups := r.GetSnapshot().Groups; len(groups) != 0 {
		t.Errorf("groups are %+v, want none", groups)
	}
}

func TestCancelingTheDetachOfAnUnreportedTabPublishesASnapshotWithoutIt(t *testing.T) {
	r, _ := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "Tides"), plex("plex:2", "Orbits")})
	r.Link("plex:1", "plex:2")
	r.Detach(newOrbits())
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "Tides")})
	observer := r.Watch("window-o")
	defer observer.Close()

	r.CancelDetach("plex:2")

	event := readEvent(t, observer, func(e Event) bool { return e.Snapshot != nil })
	if got := getTabIDs(*event.Snapshot); !reflect.DeepEqual(got, []string{"plex:1"}) || len(event.Snapshot.Groups) != 0 {
		t.Errorf("the snapshot has tabs %v and groups %+v, want plex:1 and no group", got, event.Snapshot.Groups)
	}
}

func TestAnAcceptOfADetachWithAnotherMoveIDTimesOut(t *testing.T) {
	r, _ := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:2", "Orbits")})
	r.Detach(newOrbits())
	readDetachID(r, "window-b", "plex:2")

	if got := r.Accept("window-b", "plex:2", "move-999"); got != tablink.MoveErrorTimeout {
		t.Errorf("Accept returned %v, want timeout", got)
	}
}

func TestAnAcceptedMovePublishesTheNewOwner(t *testing.T) {
	r, _ := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:2", "Orbits")})
	writeTabs(r, "window-b", nil)
	r.Move("window-a", "window-b", newOrbits())
	moveID := getMoveID(r, "plex:2")
	observer := r.Watch("window-o")
	defer observer.Close()

	r.Accept("window-b", "plex:2", moveID)

	event := readEvent(t, observer, func(e Event) bool { return e.Snapshot != nil })
	if got := getOwner(*event.Snapshot, "plex:2"); got != "window-b" {
		t.Errorf("the snapshot puts plex:2 in %q, want window-b", got)
	}
}

func TestAnAcceptedMoveOfAnUnknownTabPublishesNoSnapshot(t *testing.T) {
	r, _ := newTestRegistry(t)
	writeTabs(r, "window-a", nil)
	writeTabs(r, "window-b", nil)
	r.Move("window-a", "window-b", newOrbits())
	moveID := getMoveID(r, "plex:2")
	observer := r.Watch("window-o")
	defer observer.Close()

	if got := r.Accept("window-b", "plex:2", moveID); got != tablink.MoveErrorNone {
		t.Fatalf("Accept returned %v, want none", got)
	}

	if got := countSnapshots(observer); got != 0 {
		t.Errorf("%d snapshots were published, want none", got)
	}
}

func TestATabWithADetachOfARemovedWindowGoesToTheWindowThatReportsIt(t *testing.T) {
	r, clock := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "Tides"), plex("plex:2", "Orbits")})
	r.Detach(tablink.SavedTab{ID: "plex:1", Kind: "plex", Title: "Tides"})
	r.Detach(newOrbits())
	r.watches["window-a"].Close()
	clock.runLast()

	writeTabs(r, "window-b", []tablink.Tab{plex("plex:1", "Tides")})
	writeTabs(r, "window-c", []tablink.Tab{plex("plex:2", "Orbits")})

	snapshot := r.GetSnapshot()
	if b, c := getOwner(snapshot, "plex:1"), getOwner(snapshot, "plex:2"); b != "window-b" || c != "window-c" {
		t.Errorf("plex:1 is in %q and plex:2 in %q, want window-b and window-c", b, c)
	}
}

func TestATabAcceptedBeforeTheWindowWatchedIsDroppedWithTheWindow(t *testing.T) {
	r, clock := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:2", "Orbits")})
	r.Detach(newOrbits())
	detachID := readDetachID(r, "window-b", "plex:2")
	if got := r.Accept("window-b", "plex:2", detachID); got != tablink.MoveErrorNone {
		t.Fatalf("Accept returned %v, want none", got)
	}
	watch := r.Watch("window-b")

	watch.Close()
	clock.runLast()

	if got := getTabIDs(r.GetSnapshot()); len(got) != 0 {
		t.Errorf("tabs are %v, want none after window-b was removed", got)
	}
}
