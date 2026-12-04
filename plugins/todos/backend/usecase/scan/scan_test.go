package scan

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/plugins/todos/backend/filter"
	"github.com/jiva-studio/numen/plugins/todos/backend/index"
	"github.com/jiva-studio/numen/plugins/todos/backend/ports"
	"github.com/jiva-studio/numen/plugins/todos/backend/todo"
	"github.com/jiva-studio/numen/plugins/todos/backend/usecase/query"
)

const today = "2026-11-14"

// reader is the vault of the test with the reads counted, and optionally held until released.
type reader struct {
	*hosttest.Vault
	mu         sync.Mutex
	reads      map[string]int
	inFlight   int
	mostAtOnce int
	entered    chan string
	release    chan struct{}
}

func newReader(vault *hosttest.Vault) *reader {
	return &reader{Vault: vault, reads: map[string]int{}}
}

func (r *reader) Read(ctx context.Context, path string) ([]byte, domain.FileStat, error) {
	r.mu.Lock()
	r.reads[path]++
	r.inFlight++
	r.mostAtOnce = max(r.mostAtOnce, r.inFlight)
	entered, release := r.entered, r.release
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		r.inFlight--
		r.mu.Unlock()
	}()
	if entered != nil {
		entered <- path
		<-release
	}
	for range 50 {
		runtime.Gosched()
	}
	return r.Vault.Read(ctx, path)
}

func (r *reader) readsOf(path string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.reads[path]
}

// parser is todo.ParseNote with the calls counted.
type parser struct {
	mu    sync.Mutex
	calls int
}

func (p *parser) parse(raw []byte) ([]todo.Task, error) {
	p.mu.Lock()
	p.calls++
	p.mu.Unlock()
	return todo.ParseNote(raw)
}

func (p *parser) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.calls
}

// tasks is the index with the scanner that fills it and the queries that read it.
type tasks struct {
	*index.Index
	*index.Revision
	*Scanner
	*query.Query
}

func newTasks(files ports.FileReader, notes ports.NoteLister, front ports.Frontmatter, parse ParseFunc) *tasks {
	store := index.New()
	revision := index.NewRevision(nil)
	return &tasks{
		Index: store, Revision: revision,
		Scanner: New(Sources{Files: files, Notes: notes, Front: front, Parse: parse}, store, revision),
		Query: query.New(store, revision),
	}
}

type fixture struct {
	vault  *hosttest.Vault
	reader *reader
	parser *parser
	index  *tasks
}

func newFixture(notes map[string]string) *fixture {
	vault := hosttest.New("notes")
	for path, text := range notes {
		vault.WriteFile(path, text)
	}
	files := newReader(vault)
	counted := new(parser)
	return &fixture{vault: vault, reader: files, parser: counted, index: newTasks(files, vault, vault, counted.parse)}
}

func (f *fixture) scan(t *testing.T) {
	t.Helper()
	if err := f.index.Scan(t.Context()); err != nil {
		t.Fatalf("Scan: %v", err)
	}
}

func (f *fixture) refresh(t *testing.T, paths ...string) {
	t.Helper()
	if err := f.index.Refresh(t.Context(), paths, nil); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
}

func texts(listing query.TaskList) []string {
	out := []string{}
	for _, task := range listing.Tasks {
		out = append(out, task.Path+": "+task.Text)
	}
	return out
}

func (f *fixture) list(filters ...filter.Filter) query.TaskList {
	chosen := filter.Filter{}
	if len(filters) > 0 {
		chosen = filters[0]
	}
	return f.index.List(today, chosen, 1000)
}

func TestScanIndexesTheTasksOfEveryPlainNoteWithItsPath(t *testing.T) {
	f := newFixture(map[string]string{
		"Daily.md":         "- [ ] call mom\n",
		"Projects/Home.md": "intro\n- [ ] fix the tap due:2026-11-20\n",
		"Empty.md":         "nothing to do",
	})

	f.scan(t)

	want := []string{"Projects/Home.md: fix the tap", "Daily.md: call mom"}
	if got := texts(f.list()); !reflect.DeepEqual(got, want) {
		t.Errorf("tasks = %v, want %v", got, want)
	}
	if tasks := f.list().Tasks; len(tasks) == 0 || tasks[0].Line != 2 || tasks[0].Due != "2026-11-20" {
		t.Errorf("tasks = %+v, want the first at line 2 due 2026-11-20", tasks)
	}
}

func TestAScanOfANewIndexReturnsTheSameTasks(t *testing.T) {
	f := newFixture(map[string]string{"a.md": "- [ ] one\n- [x] two\n", "b.md": "- [ ] three +p @c (A)"})
	f.scan(t)

	again := newTasks(f.reader, f.vault, f.vault, todo.ParseNote)
	if err := again.Scan(t.Context()); err != nil {
		t.Fatal(err)
	}

	all := filter.Filter{Status: []todo.Status{todo.StatusOpen, todo.StatusDone, todo.StatusOther}}
	if got, want := again.List(today, all, 100).Tasks, f.index.List(today, all, 100).Tasks; !reflect.DeepEqual(got, want) || len(got) != 3 {
		t.Errorf("second index = %+v, first index = %+v", got, want)
	}
}

func TestSummarizeCountsOpenTasksOverdueDueTodayAndWithNoDate(t *testing.T) {
	f := newFixture(map[string]string{
		"a.md": "- [ ] late due:2026-11-01\n- [ ] late too due:2026-11-13\n- [ ] now due:2026-11-14\n- [ ] soon due:2026-11-16\n- [ ] later due:2026-11-30\n",
		"b.md": "- [ ] floating\n- [x] finished due:2026-11-01\n- [x] finished too\n- [ ] bad due:2026-02-30\n",
	})
	f.scan(t)

	got := f.index.Summarize(today)

	want := query.Summary{IsReady: true, OverdueCount: 2, TodayCount: 1, NextSevenDaysCount: 1, NoDateCount: 2, UnreadableCount: 0}
	if got != want {
		t.Errorf("summary = %+v, want %+v", got, want)
	}
}

func TestANoteWithAnUnclosedFrontmatterIsCountedAsUnreadableAndHasNoTasks(t *testing.T) {
	f := newFixture(map[string]string{"bad.md": "---\ntitle: x\n- [ ] hidden\n", "good.md": "- [ ] shown"})

	f.scan(t)

	if got := texts(f.list()); !reflect.DeepEqual(got, []string{"good.md: shown"}) {
		t.Errorf("tasks = %v", got)
	}
	if got := f.index.Summarize(today).UnreadableCount; got != 1 {
		t.Errorf("unreadable = %d, want 1", got)
	}
}

func TestANoteThatFailsToReadIsCountedAsUnreadableAndTheScanGoesOn(t *testing.T) {
	f := newFixture(map[string]string{"locked.md": "- [ ] secret", "open.md": "- [ ] visible"})
	f.vault.Refuse("locked.md", errors.New("permission denied"))

	f.scan(t)

	if got := texts(f.list()); !reflect.DeepEqual(got, []string{"open.md: visible"}) {
		t.Errorf("tasks = %v", got)
	}
	if summary := f.index.Summarize(today); summary.UnreadableCount != 1 || !summary.IsReady {
		t.Errorf("summary = %+v, want one unreadable note and ready", summary)
	}
}

func TestTheIndexIsNotReadyBeforeTheFirstScanEndsAndAnswersWithWhatItHas(t *testing.T) {
	f := newFixture(map[string]string{"a.md": "- [ ] one"})
	f.reader.entered, f.reader.release = make(chan string, 64), make(chan struct{})
	finished := make(chan error, 1)
	go func() { finished <- f.index.Scan(t.Context()) }()

	select {
	case <-f.reader.entered:
	case err := <-finished:
		t.Fatalf("the scan ended with %v before it read a note", err)
	case <-time.After(10 * time.Second):
		t.Fatal("the scan read no note")
	}
	if summary := f.index.Summarize(today); summary.IsReady {
		t.Errorf("summary = %+v, want not ready while a note is being read", summary)
	}
	if got := f.list().Tasks; len(got) != 0 {
		t.Errorf("tasks = %v, want none yet", got)
	}
	if f.index.GetState().IsReady {
		t.Error("state is ready while a note is being read")
	}

	close(f.reader.release)
	if err := <-finished; err != nil {
		t.Fatal(err)
	}
	if !f.index.Summarize(today).IsReady || !f.index.GetState().IsReady {
		t.Error("the index is not ready after the scan")
	}
}

func TestScanReadsNoMoreThanEightNotesAtOnce(t *testing.T) {
	notes := map[string]string{}
	for n := range 64 {
		notes[fmt.Sprintf("n%02d.md", n)] = fmt.Sprintf("- [ ] task %d", n)
	}
	f := newFixture(notes)

	f.scan(t)

	if got := len(f.list().Tasks); got != 64 {
		t.Errorf("tasks = %d, want 64", got)
	}
	if f.reader.mostAtOnce > 8 {
		t.Errorf("%d notes were read at once, want at most 8", f.reader.mostAtOnce)
	}
}

func TestRefreshReadsAChangedNoteAgainAndNotAnUnchangedOne(t *testing.T) {
	f := newFixture(map[string]string{"a.md": "- [ ] first", "b.md": "- [ ] second"})
	f.scan(t)

	f.vault.WriteFile("a.md", "- [ ] first changed")
	f.refresh(t, "a.md", "b.md")

	if got := []int{f.reader.readsOf("a.md"), f.reader.readsOf("b.md")}; !reflect.DeepEqual(got, []int{2, 1}) {
		t.Errorf("reads of a.md and b.md = %v, want [2 1]", got)
	}
	if got := texts(f.list()); !reflect.DeepEqual(got, []string{"a.md: first changed", "b.md: second"}) {
		t.Errorf("tasks = %v", got)
	}
}

func TestANoteWhoseBytesAreTheSameButWhoseModTimeMovedIsNotParsedAgain(t *testing.T) {
	f := newFixture(map[string]string{"a.md": "- [ ] first"})
	f.scan(t)
	if parsedOnce := f.parser.count(); parsedOnce != 1 {
		t.Fatalf("parses after the scan = %d, want 1", parsedOnce)
	}
	parsed, revision := f.parser.count(), f.index.GetState().Revision

	f.vault.WriteFile("a.md", "- [ ] first")
	f.refresh(t, "a.md")

	if got := f.parser.count(); got != parsed {
		t.Errorf("parses = %d, want %d", got, parsed)
	}
	if got := f.index.GetState().Revision; got != revision {
		t.Errorf("revision = %d, want %d", got, revision)
	}

	f.refresh(t, "a.md")
	if got := f.reader.readsOf("a.md"); got != 2 {
		t.Errorf("reads after second refresh = %d, want 2 (stat must be updated on hash match)", got)
	}
}

func TestTheRevisionChangesWhenATaskListChangedAndOnlyThen(t *testing.T) {
	f := newFixture(map[string]string{"a.md": "- [ ] first", "b.md": "- [ ] second"})
	f.scan(t)
	before := f.index.GetState().Revision

	f.refresh(t, "b.md")
	if got := f.index.GetState().Revision; got != before {
		t.Errorf("revision after a refresh with no change = %d, want %d", got, before)
	}

	f.vault.WriteFile("b.md", "- [ ] second\n- [ ] third")
	f.refresh(t, "b.md")
	if got := f.index.GetState().Revision; got <= before {
		t.Errorf("revision after a change = %d, want more than %d", got, before)
	}
	if got := f.list().Revision; got != f.index.GetState().Revision {
		t.Errorf("listing revision = %d, state revision = %d", got, f.index.GetState().Revision)
	}
}

func TestARenameMovesTheTasksOfANoteAndADeleteDropsThem(t *testing.T) {
	f := newFixture(map[string]string{"old.md": "- [ ] moved", "gone.md": "- [ ] deleted", "stay.md": "- [ ] kept"})
	f.scan(t)

	f.vault.Remove("old.md")
	f.vault.WriteFile("new.md", "- [ ] moved")
	if err := f.index.Refresh(t.Context(), []string{"new.md"}, []index.Rename{{From: "old.md", To: "new.md"}}); err != nil {
		t.Fatal(err)
	}
	f.vault.Remove("gone.md")
	f.refresh(t, "gone.md")

	want := []string{"new.md: moved", "stay.md: kept"}
	if got := texts(f.list()); !reflect.DeepEqual(got, want) {
		t.Errorf("tasks = %v, want %v", got, want)
	}
}

func TestARefreshWithNoPathAndNoRenameChecksTheWholeVault(t *testing.T) {
	f := newFixture(map[string]string{"a.md": "- [ ] first", "b.md": "- [ ] second"})
	f.scan(t)

	f.vault.WriteFile("a.md", "- [ ] first changed")
	f.vault.WriteFile("c.md", "- [ ] third")
	f.vault.Remove("b.md")
	if err := f.index.Refresh(t.Context(), nil, nil); err != nil {
		t.Fatal(err)
	}

	want := []string{"a.md: first changed", "c.md: third"}
	if got := texts(f.list()); !reflect.DeepEqual(got, want) {
		t.Errorf("tasks = %v, want %v", got, want)
	}
	if got := f.reader.readsOf("c.md"); got != 1 {
		t.Errorf("reads of c.md = %d, want 1", got)
	}
}

func TestANoteInAnIgnoredFolderIsSkippedAndIsIndexedAgainWhenTheFolderIsRemovedFromTheList(t *testing.T) {
	f := newFixture(map[string]string{
		"Daily.md":             "- [ ] daily",
		"templates/Weekly.md":  "- [ ] template",
		"archive/old/Year.md":  "- [ ] archived",
		"templates-two/Own.md": "- [ ] not ignored",
	})
	f.scan(t)

	beforeDrop := f.index.GetState().Revision
	if err := f.index.SetIgnoredFolders(t.Context(), []string{" templates", "archive/old/ ", "", "/"}); err != nil {
		t.Fatal(err)
	}
	afterDrop := f.index.GetState().Revision
	if afterDrop <= beforeDrop {
		t.Errorf("revision after dropping ignored notes = %d, want > %d", afterDrop, beforeDrop)
	}
	if got, want := texts(f.list()), []string{"Daily.md: daily", "templates-two/Own.md: not ignored"}; !reflect.DeepEqual(got, want) {
		t.Errorf("tasks with the folders ignored = %v, want %v", got, want)
	}

	if err := f.index.SetIgnoredFolders(t.Context(), []string{"templates", "archive/old", "no-such-folder"}); err != nil {
		t.Fatal(err)
	}
	if got := f.index.GetState().Revision; got != afterDrop {
		t.Errorf("revision after ignoring unmatched folder = %d, want %d", got, afterDrop)
	}

	if err := f.index.SetIgnoredFolders(t.Context(), []string{"Daily.md"}); err != nil {
		t.Fatal(err)
	}
	if got := texts(f.list()); slices.Contains(got, "Daily.md: daily") {
		t.Errorf("tasks still contain exact ignored path Daily.md: %v", got)
	}

	if err := f.index.SetIgnoredFolders(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	if got := len(f.list().Tasks); got != 4 {
		t.Errorf("tasks with nothing ignored = %d, want 4", got)
	}
}

func TestAFolderIgnoredBeforeTheScanIsNotRead(t *testing.T) {
	f := newFixture(map[string]string{"Daily.md": "- [ ] daily", "templates/Weekly.md": "- [ ] template"})
	if err := f.index.SetIgnoredFolders(t.Context(), []string{"templates"}); err != nil {
		t.Fatal(err)
	}
	if got := f.reader.readsOf("Daily.md"); got != 0 {
		t.Errorf("reads before scan = %d, want 0", got)
	}
	if got := len(f.list().Tasks); got != 0 {
		t.Errorf("tasks before scan = %d, want 0", got)
	}

	f.scan(t)

	if got := f.reader.readsOf("templates/Weekly.md"); got != 0 {
		t.Errorf("reads of the ignored note = %d, want 0", got)
	}
}

func TestListLimitsTheResultAndReportsTheTotal(t *testing.T) {
	f := newFixture(map[string]string{"a.md": "- [ ] 1\n- [ ] 2\n- [ ] 3\n- [ ] 4\n- [ ] 5"})
	f.scan(t)

	if got := f.index.List(today, filter.Filter{}, 0); len(got.Tasks) != 5 || got.Total != 5 {
		t.Errorf("limit 0: tasks = %d, total = %d, want 5 and 5", len(got.Tasks), got.Total)
	}
	if got := f.index.List(today, filter.Filter{}, 1); len(got.Tasks) != 1 || got.Total != 5 {
		t.Errorf("limit 1: tasks = %d, total = %d, want 1 and 5", len(got.Tasks), got.Total)
	}
	if got := f.index.List(today, filter.Filter{}, 2); len(got.Tasks) != 2 || got.Total != 5 {
		t.Errorf("limit 2: tasks = %d, total = %d, want 2 and 5", len(got.Tasks), got.Total)
	}
	if got := f.index.List(today, filter.Filter{}, 5); len(got.Tasks) != 5 || got.Total != 5 {
		t.Errorf("limit 5: tasks = %d, total = %d, want 5 and 5", len(got.Tasks), got.Total)
	}
}

func TestWatchSendsTheStateAtOnceAndAfterEachChangeOfTheIndex(t *testing.T) {
	f := newFixture(map[string]string{"a.md": "- [ ] first"})
	f.scan(t)
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	states := make(chan index.State, 8)
	finished := make(chan error, 1)
	go func() {
		finished <- f.index.Watch(ctx, func(state index.State) error {
			states <- state
			return nil
		})
	}()
	next := func() index.State {
		t.Helper()
		select {
		case state := <-states:
			return state
		case <-time.After(10 * time.Second):
			t.Fatal("no state was sent")
			return index.State{}
		}
	}

	first := next()
	if !first.IsReady || first.Revision != f.index.GetState().Revision {
		t.Errorf("first state = %+v, want the current one", first)
	}

	f.vault.WriteFile("a.md", "- [ ] first\n- [ ] second")
	f.refresh(t, "a.md")
	if second := next(); second.Revision <= first.Revision {
		t.Errorf("second state = %+v, want a revision after %d", second, first.Revision)
	}

	stop()
	if err := <-finished; err != nil && !errors.Is(err, context.Canceled) {
		t.Errorf("Watch = %v", err)
	}
}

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

type errNoteLister struct {
	err error
}

func (l errNoteLister) ListPathsOfType(_ context.Context, _ domain.NoteType) ([]string, error) {
	return nil, l.err
}

type errFrontmatter struct {
	err error
}

func (f errFrontmatter) ReadFrontmatter(_ context.Context, _ host.FrontmatterQuery) (host.FrontmatterPage, error) {
	return host.FrontmatterPage{}, f.err
}

type statOverrideReader struct {
	*reader
	mu     sync.Mutex
	statFn func(path string) (domain.FileStat, error, bool)
	readFn func(path string) ([]byte, domain.FileStat, error, bool)
}

func (r *statOverrideReader) StatFile(ctx context.Context, path string) (domain.FileStat, error) {
	r.mu.Lock()
	fn := r.statFn
	r.mu.Unlock()
	if fn != nil {
		if stat, err, ok := fn(path); ok {
			return stat, err
		}
	}
	return r.reader.StatFile(ctx, path)
}

func (r *statOverrideReader) Read(ctx context.Context, path string) ([]byte, domain.FileStat, error) {
	r.mu.Lock()
	fn := r.readFn
	r.mu.Unlock()
	if fn != nil {
		if raw, stat, err, ok := fn(path); ok {
			return raw, stat, err
		}
	}
	return r.reader.Read(ctx, path)
}

func TestNewIndexStartsAtRevisionZeroAndScanBumpsRevision(t *testing.T) {
	f := newFixture(nil)
	if state := f.index.GetState(); state.Revision != 0 || state.IsReady {
		t.Fatalf("initial state = %+v, want revision 0 and not ready", state)
	}

	f.scan(t)

	if state := f.index.GetState(); state.Revision != 1 || !state.IsReady {
		t.Errorf("after scan state = %+v, want revision 1 and ready", state)
	}
}

func TestScanReadsUpToEightNotesConcurrently(t *testing.T) {
	notes := map[string]string{}
	for n := range maxReads {
		notes[fmt.Sprintf("n%02d.md", n)] = fmt.Sprintf("- [ ] task %d", n)
	}
	f := newFixture(notes)
	f.reader.entered = make(chan string, maxReads)
	f.reader.release = make(chan struct{})
	done := make(chan error, 1)
	go func() { done <- f.index.Scan(t.Context()) }()

	for range maxReads {
		select {
		case <-f.reader.entered:
		case <-time.After(2 * time.Second):
			close(f.reader.release)
			t.Fatalf("expected %d concurrent reads, timed out", maxReads)
		}
	}
	close(f.reader.release)
	if err := <-done; err != nil {
		t.Fatalf("Scan: %v", err)
	}
}

func TestSecondScanRemovesDeletedNotes(t *testing.T) {
	f := newFixture(map[string]string{"a.md": "- [ ] keep", "b.md": "- [ ] gone"})
	f.scan(t)

	f.vault.Remove("b.md")
	f.scan(t)

	if got, want := texts(f.list()), []string{"a.md: keep"}; !reflect.DeepEqual(got, want) {
		t.Errorf("tasks after second scan = %v, want %v", got, want)
	}
}

func TestScanPropagatesErrorsFromListerReaderAndFrontmatter(t *testing.T) {
	errBoom := errors.New("boom")

	t.Run("lister error", func(t *testing.T) {
		vault := hosttest.New("notes")
		idx := newTasks(vault, errNoteLister{err: errBoom}, vault, todo.ParseNote)
		if err := idx.Scan(t.Context()); !errors.Is(err, errBoom) {
			t.Errorf("Scan error = %v, want %v", err, errBoom)
		}
		if idx.GetState().IsReady {
			t.Error("index should not be ready after lister error")
		}
	})

	t.Run("reader vault error", func(t *testing.T) {
		f := newFixture(map[string]string{"a.md": "- [ ] one"})
		f.vault.Refuse("a.md", host.ErrNoVault)
		if err := f.index.Scan(t.Context()); !errors.Is(err, host.ErrNoVault) {
			t.Errorf("Scan error = %v, want ErrNoVault", err)
		}
		if f.index.GetState().IsReady {
			t.Error("index should not be ready after ErrNoVault")
		}
	})

	t.Run("frontmatter error", func(t *testing.T) {
		vault := hosttest.New("notes")
		vault.WriteFile("a.md", "- [ ] one")
		idx := newTasks(vault, vault, errFrontmatter{err: errBoom}, todo.ParseNote)
		if err := idx.Scan(t.Context()); !errors.Is(err, errBoom) {
			t.Errorf("Scan error = %v, want %v", err, errBoom)
		}
		if idx.GetState().IsReady {
			t.Error("index should not be ready after frontmatter error")
		}
	})
}

func TestRefreshHandlesInitialScanRenamesOnlyAndFullCheckErrors(t *testing.T) {
	t.Run("refresh with no paths before scan performs initial scan", func(t *testing.T) {
		f := newFixture(map[string]string{"a.md": "- [ ] one"})
		if err := f.index.Refresh(t.Context(), nil, nil); err != nil {
			t.Fatalf("Refresh: %v", err)
		}
		if !f.index.GetState().IsReady {
			t.Error("index should be ready after initial Refresh(nil, nil)")
		}
		if got, want := texts(f.list()), []string{"a.md: one"}; !reflect.DeepEqual(got, want) {
			t.Errorf("tasks = %v, want %v", got, want)
		}
	})

	t.Run("refresh with renames only moves known entries and ignores unknown ones", func(t *testing.T) {
		f := newFixture(map[string]string{"old.md": "- [ ] moved"})
		f.scan(t)
		rev := f.index.GetState().Revision

		if err := f.index.Refresh(t.Context(), nil, []index.Rename{{From: "missing.md", To: "phantom.md"}}); err != nil {
			t.Fatalf("Refresh unknown rename: %v", err)
		}
		if got := f.index.GetState().Revision; got != rev {
			t.Errorf("revision after unknown rename = %d, want %d", got, rev)
		}

		renames := []index.Rename{
			{From: "missing.md", To: "phantom.md"},
			{From: "old.md", To: "new.md"},
		}
		if err := f.index.Refresh(t.Context(), nil, renames); err != nil {
			t.Fatalf("Refresh rename: %v", err)
		}
		if got := f.index.GetState().Revision; got <= rev {
			t.Errorf("revision after known rename = %d, want > %d", got, rev)
		}
		if got, want := texts(f.list()), []string{"new.md: moved"}; !reflect.DeepEqual(got, want) {
			t.Errorf("tasks = %v, want %v", got, want)
		}
	})

	t.Run("refresh with explicit paths does not scan unmentioned notes", func(t *testing.T) {
		f := newFixture(map[string]string{"a.md": "- [ ] a1", "b.md": "- [ ] b1"})
		f.scan(t)

		f.vault.WriteFile("b.md", "- [ ] b2")
		f.refresh(t, "a.md")

		if got, want := texts(f.list()), []string{"a.md: a1", "b.md: b1"}; !reflect.DeepEqual(got, want) {
			t.Errorf("tasks = %v, want %v", got, want)
		}
	})

	t.Run("full refresh after only removing a note bumps revision", func(t *testing.T) {
		f := newFixture(map[string]string{"a.md": "- [ ] keep", "b.md": "- [ ] drop"})
		f.scan(t)
		rev := f.index.GetState().Revision

		f.vault.Remove("b.md")
		if err := f.index.Refresh(t.Context(), nil, nil); err != nil {
			t.Fatalf("Refresh: %v", err)
		}
		if got := f.index.GetState().Revision; got <= rev {
			t.Errorf("revision after removal = %d, want > %d", got, rev)
		}
	})

	t.Run("refresh propagates stat, lister, and frontmatter errors", func(t *testing.T) {
		errBoom := errors.New("boom")

		vault := hosttest.New("notes")
		vault.WriteFile("a.md", "- [ ] one")
		override := &statOverrideReader{reader: newReader(vault)}
		idx := newTasks(override, vault, vault, todo.ParseNote)
		if err := idx.Scan(t.Context()); err != nil {
			t.Fatal(err)
		}
		override.mu.Lock()
		override.statFn = func(path string) (domain.FileStat, error, bool) {
			if path == "a.md" {
				return domain.FileStat{}, host.ErrNoVault, true
			}
			return domain.FileStat{}, nil, false
		}
		override.mu.Unlock()
		if err := idx.Refresh(t.Context(), []string{"a.md"}, nil); !errors.Is(err, host.ErrNoVault) {
			t.Errorf("Refresh(paths) error = %v, want ErrNoVault", err)
		}
		if err := idx.Refresh(t.Context(), nil, nil); !errors.Is(err, host.ErrNoVault) {
			t.Errorf("Refresh(all) stat error = %v, want ErrNoVault", err)
		}

		override.mu.Lock()
		override.statFn = nil
		override.mu.Unlock()
		idx.notes = errNoteLister{err: errBoom}
		if err := idx.Refresh(t.Context(), nil, nil); !errors.Is(err, errBoom) {
			t.Errorf("Refresh(all) lister error = %v, want %v", err, errBoom)
		}
		idx.notes = vault
		idx.tags.front = errFrontmatter{err: errBoom}
		if err := idx.Refresh(t.Context(), nil, nil); !errors.Is(err, errBoom) {
			t.Errorf("Refresh(all) frontmatter error = %v, want %v", err, errBoom)
		}
	})
}

func TestStoreNoteIgnoresExcludedPathsAndBumpsRevisionOnlyOnChange(t *testing.T) {
	f := newFixture(nil)
	if err := f.index.SetIgnoredFolders(t.Context(), []string{"templates"}); err != nil {
		t.Fatal(err)
	}
	rev := f.index.GetState().Revision

	f.index.StoreNote("templates/a.md", []byte("- [ ] ignored"), domain.FileStat{Kind: domain.KindNote})
	if got := f.index.GetState().Revision; got != rev {
		t.Errorf("revision after ignored StoreNote = %d, want %d", got, rev)
	}
	if len(f.list().Tasks) != 0 {
		t.Errorf("tasks = %v, want empty", f.list().Tasks)
	}

	f.index.StoreNote("a.md", []byte("intro\n- [ ] first"), domain.FileStat{Kind: domain.KindNote, Version: 1})
	afterFirst := f.index.GetState().Revision
	if afterFirst <= rev {
		t.Errorf("revision after StoreNote = %d, want > %d", afterFirst, rev)
	}
	if got, want := texts(f.list()), []string{"a.md: first"}; !reflect.DeepEqual(got, want) {
		t.Errorf("tasks = %v, want %v", got, want)
	}

	f.index.StoreNote("a.md", []byte("intro\n- [ ] first"), domain.FileStat{Kind: domain.KindNote, Version: 2})
	if got := f.index.GetState().Revision; got != afterFirst {
		t.Errorf("revision after identical StoreNote = %d, want %d", got, afterFirst)
	}

	f.index.StoreNote("a.md", []byte("other intro\n- [ ] first"), domain.FileStat{Kind: domain.KindNote, Version: 3})
	if got := f.index.GetState().Revision; got != afterFirst {
		t.Errorf("revision after prose-only StoreNote = %d, want %d", got, afterFirst)
	}
}

func TestWatchReturnsSendError(t *testing.T) {
	f := newFixture(map[string]string{"a.md": "- [ ] first"})
	f.scan(t)
	errStop := errors.New("stop")

	err := f.index.Watch(t.Context(), func(_ index.State) error {
		return errStop
	})
	if !errors.Is(err, errStop) {
		t.Errorf("Watch error = %v, want %v", err, errStop)
	}
}

func TestVisitPreservesChangedAndFirstErrorAndContextCancellation(t *testing.T) {
	t.Run("changed remains true when a later check returns false", func(t *testing.T) {
		firstDone := make(chan struct{})
		changed, err := visit(t.Context(), []string{"a.md", "b.md"}, func(_ context.Context, path string) (bool, error) {
			if path == "a.md" {
				defer close(firstDone)
				return true, nil
			}
			<-firstDone
			return false, nil
		})
		if err != nil || !changed {
			t.Errorf("visit = %v, %v, want true, nil", changed, err)
		}
	})

	t.Run("first error is kept when a later check succeeds", func(t *testing.T) {
		errFirst := errors.New("first")
		firstDone := make(chan struct{})
		_, err := visit(t.Context(), []string{"a.md", "b.md"}, func(_ context.Context, path string) (bool, error) {
			if path == "a.md" {
				defer close(firstDone)
				return false, errFirst
			}
			<-firstDone
			return false, nil
		})
		if !errors.Is(err, errFirst) {
			t.Errorf("visit error = %v, want %v", err, errFirst)
		}
	})

	t.Run("already canceled context returns context error", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		_, err := visit(ctx, []string{"a.md"}, func(_ context.Context, _ string) (bool, error) {
			return false, nil
		})
		if !errors.Is(err, context.Canceled) {
			t.Errorf("visit canceled error = %v, want context.Canceled", err)
		}
	})

	t.Run("check error takes precedence over context cancellation", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		errFirst := errors.New("first")
		_, err := visit(ctx, []string{"a.md"}, func(_ context.Context, _ string) (bool, error) {
			cancel()
			return false, errFirst
		})
		if !errors.Is(err, errFirst) {
			t.Errorf("visit error = %v, want %v", err, errFirst)
		}
	})
}

func TestCheckNoteRecordFailureDropAndIsSameEdgeCases(t *testing.T) {
	vault := hosttest.New("notes")
	vault.WriteFile("a.md", "- [ ] one")
	vault.WriteFile("empty.md", "no tasks")
	baseReader := newReader(vault)
	override := &statOverrideReader{reader: baseReader}
	idx := newTasks(override, vault, vault, todo.ParseNote)
	if err := idx.Scan(t.Context()); err != nil {
		t.Fatal(err)
	}

	t.Run("non-note stat drops known note and ignores unknown path", func(t *testing.T) {
		rev := idx.GetState().Revision
		override.mu.Lock()
		override.statFn = func(path string) (domain.FileStat, error, bool) {
			if path == "a.md" || path == "unknown.bin" {
				return domain.FileStat{Kind: domain.KindFile}, nil, true
			}
			return domain.FileStat{}, nil, false
		}
		override.mu.Unlock()

		if err := idx.Refresh(t.Context(), []string{"unknown.bin"}, nil); err != nil {
			t.Fatalf("Refresh unknown non-note: %v", err)
		}
		if got := idx.GetState().Revision; got != rev {
			t.Errorf("revision after unknown non-note = %d, want %d", got, rev)
		}

		if err := idx.Refresh(t.Context(), []string{"a.md"}, nil); err != nil {
			t.Fatalf("Refresh known non-note: %v", err)
		}
		if got := idx.GetState().Revision; got <= rev {
			t.Errorf("revision after dropping non-note = %d, want > %d", got, rev)
		}
		if len(idx.List(today, filter.Filter{}, 100).Tasks) != 0 {
			t.Error("a.md should have been dropped")
		}

		override.mu.Lock()
		override.statFn = nil
		override.mu.Unlock()
		if err := idx.Refresh(t.Context(), []string{"a.md"}, nil); err != nil {
			t.Fatalf("re-index a.md: %v", err)
		}
	})

	t.Run("stat failure marks unreadable once and repeats without bumping revision", func(t *testing.T) {
		rev := idx.GetState().Revision
		override.mu.Lock()
		override.statFn = func(path string) (domain.FileStat, error, bool) {
			if path == "a.md" {
				return domain.FileStat{}, errors.New("io error"), true
			}
			return domain.FileStat{}, nil, false
		}
		override.mu.Unlock()

		if err := idx.Refresh(t.Context(), []string{"a.md"}, nil); err != nil {
			t.Fatalf("Refresh io error: %v", err)
		}
		afterFirst := idx.GetState().Revision
		if afterFirst <= rev || idx.Summarize(today).UnreadableCount != 1 {
			t.Errorf("after io error: rev=%d (was %d), unreadable=%d", afterFirst, rev, idx.Summarize(today).UnreadableCount)
		}

		if err := idx.Refresh(t.Context(), []string{"a.md"}, nil); err != nil {
			t.Fatalf("Refresh repeated io error: %v", err)
		}
		if got := idx.GetState().Revision; got != afterFirst {
			t.Errorf("revision after repeated unreadable = %d, want %d", got, afterFirst)
		}
	})

	t.Run("ErrNotANote drops unreadable note and bumps revision", func(t *testing.T) {
		rev := idx.GetState().Revision
		override.mu.Lock()
		override.statFn = func(path string) (domain.FileStat, error, bool) {
			if path == "a.md" {
				return domain.FileStat{}, host.ErrNotANote, true
			}
			return domain.FileStat{}, nil, false
		}
		override.mu.Unlock()

		if err := idx.Refresh(t.Context(), []string{"a.md"}, nil); err != nil {
			t.Fatalf("Refresh ErrNotANote: %v", err)
		}
		if got := idx.GetState().Revision; got <= rev || idx.Summarize(today).UnreadableCount != 0 {
			t.Errorf("after ErrNotANote: rev=%d (was %d), unreadable=%d", got, rev, idx.Summarize(today).UnreadableCount)
		}
	})

	t.Run("ErrUnknownVault and canceled context are returned by recordFailure", func(t *testing.T) {
		changed, err := idx.reader.recordFailure(t.Context(), "a.md", host.ErrUnknownVault)
		if changed || !errors.Is(err, host.ErrUnknownVault) {
			t.Errorf("recordFailure(ErrUnknownVault) = %v, %v, want false, ErrUnknownVault", changed, err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		errOther := errors.New("other")
		changed, err = idx.reader.recordFailure(ctx, "a.md", errOther)
		if changed || !errors.Is(err, errOther) {
			t.Errorf("recordFailure(canceled) = %v, %v, want false, %v", changed, err, errOther)
		}
	})

	t.Run("FileID change and unknown path with zero stat both trigger a read", func(t *testing.T) {
		override.mu.Lock()
		override.statFn = nil
		override.mu.Unlock()
		if err := idx.Refresh(t.Context(), []string{"a.md"}, nil); err != nil {
			t.Fatal(err)
		}
		readsBefore := baseReader.readsOf("a.md")
		stat, err := vault.StatFile(t.Context(), "a.md")
		if err != nil {
			t.Fatal(err)
		}
		stat.FileID++
		override.mu.Lock()
		override.statFn = func(path string) (domain.FileStat, error, bool) {
			if path == "a.md" {
				return stat, nil, true
			}
			if path == "zero.md" {
				return domain.FileStat{Kind: domain.KindNote}, nil, true
			}
			return domain.FileStat{}, nil, false
		}
		override.readFn = func(path string) ([]byte, domain.FileStat, error, bool) {
			if path == "zero.md" {
				return []byte("- [ ] from zero"), domain.FileStat{Kind: domain.KindNote}, nil, true
			}
			return nil, domain.FileStat{}, nil, false
		}
		override.mu.Unlock()

		if err := idx.Refresh(t.Context(), []string{"a.md", "zero.md"}, nil); err != nil {
			t.Fatal(err)
		}
		if got := baseReader.readsOf("a.md"); got != readsBefore+1 {
			t.Errorf("reads of a.md after FileID change = %d, want %d", got, readsBefore+1)
		}
		if got := texts(idx.List(today, filter.Filter{}, 100)); !slices.Contains(got, "zero.md: from zero") {
			t.Errorf("tasks = %v, want zero.md: from zero", got)
		}
	})

	t.Run("drop on empty known note or unknown note returns false", func(t *testing.T) {
		if idx.reader.drop("empty.md") {
			t.Error("drop(empty.md) = true, want false")
		}
		if idx.reader.drop("never-existed.md") {
			t.Error("drop(never-existed.md) = true, want false")
		}
	})

	t.Run("isSame distinguishes unreadability, length, nil-vs-empty, and task content", func(t *testing.T) {
		taskA := todo.Task{Text: "a", Status: todo.StatusOpen}
		taskB := todo.Task{Text: "b", Status: todo.StatusOpen}
		if isSame(index.Entry{IsUnreadable: true}, index.Entry{IsUnreadable: false}) {
			t.Error("unreadable vs readable should differ")
		}
		if isSame(index.Entry{Tasks: []todo.Task{taskA}}, index.Entry{Tasks: nil}) {
			t.Error("different lengths should differ")
		}
		if !isSame(index.Entry{Tasks: nil}, index.Entry{Tasks: []todo.Task{}}) {
			t.Error("nil and empty task slices should be equal")
		}
		if !isSame(index.Entry{Tasks: []todo.Task{taskA}}, index.Entry{Tasks: []todo.Task{taskA}}) {
			t.Error("identical tasks should be equal")
		}
		if isSame(index.Entry{Tasks: []todo.Task{taskA}}, index.Entry{Tasks: []todo.Task{taskB}}) {
			t.Error("different tasks should differ")
		}
	})
}

// ListFields and Watch are the index's; the queries offer the same names.
func (t *tasks) ListFields() index.Fields { return t.Index.ListFields() }

func (t *tasks) Watch(ctx context.Context, send func(index.State) error) error {
	return t.Revision.Watch(ctx, send)
}
