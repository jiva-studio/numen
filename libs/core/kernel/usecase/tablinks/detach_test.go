package tablinks

import (
	"reflect"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/tablink"
)

func TestDetachKeepsLinksWhenNewWindowAcceptsTab(t *testing.T) {
	r, clock := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "A"), plex("plex:2", "B")})
	r.Link("plex:1", "plex:2")

	r.Detach(tablink.SavedTab{ID: "plex:2", Kind: "plex"})
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "A")})
	if len(r.GetSnapshot().Groups) != 1 {
		t.Fatalf("the detached tab left its group before the grace period ended")
	}
	detachID := readDetachID(r, "window-b", "plex:2")
	writeTabs(r, "window-b", []tablink.Tab{plex("plex:2", "B")})
	r.Accept("window-b", "plex:2", detachID)
	clock.fireAll()

	got := r.GetSnapshot()
	if want := [][]string{{"plex:1", "plex:2"}}; !reflect.DeepEqual(getGroupTabs(got), want) {
		t.Fatalf("groups are %v, want %v", getGroupTabs(got), want)
	}
	if got.Tabs[1].WindowID != "window-b" {
		t.Errorf("plex:2 is in window %q, want window-b", got.Tabs[1].WindowID)
	}
	if clock.pending[0].after != grace {
		t.Errorf("the grace period is %v, want %v", clock.pending[0].after, grace)
	}
}

func TestDetachUnlinksUnreportedTabAfterGracePeriod(t *testing.T) {
	r, clock := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "A"), plex("plex:2", "B")})
	r.Link("plex:1", "plex:2")
	r.Detach(tablink.SavedTab{ID: "plex:2", Kind: "plex"})
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "A")})

	clock.fireAll()

	got := r.GetSnapshot()
	if len(got.Groups) != 0 {
		t.Errorf("groups are %+v, want none", got.Groups)
	}
	if want := []string{"plex:1"}; !reflect.DeepEqual(getTabIDs(got), want) {
		t.Errorf("tabs are %v, want %v", getTabIDs(got), want)
	}
}

func TestFailedDetachKeepsTabInItsWindow(t *testing.T) {
	r, clock := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "A"), plex("plex:2", "B")})
	r.Link("plex:1", "plex:2")
	r.Detach(tablink.SavedTab{ID: "plex:2", Kind: "plex"})

	clock.fireAll()

	if len(r.GetSnapshot().Groups) != 1 {
		t.Errorf("a tab its window still reports left its group")
	}
}

func TestDetachKeepsLinksAfterOldWindowClosesUntilGracePeriodEnds(t *testing.T) {
	r, clock := newTestRegistry(t)
	watch := r.Watch("window-a")
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "A")})
	writeTabs(r, "window-c", []tablink.Tab{plex("plex:3", "C")})
	r.Link("plex:1", "plex:3")
	r.Detach(tablink.SavedTab{ID: "plex:1", Kind: "plex"})

	watch.Close()
	if len(r.GetSnapshot().Groups) != 1 {
		t.Fatalf("the detached tab left with its old window")
	}
	clock.fireAll()

	if len(r.GetSnapshot().Groups) != 0 {
		t.Errorf("groups are %+v, want none once the grace period ended", r.GetSnapshot().Groups)
	}
}

func TestWriteTabsKeepsTabOfAnotherLiveWindowOutsideDetach(t *testing.T) {
	r, _ := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "A")})

	writeTabs(r, "window-b", []tablink.Tab{plex("plex:1", "A"), plex("plex:2", "B")})

	got := r.GetSnapshot()
	if got.Tabs[0].WindowID != "window-a" {
		t.Errorf("plex:1 is in window %q, want window-a", got.Tabs[0].WindowID)
	}
	writeTabs(r, "window-b", []tablink.Tab{plex("plex:2", "B")})
	if want := []string{"plex:1", "plex:2"}; !reflect.DeepEqual(getTabIDs(r.GetSnapshot()), want) {
		t.Errorf("tabs are %v, want %v", getTabIDs(r.GetSnapshot()), want)
	}
}

func TestDetachIgnoresStaleOldWindowReportAfterNewWindow(t *testing.T) {
	r, clock := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "A"), plex("plex:2", "B")})
	r.Link("plex:1", "plex:2")
	r.Detach(tablink.SavedTab{ID: "plex:2", Kind: "plex"})

	detachID := readDetachID(r, "window-b", "plex:2")
	writeTabs(r, "window-b", []tablink.Tab{plex("plex:2", "B")})
	r.Accept("window-b", "plex:2", detachID)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "A"), plex("plex:2", "B")})
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "A")})
	clock.fireAll()

	got := r.GetSnapshot()
	if want := [][]string{{"plex:1", "plex:2"}}; !reflect.DeepEqual(getGroupTabs(got), want) {
		t.Fatalf("groups are %v, want %v", getGroupTabs(got), want)
	}
	if got.Tabs[1].WindowID != "window-b" {
		t.Errorf("plex:2 is in window %q, want window-b", got.Tabs[1].WindowID)
	}
}

func TestDetachSurvivesOldWindowReportBeforeNewWindow(t *testing.T) {
	r, clock := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "A"), plex("plex:2", "B")})
	r.Link("plex:1", "plex:2")
	r.Detach(tablink.SavedTab{ID: "plex:2", Kind: "plex"})

	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "A"), plex("plex:2", "B")})
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "A")})
	detachID := readDetachID(r, "window-b", "plex:2")
	writeTabs(r, "window-b", []tablink.Tab{plex("plex:2", "B")})
	r.Accept("window-b", "plex:2", detachID)
	clock.fireAll()

	got := r.GetSnapshot()
	if want := [][]string{{"plex:1", "plex:2"}}; !reflect.DeepEqual(getGroupTabs(got), want) {
		t.Fatalf("groups are %v, want %v", getGroupTabs(got), want)
	}
	if got.Tabs[1].WindowID != "window-b" {
		t.Errorf("plex:2 is in window %q, want window-b", got.Tabs[1].WindowID)
	}
}

func TestFailedDetachDropsTabClosedInItsWindow(t *testing.T) {
	r, _ := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "A"), plex("plex:2", "B"), plex("plex:3", "C")})
	r.Link("plex:1", "plex:2")
	r.Link("plex:1", "plex:3")
	r.Detach(tablink.SavedTab{ID: "plex:2", Kind: "plex"})

	r.CancelDetach("plex:2")
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "A"), plex("plex:3", "C")})

	if want := []string{"plex:1", "plex:3"}; !reflect.DeepEqual(getTabIDs(r.GetSnapshot()), want) {
		t.Errorf("tabs are %v, want %v", getTabIDs(r.GetSnapshot()), want)
	}
}

// The window made for a detach accepts the tab during its layout start, before
// its tab links watch starts. A report of the source window sent before it
// closed the tab then arrives.
func TestDetachAcceptedBeforeTheNewWindowWatchesKeepsLinksAfterStaleSourceReport(t *testing.T) {
	r, clock := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "A"), plex("plex:2", "Orbits")})
	r.Link("plex:1", "plex:2")
	result := r.Detach(newOrbits())

	detachID := readDetachID(r, "window-b", "plex:2")
	if got := r.Accept("window-b", "plex:2", detachID); got != tablink.MoveErrorNone {
		t.Fatalf("Accept returned %v, want none", got)
	}
	if got := readOutcome(t, result); got != tablink.MoveErrorNone {
		t.Fatalf("the detach ended with %v, want none", got)
	}
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "A"), plex("plex:2", "Orbits")})
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "A")})
	writeTabs(r, "window-b", []tablink.Tab{plex("plex:2", "Orbits")})
	clock.fireAll()

	got := r.GetSnapshot()
	if want := [][]string{{"plex:1", "plex:2"}}; !reflect.DeepEqual(getGroupTabs(got), want) {
		t.Fatalf("groups are %v, want %v", getGroupTabs(got), want)
	}
	if got.Tabs[1].WindowID != "window-b" {
		t.Errorf("plex:2 is in window %q, want window-b", got.Tabs[1].WindowID)
	}
}

func TestReadDetachedReturnsTheTabUntilTheGracePeriodEnds(t *testing.T) {
	r, clock := newTestRegistry(t)

	r.Detach(newOrbits())

	got, _, ok := r.ReadDetached("window-b", "plex:2")
	if !ok || got != newOrbits() {
		t.Fatalf("ReadDetached returned %+v, %v, want %+v", got, ok, newOrbits())
	}
	if _, _, ok := r.ReadDetached("window-b", "plex:9"); ok {
		t.Error("ReadDetached returned a tab with no pending detach")
	}
	clock.fireAll()
	if _, _, ok := r.ReadDetached("window-b", "plex:2"); ok {
		t.Error("the tab is still kept after the grace period")
	}
}

func TestCancelDetachDropsTheStoredTab(t *testing.T) {
	r, _ := newTestRegistry(t)
	result := r.Detach(newOrbits())

	r.CancelDetach("plex:2")

	if got := readOutcome(t, result); got != tablink.MoveErrorCanceled {
		t.Errorf("the detach ended with %v, want canceled", got)
	}

	if got, _, ok := r.ReadDetached("window-b", "plex:2"); ok {
		t.Errorf("ReadDetached returned %+v after CancelDetach", got)
	}
}

func TestReadDetachedReturnsTheTabToTheFirstReadingWindowOnly(t *testing.T) {
	r, _ := newTestRegistry(t)
	r.Detach(newOrbits())

	if _, _, ok := r.ReadDetached("window-b", "plex:2"); !ok {
		t.Fatal("the first window read no tab")
	}
	if got, _, ok := r.ReadDetached("window-c", "plex:2"); ok {
		t.Errorf("a second window read %+v", got)
	}
	if _, _, ok := r.ReadDetached("window-b", "plex:2"); !ok {
		t.Error("the first window read no tab the second time")
	}
}

func TestDetachEndsWhenTheReadingWindowAcceptsTheTab(t *testing.T) {
	r, _ := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:2", "Orbits")})
	result := r.Detach(newOrbits())
	detachID := readDetachID(r, "window-b", "plex:2")

	if got := r.Accept("window-c", "plex:2", detachID); got != tablink.MoveErrorTimeout {
		t.Errorf("Accept from a window that did not read the detach returned %v, want timeout", got)
	}
	writeTabs(r, "window-b", []tablink.Tab{plex("plex:2", "Orbits")})
	select {
	case outcome := <-result:
		t.Fatalf("the detach ended with %v before the new window accepted the tab", outcome)
	default:
	}
	if got := r.Accept("window-b", "plex:2", detachID); got != tablink.MoveErrorNone {
		t.Fatalf("Accept returned %v, want none", got)
	}

	if got := readOutcome(t, result); got != tablink.MoveErrorNone {
		t.Errorf("the detach ended with %v, want none", got)
	}
	if got := r.GetSnapshot().Tabs[0].WindowID; got != "window-b" {
		t.Errorf("plex:2 is in window %q, want window-b", got)
	}
}

func TestDetachOfAnUnknownTabEndsOnAccept(t *testing.T) {
	r, _ := newTestRegistry(t)
	settings := tablink.SavedTab{ID: "settings:1", Kind: "settings"}
	result := r.Detach(settings)

	if got := r.Accept("window-b", "settings:1", readDetachID(r, "window-b", "settings:1")); got != tablink.MoveErrorNone {
		t.Errorf("Accept returned %v, want none", got)
	}
	if got := readOutcome(t, result); got != tablink.MoveErrorNone {
		t.Errorf("the detach ended with %v, want none", got)
	}
}

func TestDetachEndsWithTimeoutAfterTheGracePeriod(t *testing.T) {
	r, clock := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:2", "Orbits")})
	result := r.Detach(newOrbits())

	clock.fireAll()

	if got := readOutcome(t, result); got != tablink.MoveErrorTimeout {
		t.Errorf("the detach ended with %v, want timeout", got)
	}
	if got := r.GetSnapshot().Tabs[0].WindowID; got != "window-a" {
		t.Errorf("plex:2 is in window %q, want window-a", got)
	}
}

func TestDetachEndsWhenTheReadingWindowStopsWatching(t *testing.T) {
	r, _ := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:2", "Orbits")})
	result := r.Detach(newOrbits())
	r.ReadDetached("window-b", "plex:2")
	watch := r.Watch("window-b")

	watch.Close()

	if got := readOutcome(t, result); got != tablink.MoveErrorWindowClosed {
		t.Errorf("the detach ended with %v, want window closed", got)
	}
}

// The source window closes before the new window accepts the tab, so the
// report of the new window takes the tab first.
func TestReportOfTheReadingWindowCompletesTheDetach(t *testing.T) {
	r, _ := newTestRegistry(t)
	source := r.Watch("window-a")
	r.WriteTabs(Window{ID: "window-a"}, []tablink.Tab{plex("plex:2", "Orbits")})
	result := r.Detach(newOrbits())
	detachID := readDetachID(r, "window-b", "plex:2")

	source.Close()
	writeTabs(r, "window-b", []tablink.Tab{plex("plex:2", "Orbits")})

	if got := r.Accept("window-b", "plex:2", detachID); got != tablink.MoveErrorNone {
		t.Errorf("Accept returned %v, want none", got)
	}
	if got := readOutcome(t, result); got != tablink.MoveErrorNone {
		t.Errorf("the detach ended with %v, want none", got)
	}
}

func TestDetachEndsAPendingMoveOfTheSameTab(t *testing.T) {
	r, _ := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:2", "Orbits")})
	writeTabs(r, "window-c", nil)
	moved := r.Move("window-a", "window-c", newOrbits())
	moveID := getMoveID(r, "plex:2")

	r.Detach(newOrbits())

	if got := readOutcome(t, moved); got != tablink.MoveErrorCanceled {
		t.Errorf("the move ended with %v, want canceled", got)
	}
	if got := r.Accept("window-c", "plex:2", moveID); got == tablink.MoveErrorNone {
		t.Error("window-c accepted a move that the detach ended")
	}
}

func TestDetachEndsWithCanceledOnAReportOfAnotherWindow(t *testing.T) {
	r, _ := newTestRegistry(t)
	source := r.Watch("window-a")
	r.WriteTabs(Window{ID: "window-a"}, []tablink.Tab{plex("plex:2", "Orbits")})
	result := r.Detach(newOrbits())
	readDetachID(r, "window-b", "plex:2")

	source.Close()
	writeTabs(r, "window-c", []tablink.Tab{plex("plex:2", "Orbits")})

	if got := readOutcome(t, result); got != tablink.MoveErrorCanceled {
		t.Errorf("the detach ended with %v, want canceled", got)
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
