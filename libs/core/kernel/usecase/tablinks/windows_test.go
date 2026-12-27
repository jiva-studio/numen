package tablinks

import (
	"reflect"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/tablink"
)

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

func TestCloseOfLastWatchUnlinksWindowTabsAfterGracePeriod(t *testing.T) {
	r, clock := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "A"), plex("plex:2", "B")})
	watch := r.Watch("window-b")
	writeTabs(r, "window-b", []tablink.Tab{files("files:1", "Files")})
	r.Link("plex:1", "files:1")
	r.Link("plex:2", "files:1")

	watch.Close()
	if want := [][]string{{"plex:1", "files:1", "plex:2"}}; !reflect.DeepEqual(getGroupTabs(r.GetSnapshot()), want) {
		t.Fatalf("groups are %v before the grace period ended, want %v", getGroupTabs(r.GetSnapshot()), want)
	}
	clock.fireAll()

	got := r.GetSnapshot()
	if want := [][]string{{"plex:1", "plex:2"}}; !reflect.DeepEqual(getGroupTabs(got), want) {
		t.Errorf("groups are %v, want %v", getGroupTabs(got), want)
	}
	if want := []string{"plex:1", "plex:2"}; !reflect.DeepEqual(getTabIDs(got), want) {
		t.Errorf("tabs are %v, want %v", getTabIDs(got), want)
	}
}

func TestCloseKeepsTabsOfWindowWithAnotherWatch(t *testing.T) {
	r, _ := newTestRegistry(t)
	first := r.Watch("window-a")
	second := r.Watch("window-a")
	defer second.Close()
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "A"), plex("plex:2", "B")})
	r.Link("plex:1", "plex:2")

	first.Close()

	if len(r.GetSnapshot().Groups) != 1 {
		t.Errorf("groups are %+v, want the one group", r.GetSnapshot().Groups)
	}
}

func TestWatchStartsFromCurrentState(t *testing.T) {
	r, _ := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "A"), plex("plex:2", "B")})
	r.Link("plex:1", "plex:2")

	watch := r.Watch("window-b")
	defer watch.Close()

	if want := [][]string{{"plex:1", "plex:2"}}; !reflect.DeepEqual(getGroupTabs(watch.Initial), want) {
		t.Errorf("the first snapshot has groups %v, want %v", getGroupTabs(watch.Initial), want)
	}
	if want := []string{"plex:1", "plex:2"}; !reflect.DeepEqual(getTabIDs(watch.Initial), want) {
		t.Errorf("the first snapshot has tabs %v, want %v", getTabIDs(watch.Initial), want)
	}
}

func TestEveryWatchReceivesEachChangeAndSync(t *testing.T) {
	r, _ := newTestRegistry(t)
	first, second := r.Watch("window-a"), r.Watch("window-b")
	defer first.Close()
	defer second.Close()
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "A")})
	writeTabs(r, "window-b", []tablink.Tab{files("files:1", "Files")})
	r.Link("plex:1", "files:1")

	if !r.SyncPath("files:1", "notes/Orbits.md", "Orbits") {
		t.Fatal("a linked tab was not synced")
	}

	for name, watch := range map[string]*Watch{"first": first, "second": second} {
		snapshot := readUntilSync(t, watch)
		if want := [][]string{{"plex:1", "files:1"}}; !reflect.DeepEqual(getGroupTabs(snapshot.links), want) {
			t.Errorf("%s watch: groups are %v, want %v", name, getGroupTabs(snapshot.links), want)
		}
		want := PathSync{GroupID: snapshot.links.Groups[0].ID, SourceTabID: "files:1", Path: "notes/Orbits.md", Title: "Orbits"}
		if snapshot.sync != want {
			t.Errorf("%s watch: sync is %+v, want %+v", name, snapshot.sync, want)
		}
	}
}

func TestCancelEndsEveryWatchOfTheWindow(t *testing.T) {
	r, _ := newTestRegistry(t)
	mine, other := r.Watch("window-a"), r.Watch("window-b")
	defer mine.Close()
	defer other.Close()

	r.Cancel("window-a")
	r.Cancel("window-a")

	select {
	case <-mine.Stop:
	default:
		t.Error("the canceled watch is still open")
	}
	select {
	case <-other.Stop:
		t.Error("the watch of another window was canceled")
	default:
	}
}

func TestRemovalOfReloadedWindowKeepsTabsOfTheNewWindow(t *testing.T) {
	r, clock := newTestRegistry(t)
	old := r.Watch("window-old")
	r.WriteTabs(Window{ID: "window-old"}, []tablink.Tab{plex("plex:1", "A"), plex("plex:2", "B")})
	r.Link("plex:1", "plex:2")
	old.Close()
	reloaded := r.Watch("window-new")
	defer reloaded.Close()

	r.WriteTabs(Window{ID: "window-new"}, []tablink.Tab{plex("plex:1", "A"), plex("plex:2", "B")})
	clock.fireAll()

	if want := [][]string{{"plex:1", "plex:2"}}; !reflect.DeepEqual(getGroupTabs(r.GetSnapshot()), want) {
		t.Errorf("groups are %v, want %v", getGroupTabs(r.GetSnapshot()), want)
	}
}

func TestWatchDeliversSnapshotBeforeLaterSync(t *testing.T) {
	r, _ := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "A"), plex("plex:2", "B"), plex("plex:3", "C")})
	r.Link("plex:1", "plex:2")
	watch := r.Watch("window-b")
	defer watch.Close()

	r.SyncPath("plex:1", "first.md", "")
	r.Link("plex:1", "plex:3")
	r.SyncPath("plex:1", "second.md", "")

	isLinkReceived := false
	for {
		select {
		case event := <-watch.Events:
			if event.Snapshot != nil && reflect.DeepEqual(getGroupTabs(*event.Snapshot), [][]string{{"plex:1", "plex:2", "plex:3"}}) {
				isLinkReceived = true
			}
			if event.Sync != nil && event.Sync.Path == "second.md" {
				if !isLinkReceived {
					t.Fatal("the sync to second.md arrived before the snapshot that adds plex:3")
				}
				return
			}
		case <-time.After(5 * time.Second):
			t.Fatal("no sync to second.md arrived")
		}
	}
}

func TestReconnectKeepsLinksOfTheWindow(t *testing.T) {
	r, clock := newTestRegistry(t)
	first := r.Watch("window-a")
	r.WriteTabs(Window{ID: "window-a"}, []tablink.Tab{plex("plex:1", "A"), plex("plex:2", "B")})
	r.Link("plex:1", "plex:2")

	first.Close()
	second := r.Watch("window-a")
	defer second.Close()
	r.WriteTabs(Window{ID: "window-a"}, []tablink.Tab{plex("plex:1", "A"), plex("plex:2", "B")})
	clock.fireAll()

	if want := [][]string{{"plex:1", "plex:2"}}; !reflect.DeepEqual(getGroupTabs(r.GetSnapshot()), want) {
		t.Errorf("groups are %v, want %v", getGroupTabs(r.GetSnapshot()), want)
	}
}

func TestTabOfAWindowThatNeverWatchesIsUnlinkedAfterGracePeriod(t *testing.T) {
	r, clock := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "A"), plex("plex:2", "Orbits")})
	r.Link("plex:1", "plex:2")
	r.Detach(newOrbits())
	r.Accept("window-b", "plex:2", readDetachID(r, "window-b", "plex:2"))
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "A")})
	if len(r.GetSnapshot().Groups) != 1 {
		t.Fatalf("plex:2 left its group before the grace period of window-b ended")
	}

	clock.fireAll()

	got := r.GetSnapshot()
	if len(got.Groups) != 0 {
		t.Errorf("groups are %+v, want none", got.Groups)
	}
	if want := []string{"plex:1"}; !reflect.DeepEqual(getTabIDs(got), want) {
		t.Errorf("tabs are %v, want %v", getTabIDs(got), want)
	}
}

func TestClosingTheLastWatchRemovesTheWindow(t *testing.T) {
	r, _ := newTestRegistry(t)
	watch := r.Watch("window-b")
	r.WriteTabs(Window{ID: "window-b", TabCount: 1}, nil)

	watch.Close()

	if got := r.GetSnapshot().Windows; len(got) != 0 {
		t.Errorf("windows within the grace period are %+v, want none", got)
	}
	r.Watch("window-b")
	want := []Window{{ID: "window-b", TabCount: 1}}
	if got := r.GetSnapshot().Windows; !reflect.DeepEqual(got, want) {
		t.Errorf("windows after a new watch are %+v, want %+v", got, want)
	}
}

func TestNextWaitsForTheNextEventOfTheWindow(t *testing.T) {
	r, _ := newTestRegistry(t)
	mine, other := r.Watch("window-a"), r.Watch("window-b")
	defer mine.Close()
	defer other.Close()

	r.Highlight("window-b", true)
	r.Highlight("window-a", true)

	event, isOpen := mine.Next(t.Context())
	if !isOpen || event.Highlight == nil || event.Highlight.WindowID != "window-a" {
		t.Errorf("window-a was given %+v, %v, want the highlight of window-a", event, isOpen)
	}
}

func TestNextEndsWhenTheWatchIsCanceled(t *testing.T) {
	r, _ := newTestRegistry(t)
	watch := r.Watch("window-a")
	defer watch.Close()

	r.Cancel("window-a")

	if _, isOpen := watch.Next(t.Context()); isOpen {
		t.Error("a canceled watch was given an event")
	}
}
