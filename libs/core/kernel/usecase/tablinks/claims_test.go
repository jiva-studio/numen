package tablinks

import (
	"reflect"
	"strconv"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/tablink"
)

func TestAClaimedTabMovesOnlyWhenItsOwnWindowCloses(t *testing.T) {
	r, _ := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "Tides")})
	writeTabs(r, "window-c", []tablink.Tab{plex("plex:2", "Orbits")})
	writeTabs(r, "window-b", []tablink.Tab{plex("plex:1", "Tides"), plex("plex:2", "Orbits")})

	r.watches["window-a"].Close()
	afterA := r.GetSnapshot()
	r.watches["window-c"].Close()
	afterC := r.GetSnapshot()

	if one, two := getOwner(afterA, "plex:1"), getOwner(afterA, "plex:2"); one != "window-b" || two != "window-c" {
		t.Errorf("after window-a closed: plex:1 in %q and plex:2 in %q, want window-b and window-c", one, two)
	}
	if got := getOwner(afterC, "plex:2"); got != "window-b" {
		t.Errorf("after window-c closed: plex:2 in %q, want window-b", got)
	}
}

func TestTabsMovedByClaimsAreDroppedWithTheWindowThatClaimedThem(t *testing.T) {
	r, clock := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "Tides")})
	writeTabs(r, "window-b", []tablink.Tab{plex("plex:1", "Tides")})
	r.watches["window-a"].Close()

	r.watches["window-b"].Close()
	clock.fireAll()

	if got := getTabIDs(r.GetSnapshot()); len(got) != 0 {
		t.Errorf("tabs are %v, want none after window-b was removed", got)
	}
}

func TestAClaimMovesItsTabOnce(t *testing.T) {
	r, _ := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:2", "Orbits")})
	writeTabs(r, "window-b", []tablink.Tab{plex("plex:2", "Orbits")})
	writeTabs(r, "window-d", nil)
	r.watches["window-a"].Close()
	r.Move("window-b", "window-d", newOrbits())
	if got := r.Accept("window-d", "plex:2", getMoveID(r, "plex:2")); got != tablink.MoveErrorNone {
		t.Fatalf("Accept returned %v, want none", got)
	}

	r.watches["window-d"].Close()

	if got := getOwner(r.GetSnapshot(), "plex:2"); got != "window-d" {
		t.Errorf("plex:2 is in %q, want window-d", got)
	}
}

func TestATabOnAMoveToAnotherWindowIsClaimed(t *testing.T) {
	r, _ := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:2", "Orbits")})
	writeTabs(r, "window-d", nil)
	result := r.Move("window-a", "window-d", newOrbits())
	writeTabs(r, "window-b", []tablink.Tab{plex("plex:2", "Orbits")})

	r.watches["window-a"].Close()

	if got := getOwner(r.GetSnapshot(), "plex:2"); got != "window-b" {
		t.Errorf("plex:2 is in %q, want window-b", got)
	}
	if got := readOutcome(t, result); got != tablink.MoveErrorCanceled {
		t.Errorf("the move ended with %v, want canceled", got)
	}
}

func TestATabOnADetachIntoTheReportingWindowIsNotClaimed(t *testing.T) {
	r, _ := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:2", "Orbits")})
	r.Detach(newOrbits())
	readDetachID(r, "window-b", "plex:2")
	writeTabs(r, "window-b", []tablink.Tab{plex("plex:2", "Orbits")})

	r.watches["window-a"].Close()

	if got := getOwner(r.GetSnapshot(), "plex:2"); got != "window-a" {
		t.Errorf("plex:2 is in %q, want window-a until window-b accepts it", got)
	}
}

func TestATabTakenFromAClosedWindowDropsOnlyTheGroupMatesLeftInThatWindow(t *testing.T) {
	r, _ := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:x", "X"), plex("plex:z", "Z")})
	writeTabs(r, "window-c", []tablink.Tab{plex("plex:y", "Y")})
	r.Link("plex:x", "plex:y")
	r.Link("plex:x", "plex:z")
	r.watches["window-a"].Close()

	writeTabs(r, "window-b", []tablink.Tab{plex("plex:x", "X")})

	snapshot := r.GetSnapshot()
	if got, want := getTabIDs(snapshot), []string{"plex:x", "plex:y"}; !reflect.DeepEqual(got, want) {
		t.Errorf("tabs are %v, want %v", got, want)
	}
	if got, want := getGroupTabs(snapshot), [][]string{{"plex:x", "plex:y"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("groups are %v, want %v", got, want)
	}
}

func TestUnlinkedTabsTakenFromAClosedWindowDoNotKeepItsGroupMates(t *testing.T) {
	r, _ := newTestRegistry(t)
	tabs := []tablink.Tab{plex("plex:x", "X"), plex("plex:z", "Z")}
	for i := range 4 {
		tabs = append(tabs, plex("plex:u"+strconv.Itoa(i), "U"))
	}
	writeTabs(r, "window-a", tabs)
	r.Link("plex:x", "plex:z")
	r.watches["window-a"].Close()

	reported := []tablink.Tab{plex("plex:x", "X")}
	for i := range 4 {
		reported = append(reported, plex("plex:u"+strconv.Itoa(i), "U"))
	}
	writeTabs(r, "window-b", reported)

	for _, id := range getTabIDs(r.GetSnapshot()) {
		if id == "plex:z" {
			t.Error("plex:z is kept, want it dropped with window-a")
		}
	}
}
