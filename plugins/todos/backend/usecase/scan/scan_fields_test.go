package scan

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/jiva-studio/numen/plugins/todos/backend/filter"
	"github.com/jiva-studio/numen/plugins/todos/backend/index"
	"github.com/jiva-studio/numen/plugins/todos/backend/todo"
)

func formatCounts(counts []index.FieldCount) []string {
	out := []string{}
	for _, one := range counts {
		out = append(out, fmt.Sprintf("%s=%d", one.Name, one.Count))
	}
	return out
}

func TestListFieldsCountsProjectsAndContextsAndFollowsAddChangeAndRemoveOfANote(t *testing.T) {
	f := newFixture(map[string]string{
		"a.md": "- [ ] one +home @phone\n- [ ] two +home +work\n",
		"b.md": "- [ ] three +work @phone @desk\n",
	})
	f.scan(t)

	got := f.index.ListFields()
	if want := []string{"home=2", "work=2"}; !reflect.DeepEqual(formatCounts(got.Projects), want) {
		t.Errorf("projects = %v, want %v", formatCounts(got.Projects), want)
	}
	if want := []string{"phone=2", "desk=1"}; !reflect.DeepEqual(formatCounts(got.Contexts), want) {
		t.Errorf("contexts = %v, want %v", formatCounts(got.Contexts), want)
	}

	f.vault.WriteFile("a.md", "- [ ] one +garden\n")
	f.vault.WriteFile("c.md", "- [ ] four +garden @phone\n")
	f.refresh(t, "a.md", "c.md")
	got = f.index.ListFields()
	if want := []string{"garden=2", "work=1"}; !reflect.DeepEqual(formatCounts(got.Projects), want) {
		t.Errorf("projects after change = %v, want %v", formatCounts(got.Projects), want)
	}
	if want := []string{"phone=2", "desk=1"}; !reflect.DeepEqual(formatCounts(got.Contexts), want) {
		t.Errorf("contexts after change = %v, want %v", formatCounts(got.Contexts), want)
	}

	f.vault.Remove("b.md")
	f.refresh(t, "b.md")
	got = f.index.ListFields()
	if want := []string{"garden=2"}; !reflect.DeepEqual(formatCounts(got.Projects), want) {
		t.Errorf("projects after remove = %v, want %v", formatCounts(got.Projects), want)
	}
	if want := []string{"phone=1"}; !reflect.DeepEqual(formatCounts(got.Contexts), want) {
		t.Errorf("contexts after remove = %v, want %v", formatCounts(got.Contexts), want)
	}
}

func TestListFieldsOrdersTiesByNameAndKeepsTheMostUsedTwoHundred(t *testing.T) {
	var body strings.Builder
	for n := range 205 {
		fmt.Fprintf(&body, "- [ ] task +p%03d\n", n)
	}
	body.WriteString("- [ ] again +p204\n")
	f := newFixture(map[string]string{"a.md": body.String()})
	f.scan(t)

	got := f.index.ListFields().Projects

	if len(got) != 200 {
		t.Fatalf("projects = %d, want 200", len(got))
	}
	if got[0].Name != "p204" || got[0].Count != 2 || got[1].Name != "p000" || got[199].Name != "p198" {
		t.Errorf("order = %v ... %v", got[:2], got[199])
	}
}

func TestListFieldsDropsTheCountsOfANoteThatIsRenamedAwayAndStaysTheSameWhenItMoves(t *testing.T) {
	f := newFixture(map[string]string{"old.md": "- [ ] moved +home"})
	f.scan(t)

	f.vault.Remove("old.md")
	f.vault.WriteFile("new.md", "- [ ] moved +home")
	if err := f.index.Refresh(t.Context(), []string{"new.md"}, []index.Rename{{From: "old.md", To: "new.md"}}); err != nil {
		t.Fatal(err)
	}

	if got, want := formatCounts(f.index.ListFields().Projects), []string{"home=1"}; !reflect.DeepEqual(got, want) {
		t.Errorf("projects = %v, want %v", got, want)
	}
}

func TestRenameOverAnEntryDropsItsCounts(t *testing.T) {
	f := newFixture(map[string]string{"a.md": "- [ ] one +alpha\n", "b.md": "- [ ] two +beta\n"})
	f.scan(t)

	f.vault.Remove("a.md")
	f.vault.WriteFile("b.md", "- [ ] one +alpha\n")
	if err := f.index.Refresh(t.Context(), []string{"b.md"}, []index.Rename{{From: "a.md", To: "b.md"}}); err != nil {
		t.Fatal(err)
	}

	if got, want := formatCounts(f.index.ListFields().Projects), []string{"alpha=1"}; !reflect.DeepEqual(got, want) {
		t.Errorf("projects after a.md moved over b.md = %v, want %v", got, want)
	}
	if got, want := texts(f.list()), []string{"b.md: one"}; !reflect.DeepEqual(got, want) {
		t.Errorf("tasks after a.md moved over b.md = %v, want %v", got, want)
	}
}

func TestRenameIntoAnIgnoredFolderDropsTheTasks(t *testing.T) {
	f := newFixture(map[string]string{"Draft.md": "- [ ] outline +book\n", "Daily.md": "- [ ] call mom\n"})
	f.scan(t)
	if err := f.index.SetIgnoredFolders(t.Context(), []string{"templates"}); err != nil {
		t.Fatal(err)
	}

	f.vault.Remove("Draft.md")
	f.vault.WriteFile("templates/Draft.md", "- [ ] outline +book\n")
	renames := []index.Rename{{From: "Draft.md", To: "templates/Draft.md"}}
	if err := f.index.Refresh(t.Context(), []string{"templates/Draft.md"}, renames); err != nil {
		t.Fatal(err)
	}

	if got, want := texts(f.list()), []string{"Daily.md: call mom"}; !reflect.DeepEqual(got, want) {
		t.Errorf("tasks after Draft.md moved into the ignored folder = %v, want %v", got, want)
	}
	if got := formatCounts(f.index.ListFields().Projects); len(got) != 0 {
		t.Errorf("projects after Draft.md moved into the ignored folder = %v, want none", got)
	}
}

func TestListPathsDuringRenames(t *testing.T) {
	f := newFixture(map[string]string{"a.md": "- [ ] one\n- [ ] two\n- [ ] three\n"})
	f.scan(t)

	done := make(chan struct{})
	var wrong []string
	var wg sync.WaitGroup
	wg.Go(func() {
		for {
			select {
			case <-done:
				return
			default:
			}
			for _, path := range f.index.ListPaths(today, filter.Filter{Path: "b.md"}).Paths {
				if path != "b.md" {
					wrong = append(wrong, path)
				}
			}
		}
	})
	from, to := "a.md", "b.md"
	for range 500 {
		if err := f.index.Refresh(t.Context(), nil, []index.Rename{{From: from, To: to}}); err != nil {
			t.Error(err)
			break
		}
		from, to = to, from
	}
	close(done)
	wg.Wait()

	if len(wrong) > 0 {
		t.Errorf("ListPaths with filter path b.md returned other notes %d times, first %q", len(wrong), wrong[0])
	}
}

func TestListPathsReturnsTheSortedNotesWithATaskTheFilterAccepts(t *testing.T) {
	f := newFixture(map[string]string{
		"b.md": "- [ ] one due:2026-11-10\n",
		"a.md": "- [ ] two due:2026-11-10\n- [ ] three\n",
		"c.md": "- [x] four\n",
		"d.md": "- [ ] five due:2026-12-01\n",
	})
	before := f.index.ListPaths("2026-11-14", filter.Filter{Due: filter.DueOverdue})
	f.scan(t)

	overdue := f.index.ListPaths("2026-11-14", filter.Filter{Due: filter.DueOverdue})
	done := f.index.ListPaths("2026-11-14", filter.Filter{Status: []todo.Status{todo.StatusDone}})

	if before.IsReady || len(before.Paths) != 0 {
		t.Errorf("before the scan = %+v, want no paths and not ready", before)
	}
	if !overdue.IsReady || !slices.Equal(overdue.Paths, []string{"a.md", "b.md"}) {
		t.Errorf("overdue = %+v, want a.md and b.md", overdue)
	}
	if !slices.Equal(done.Paths, []string{"c.md"}) {
		t.Errorf("done = %+v, want c.md", done)
	}
}

func TestTheGroupsOfTheSummaryAreDisjointAndMatchTheListsOfTheirFilters(t *testing.T) {
	f := newFixture(map[string]string{
		"a.md": "- [ ] yesterday due:2026-11-13\n- [ ] now due:2026-11-14\n- [ ] tomorrow due:2026-11-15\n- [ ] in six days due:2026-11-20\n",
		"b.md": "- [ ] in seven days due:2026-11-21\n- [ ] in eight days due:2026-11-22\n- [ ] floating\n- [x] finished due:2026-11-15\n- [x] finished today due:2026-11-14\n",
	})
	f.scan(t)

	groups := map[string]filter.DueFilter{
		"overdue":       filter.DueOverdue,
		"today":         filter.DueToday,
		"nextSevenDays": filter.DueNextSevenDays,
		"noDate":        filter.DueNone,
	}
	want := map[string][]string{
		"overdue":       {"a.md: yesterday"},
		"today":         {"a.md: now"},
		"nextSevenDays": {"a.md: tomorrow", "a.md: in six days"},
		"noDate":        {"b.md: floating"},
	}
	for name, due := range groups {
		got := texts(f.list(filter.Filter{Due: due}))
		if !reflect.DeepEqual(got, want[name]) {
			t.Errorf("%s = %v, want %v", name, got, want[name])
		}
	}
	got := f.index.Summarize(today)
	if got.OverdueCount != 1 || got.TodayCount != 1 || got.NextSevenDaysCount != 2 || got.NoDateCount != 1 {
		t.Errorf("summary = %+v, want overdue 1, today 1, next seven days 2, no date 1", got)
	}
}

func TestMatchPathsKeepsTheAskedOrderAndDropsNotesWithNoAcceptedTask(t *testing.T) {
	f := newFixture(map[string]string{
		"b.md": "- [ ] one due:2026-11-10\n",
		"a.md": "- [ ] two\n",
		"c.md": "- [x] four due:2026-11-10\n",
	})
	f.scan(t)

	got := f.index.MatchPaths("2026-11-14", filter.Filter{Due: filter.DueOverdue}, []string{"c.md", "b.md", "a.md", "gone.md", "b.md"})

	if want := []string{"b.md", "b.md"}; !got.IsReady || !slices.Equal(got.Paths, want) {
		t.Errorf("MatchPaths = %+v, want %v", got, want)
	}
	if !f.index.GetState().IsReady {
		t.Error("index state should remain accessible and ready after MatchPaths")
	}
}
