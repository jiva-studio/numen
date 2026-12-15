package tablinks

import (
	"reflect"
	"slices"
	"strconv"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/tablink"
)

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

func TestTheColorsOfFiveGroupsRunFromOneToFourAndStartAgain(t *testing.T) {
	r, _ := newTestRegistry(t)
	var tabs []tablink.Tab
	for i := range 10 {
		tabs = append(tabs, plex("plex:"+strconv.Itoa(i), "Orbits"))
	}
	writeTabs(r, "window-a", tabs)

	for i := 0; i < 10; i += 2 {
		r.Link("plex:"+strconv.Itoa(i), "plex:"+strconv.Itoa(i+1))
	}

	var colors []int
	for _, group := range r.GetSnapshot().Groups {
		colors = append(colors, group.ColorIndex)
	}
	if want := []int{1, 2, 3, 4, 1}; !slices.Equal(colors, want) {
		t.Errorf("colors are %v, want %v", colors, want)
	}
}

func TestLinkIgnoresAnUnreportedSourceTab(t *testing.T) {
	r, _ := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "Orbits")})

	r.Link("plex:ghost", "plex:1")

	if groups := r.GetSnapshot().Groups; len(groups) != 0 {
		t.Errorf("groups are %+v, want none", groups)
	}
}

func TestLinkingTwoTabsOfOneGroupPublishesNothing(t *testing.T) {
	r, _ := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "Orbits"), plex("plex:2", "Tides")})
	r.Link("plex:1", "plex:2")
	observer := r.Watch("window-o")
	defer observer.Close()

	r.Link("plex:2", "plex:1")

	if got := countSnapshots(observer); got != 0 {
		t.Errorf("%d snapshots were published, want none", got)
	}
}

func TestUnlinkPublishesASnapshotOnlyForALinkedTab(t *testing.T) {
	r, _ := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "Orbits"), plex("plex:2", "Tides")})
	r.Link("plex:1", "plex:2")
	observer := r.Watch("window-o")
	defer observer.Close()

	r.Unlink("plex:1")
	linked := countSnapshots(observer)
	r.Unlink("plex:1")
	unlinked := countSnapshots(observer)

	if linked != 1 || unlinked != 0 {
		t.Errorf("snapshots published = %d for a linked tab and %d for an unlinked one, want 1 and 0", linked, unlinked)
	}
}

func TestUnlinkingATabOfOneGroupKeepsTheOtherGroups(t *testing.T) {
	r, _ := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "A"), plex("plex:2", "B"), plex("plex:3", "C"), plex("plex:4", "D")})
	r.Link("plex:1", "plex:2")
	r.Link("plex:3", "plex:4")

	r.Unlink("plex:1")

	if got, want := getGroupTabs(r.GetSnapshot()), [][]string{{"plex:3", "plex:4"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("groups are %v, want %v", got, want)
	}
}

func TestASnapshotKeepsItsGroupsWhenATabIsUnlinkedLater(t *testing.T) {
	r, _ := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "A"), plex("plex:2", "B"), plex("plex:3", "C")})
	r.Link("plex:1", "plex:2")
	r.Link("plex:1", "plex:3")
	earlier := r.GetSnapshot()

	r.Unlink("plex:1")

	if got, want := getGroupTabs(earlier), [][]string{{"plex:1", "plex:2", "plex:3"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("the earlier snapshot has groups %v, want %v", got, want)
	}
}
