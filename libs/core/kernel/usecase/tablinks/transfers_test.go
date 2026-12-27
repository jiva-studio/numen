package tablinks

import (
	"reflect"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/tablink"
)

func TestMoveChangesTheOwnerAfterAccept(t *testing.T) {
	r, _ := newTestRegistry(t)
	target := r.Watch("window-b")
	defer target.Close()
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "A"), plex("plex:2", "Orbits")})
	r.Link("plex:1", "plex:2")

	result := r.Move("window-a", "window-b", newOrbits())
	event := readEvent(t, target, isMoveFor("window-b"))
	if event.Move.Tab != newOrbits() {
		t.Fatalf("the target received %+v, want %+v", event.Move.Tab, newOrbits())
	}
	if got := r.GetSnapshot().Tabs[1].WindowID; got != "window-a" {
		t.Fatalf("plex:2 is in window %q before the target accepted it, want window-a", got)
	}

	if got := r.Accept("window-b", "plex:2", getMoveID(r, "plex:2")); got != tablink.MoveErrorNone {
		t.Fatalf("Accept returned %v, want none", got)
	}
	if got := readOutcome(t, result); got != tablink.MoveErrorNone {
		t.Errorf("the move ended with %v, want none", got)
	}
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "A")})

	got := r.GetSnapshot()
	if got.Tabs[1].WindowID != "window-b" {
		t.Errorf("plex:2 is in window %q, want window-b", got.Tabs[1].WindowID)
	}
	if want := [][]string{{"plex:1", "plex:2"}}; !reflect.DeepEqual(getGroupTabs(got), want) {
		t.Errorf("groups are %v, want %v", getGroupTabs(got), want)
	}
}

func TestMoveAndHighlightEventsAreForTheTargetWindowOnly(t *testing.T) {
	event := Event{Move: &MovedTab{WindowID: "window-b", Tab: newOrbits()}}
	if event.IsFor("window-a") || !event.IsFor("window-b") {
		t.Error("a move is for a window other than its target")
	}
	highlight := Event{Highlight: &Highlight{WindowID: "window-b", IsOn: true}}
	if highlight.IsFor("window-a") || !highlight.IsFor("window-b") {
		t.Error("a highlight is for a window other than its target")
	}
	if !(Event{Snapshot: &Snapshot{}}).IsFor("window-a") {
		t.Error("a snapshot is not for every window")
	}
}

func TestMoveIntoAWindowWithNoWatchReturnsWindowClosed(t *testing.T) {
	r, _ := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:2", "Orbits")})

	if got := readOutcome(t, r.Move("window-a", "window-b", newOrbits())); got != tablink.MoveErrorWindowClosed {
		t.Errorf("a move into a closed window ended with %v, want window closed", got)
	}
	if got := readOutcome(t, r.Move("window-a", "window-a", newOrbits())); got != tablink.MoveErrorWindowClosed {
		t.Errorf("a move into its own window ended with %v, want window closed", got)
	}
}

func TestMoveIntoAWindowEndsWhenItsWatchCloses(t *testing.T) {
	r, clock := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:2", "Orbits")})
	writeTabs(r, "window-b", []tablink.Tab{plex("plex:3", "Tides")})
	target := r.watches["window-b"]
	result := r.Move("window-a", "window-b", newOrbits())

	target.Close()

	if got := readOutcome(t, result); got != tablink.MoveErrorWindowClosed {
		t.Errorf("the move ended with %v before the grace period, want window closed", got)
	}
	if got := r.Accept("window-b", "plex:2", getMoveID(r, "plex:2")); got != tablink.MoveErrorTimeout {
		t.Errorf("a late Accept returned %v, want timeout", got)
	}
	if got := getTabIDs(r.GetSnapshot()); !reflect.DeepEqual(got, []string{"plex:2", "plex:3"}) {
		t.Errorf("tabs within the grace period are %v, want plex:2 and plex:3", got)
	}
	if got := r.GetSnapshot().Tabs[0].WindowID; got != "window-a" {
		t.Errorf("plex:2 is in window %q, want window-a", got)
	}
	clock.fireAll()
	if got := getTabIDs(r.GetSnapshot()); !reflect.DeepEqual(got, []string{"plex:2"}) {
		t.Errorf("tabs after the grace period are %v, want plex:2", got)
	}
}

func TestMoveReturnsTimeoutWithoutAccept(t *testing.T) {
	r, clock := newTestRegistry(t)
	target := r.Watch("window-b")
	defer target.Close()
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:2", "Orbits")})
	result := r.Move("window-a", "window-b", newOrbits())

	clock.fireAll()

	if got := readOutcome(t, result); got != tablink.MoveErrorTimeout {
		t.Errorf("the move ended with %v, want timeout", got)
	}
	if clock.pending[0].after != MoveTimeout {
		t.Errorf("the move waits %v, want %v", clock.pending[0].after, MoveTimeout)
	}
	if got := r.Accept("window-b", "plex:2", getMoveID(r, "plex:2")); got != tablink.MoveErrorTimeout {
		t.Errorf("a late Accept returned %v, want timeout", got)
	}
}

func TestTargetReportBeforeAcceptDoesNotChangeTheOwner(t *testing.T) {
	r, clock := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "A"), plex("plex:2", "Orbits")})
	r.Link("plex:1", "plex:2")
	writeTabs(r, "window-b", nil)
	result := r.Move("window-a", "window-b", newOrbits())

	writeTabs(r, "window-b", []tablink.Tab{plex("plex:2", "Orbits")})
	if got := r.GetSnapshot().Tabs[1].WindowID; got != "window-a" {
		t.Fatalf("plex:2 is in window %q before the target accepted it, want window-a", got)
	}
	clock.fireAll()
	writeTabs(r, "window-b", nil)

	if got := readOutcome(t, result); got != tablink.MoveErrorTimeout {
		t.Errorf("the move ended with %v, want timeout", got)
	}
	if len(r.GetSnapshot().Groups) != 1 {
		t.Errorf("the tab left its group after a move that did not complete")
	}
}

func TestTargetReportBeforeAcceptIsNoClaim(t *testing.T) {
	r, _ := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "A"), plex("plex:2", "Orbits")})
	source := r.watches["window-a"]
	writeTabs(r, "window-b", nil)
	r.Move("window-a", "window-b", newOrbits())
	writeTabs(r, "window-b", []tablink.Tab{plex("plex:2", "Orbits")})

	source.Close()

	if got := r.GetSnapshot().Tabs[1].WindowID; got != "window-a" {
		t.Errorf("plex:2 is in window %q after the source closed, want window-a", got)
	}
}

func TestStaleSourceReportAfterAcceptDoesNotChangeTheOwner(t *testing.T) {
	r, _ := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "A"), plex("plex:2", "Orbits")})
	r.Link("plex:1", "plex:2")
	writeTabs(r, "window-b", nil)
	r.Move("window-a", "window-b", newOrbits())
	r.Accept("window-b", "plex:2", getMoveID(r, "plex:2"))

	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "A"), plex("plex:2", "Orbits")})
	writeTabs(r, "window-b", []tablink.Tab{plex("plex:2", "Orbits")})
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "A")})

	got := r.GetSnapshot()
	if got.Tabs[1].WindowID != "window-b" {
		t.Errorf("plex:2 is in window %q, want window-b", got.Tabs[1].WindowID)
	}
	if len(got.Groups) != 1 {
		t.Errorf("groups are %+v, want the one group", got.Groups)
	}
}

func TestAcceptFromAnotherWindowIsIgnored(t *testing.T) {
	r, _ := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:2", "Orbits")})
	writeTabs(r, "window-b", nil)
	writeTabs(r, "window-c", nil)
	result := r.Move("window-a", "window-b", newOrbits())

	if got := r.Accept("window-c", "plex:2", getMoveID(r, "plex:2")); got != tablink.MoveErrorTimeout {
		t.Errorf("Accept from another window returned %v, want timeout", got)
	}
	select {
	case outcome := <-result:
		t.Errorf("the move ended with %v", outcome)
	default:
	}
}

func TestMoveOfAnUnknownTabCompletes(t *testing.T) {
	r, _ := newTestRegistry(t)
	writeTabs(r, "window-b", nil)
	settings := tablink.SavedTab{ID: "settings:1", Kind: "settings"}
	result := r.Move("window-a", "window-b", settings)

	if got := r.Accept("window-b", "settings:1", getMoveID(r, "settings:1")); got != tablink.MoveErrorNone {
		t.Fatalf("Accept returned %v, want none", got)
	}
	if got := readOutcome(t, result); got != tablink.MoveErrorNone {
		t.Errorf("the move ended with %v, want none", got)
	}
	if tabs := r.GetSnapshot().Tabs; len(tabs) != 0 {
		t.Errorf("tabs are %+v, want none", tabs)
	}
}

func TestHighlightIsSentToAWatchingWindowOnly(t *testing.T) {
	r, _ := newTestRegistry(t)
	target := r.Watch("window-b")
	defer target.Close()

	r.Highlight("window-c", true)
	r.Highlight("window-b", true)

	event := readEvent(t, target, func(e Event) bool { return e.Highlight != nil })
	if *event.Highlight != (Highlight{WindowID: "window-b", IsOn: true}) {
		t.Errorf("the highlight is %+v", *event.Highlight)
	}
}

func TestMoveRejectsATabOwnedByAnotherWindow(t *testing.T) {
	r, _ := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:2", "Orbits")})
	writeTabs(r, "window-b", []tablink.Tab{plex("plex:2", "Orbits")})
	writeTabs(r, "window-c", nil)

	if got := readOutcome(t, r.Move("window-b", "window-c", newOrbits())); got != tablink.MoveErrorNotOwner {
		t.Errorf("a move from a window that only claims the tab ended with %v, want not owner", got)
	}
	if got := r.GetSnapshot().Tabs[0].WindowID; got != "window-a" {
		t.Errorf("plex:2 is in window %q, want window-a", got)
	}
}

func TestAcceptOfAnOlderMoveDoesNotCompleteTheNewerMove(t *testing.T) {
	r, _ := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:2", "Orbits")})
	writeTabs(r, "window-b", nil)
	first := r.Move("window-a", "window-b", newOrbits())
	firstID := getMoveID(r, "plex:2")
	second := r.Move("window-a", "window-b", newOrbits())

	if got := r.Accept("window-b", "plex:2", firstID); got != tablink.MoveErrorTimeout {
		t.Errorf("Accept of the older move returned %v, want timeout", got)
	}
	if got := readOutcome(t, first); got != tablink.MoveErrorCanceled {
		t.Errorf("the older move ended with %v, want canceled", got)
	}
	if got := r.Accept("window-b", "plex:2", getMoveID(r, "plex:2")); got != tablink.MoveErrorNone {
		t.Errorf("Accept of the newer move returned %v, want none", got)
	}
	if got := readOutcome(t, second); got != tablink.MoveErrorNone {
		t.Errorf("the newer move ended with %v, want none", got)
	}
}

func TestAcceptRepeatedAfterTheMoveCompletedReturnsNone(t *testing.T) {
	r, clock := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:2", "Orbits")})
	writeTabs(r, "window-b", nil)
	r.Move("window-a", "window-b", newOrbits())
	moveID := getMoveID(r, "plex:2")
	r.Accept("window-b", "plex:2", moveID)

	if got := r.Accept("window-b", "plex:2", moveID); got != tablink.MoveErrorNone {
		t.Errorf("a repeated Accept returned %v, want none", got)
	}
	if got := r.Accept("window-c", "plex:2", moveID); got != tablink.MoveErrorTimeout {
		t.Errorf("an Accept from another window returned %v, want timeout", got)
	}
	clock.fireAll()
	if got := r.Accept("window-b", "plex:2", moveID); got != tablink.MoveErrorTimeout {
		t.Errorf("an Accept after the grace period returned %v, want timeout", got)
	}
}

func TestCancelMoveRejectsALaterAccept(t *testing.T) {
	r, _ := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:2", "Orbits")})
	writeTabs(r, "window-b", nil)
	result := r.Move("window-a", "window-b", newOrbits())
	moveID := getMoveID(r, "plex:2")

	r.CancelMove("plex:2", result)

	if got := readOutcome(t, result); got != tablink.MoveErrorCanceled {
		t.Errorf("the canceled move ended with %v, want canceled", got)
	}
	if got := r.Accept("window-b", "plex:2", moveID); got != tablink.MoveErrorTimeout {
		t.Errorf("Accept after cancel returned %v, want timeout", got)
	}
	if got := r.GetSnapshot().Tabs[0].WindowID; got != "window-a" {
		t.Errorf("plex:2 is in window %q, want window-a", got)
	}
}

func TestMoveEndsAPendingDetachOfTheSameTab(t *testing.T) {
	r, _ := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:2", "Orbits")})
	writeTabs(r, "window-c", nil)
	detached := r.Detach(newOrbits())
	detachID := readDetachID(r, "window-b", "plex:2")

	r.Move("window-a", "window-c", newOrbits())

	if got := readOutcome(t, detached); got != tablink.MoveErrorCanceled {
		t.Errorf("the detach ended with %v, want canceled", got)
	}
	if got := r.Accept("window-b", "plex:2", detachID); got == tablink.MoveErrorNone {
		t.Error("window-b accepted a detach that the move ended")
	}
}

func TestMoveEndsWithCanceledWhenTheTabOwnerChanges(t *testing.T) {
	r, _ := newTestRegistry(t)
	source := r.Watch("window-a")
	r.WriteTabs(Window{ID: "window-a"}, []tablink.Tab{plex("plex:2", "Orbits")})
	writeTabs(r, "window-t", nil)
	writeTabs(r, "window-c", []tablink.Tab{plex("plex:2", "Orbits")})
	result := r.Move("window-a", "window-t", newOrbits())
	moveID := getMoveID(r, "plex:2")

	source.Close()

	if got := readOutcome(t, result); got != tablink.MoveErrorCanceled {
		t.Errorf("the move ended with %v, want canceled", got)
	}
	if got := r.Accept("window-t", "plex:2", moveID); got == tablink.MoveErrorNone {
		t.Error("window-t accepted plex:2 after window-c took it")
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
