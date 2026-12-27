package tablinks

import (
	"reflect"
	"slices"
	"strconv"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/tablink"
)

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

func TestLinkGroupsTabsOfTwoWindows(t *testing.T) {
	r, _ := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "Orbits")})
	writeTabs(r, "window-b", []tablink.Tab{files("files:1", "Files")})

	r.Link("plex:1", "files:1")

	got := r.GetSnapshot()
	if want := [][]string{{"plex:1", "files:1"}}; !reflect.DeepEqual(getGroupTabs(got), want) {
		t.Fatalf("groups are %v, want %v", getGroupTabs(got), want)
	}
	if got.Groups[0].ColorIndex != 1 {
		t.Errorf("the first group has color %d, want 1", got.Groups[0].ColorIndex)
	}
	if got.Tabs[1].WindowID != "window-b" {
		t.Errorf("files:1 is in window %q, want window-b", got.Tabs[1].WindowID)
	}
}

func TestLinkIgnoresUnreportedTab(t *testing.T) {
	r, _ := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "Orbits")})

	r.Link("plex:1", "plex:ghost")
	r.Link("plex:ghost", "plex:1")
	r.Link("plex:1", "plex:1")

	if groups := r.GetSnapshot().Groups; len(groups) != 0 {
		t.Errorf("groups are %+v, want none", groups)
	}
}

func TestLinkAddsTabToGroupOfEitherSide(t *testing.T) {
	r, _ := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "A"), plex("plex:2", "B"), plex("plex:3", "C"), plex("plex:4", "D")})

	r.Link("plex:1", "plex:2")
	r.Link("plex:1", "plex:3")
	r.Link("plex:4", "plex:2")

	if want := [][]string{{"plex:1", "plex:2", "plex:3", "plex:4"}}; !reflect.DeepEqual(getGroupTabs(r.GetSnapshot()), want) {
		t.Errorf("groups are %v, want %v", getGroupTabs(r.GetSnapshot()), want)
	}
}

func TestLinkMergesTwoGroups(t *testing.T) {
	r, _ := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "A"), plex("plex:2", "B")})
	writeTabs(r, "window-b", []tablink.Tab{plex("plex:3", "C"), plex("plex:4", "D")})
	r.Link("plex:1", "plex:2")
	r.Link("plex:3", "plex:4")
	if colors := []int{r.GetSnapshot().Groups[0].ColorIndex, r.GetSnapshot().Groups[1].ColorIndex}; !reflect.DeepEqual(colors, []int{1, 2}) {
		t.Fatalf("the two groups have colors %v, want [1 2]", colors)
	}

	r.Link("plex:2", "plex:3")

	got := r.GetSnapshot()
	if want := [][]string{{"plex:1", "plex:2", "plex:3", "plex:4"}}; !reflect.DeepEqual(getGroupTabs(got), want) {
		t.Fatalf("groups are %v, want %v", getGroupTabs(got), want)
	}
	if got.Groups[0].ColorIndex != 1 {
		t.Errorf("the merged group has color %d, want the source group's 1", got.Groups[0].ColorIndex)
	}
}

func TestUnlinkDeletesGroupWithOneTabLeft(t *testing.T) {
	r, _ := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "A"), plex("plex:2", "B"), plex("plex:3", "C")})
	r.Link("plex:1", "plex:2")
	r.Link("plex:1", "plex:3")

	r.Unlink("plex:3")
	if want := [][]string{{"plex:1", "plex:2"}}; !reflect.DeepEqual(getGroupTabs(r.GetSnapshot()), want) {
		t.Fatalf("groups are %v, want %v", getGroupTabs(r.GetSnapshot()), want)
	}

	r.Unlink("plex:1")
	if groups := r.GetSnapshot().Groups; len(groups) != 0 {
		t.Errorf("groups are %+v, want none", groups)
	}
}

func TestWriteTabsUnlinksTabMissingFromReport(t *testing.T) {
	r, _ := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "A"), plex("plex:2", "B")})
	r.Link("plex:1", "plex:2")

	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "A")})

	got := r.GetSnapshot()
	if len(got.Groups) != 0 {
		t.Errorf("groups are %+v, want none", got.Groups)
	}
	if want := []string{"plex:1"}; !reflect.DeepEqual(getTabIDs(got), want) {
		t.Errorf("tabs are %v, want %v", getTabIDs(got), want)
	}
}

func TestSnapshotCarriesTheGroupPath(t *testing.T) {
	r, _ := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "A"), plex("plex:2", "B")})
	r.Link("plex:1", "plex:2")
	if group := r.GetSnapshot().Groups[0]; group.Path != "" || group.Title != "" {
		t.Fatalf("a group with no sync has path %q and title %q, want none", group.Path, group.Title)
	}

	r.SyncPath("plex:2", "notes/Tides.md", "Tides")

	reconnected := r.Watch("window-b")
	defer reconnected.Close()
	group := reconnected.Initial.Groups[0]
	if group.Path != "notes/Tides.md" || group.Title != "Tides" {
		t.Errorf("the first snapshot has path %q and title %q, want notes/Tides.md and Tides", group.Path, group.Title)
	}
}

func TestLinkMergesTwoGroupsOnTheSourcePath(t *testing.T) {
	r, _ := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "A"), plex("plex:2", "B"), plex("plex:3", "C"), plex("plex:4", "D")})
	r.Link("plex:1", "plex:2")
	r.Link("plex:3", "plex:4")
	r.SyncPath("plex:3", "notes/Orbits.md", "Orbits")

	r.Link("plex:1", "plex:3")

	group := r.GetSnapshot().Groups[0]
	if group.Path != "notes/Orbits.md" || group.Title != "Orbits" {
		t.Errorf("the merged group has path %q and title %q, want the synced notes/Orbits.md", group.Path, group.Title)
	}
}

func TestReloadedWindowDropsGroupMatesItDoesNotReport(t *testing.T) {
	r, _ := newTestRegistry(t)
	closed := r.Watch("window-a")
	writeTabs(r, "window-a", []tablink.Tab{files("files:1", "Files"), plex("note:1", "A")})
	r.Link("files:1", "note:1")
	closed.Close()
	live := r.Watch("window-b")
	defer live.Close()
	writeTabs(r, "window-b", []tablink.Tab{files("files:2", "Files"), plex("note:1", "A")})
	r.Link("files:2", "note:1")
	if want := [][]string{{"files:2", "note:1"}}; !reflect.DeepEqual(getGroupTabs(r.GetSnapshot()), want) {
		t.Fatalf("groups are %v after the link, want %v", getGroupTabs(r.GetSnapshot()), want)
	}

	writeTabs(r, "window-b", []tablink.Tab{files("files:2", "Files")})

	if got := getGroupTabs(r.GetSnapshot()); len(got) != 0 {
		t.Errorf("groups are %v after the linked tab closed, want none", got)
	}
}
