package refresh

import (
	"context"
	"maps"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/domain/resultcache"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/internal/adapter/recordjson"
)

const unitVault domain.VaultID = "unit-vault"

const (
	unitPathA  = "Searches/A.md"
	unitPathB  = "Searches/B.md"
	unitPathC  = "Searches/C.md"
	unitIDA    = "01JCX6Q4ZB3W8N2V7T5R9K1M0A"
	unitIDB    = "01JCX6Q4ZB3W8N2V7T5R9K1M0B"
	unitIDC    = "01JCX6Q4ZB3W8N2V7T5R9K1M0C"
	unitQueryA = `words("alpha")`
	unitQueryB = `words("beta")`
	unitQueryC = `words("gamma")`
)

func getUnitTime() time.Time {
	return time.Date(2026, 11, 14, 12, 0, 0, 0, time.UTC)
}

func formatUnitSearchNote(id, query string) string {
	head := "---\n"
	if id != "" {
		head += "id: " + id + "\n"
	}
	return head + "type: search\n---\n```numen-query\n" + query + "\n```\n"
}

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) advance(d time.Duration) time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
	return c.now
}

type fakeLog struct {
	mu       sync.Mutex
	messages []string
	onDebug  func(msg string)
}

func (l *fakeLog) Debug(msg string, _ ...any) {
	l.mu.Lock()
	l.messages = append(l.messages, msg)
	cb := l.onDebug
	l.mu.Unlock()
	if cb != nil {
		cb(msg)
	}
}

func (l *fakeLog) Warn(msg string, _ ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.messages = append(l.messages, msg)
}

func (l *fakeLog) getMessages() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.messages)
}

type fakeNotes struct {
	mu       sync.Mutex
	files    map[string][]byte
	readErrs map[string]error
	listErr  error
	listOut  []string
}

func (n *fakeNotes) Read(_ context.Context, path string) ([]byte, domain.FileStat, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if err, ok := n.readErrs[path]; ok {
		return nil, domain.FileStat{}, err
	}
	raw, ok := n.files[path]
	if !ok {
		return nil, domain.FileStat{}, host.ErrNotExist
	}
	return slices.Clone(raw), domain.FileStat{Path: path}, nil
}

func (n *fakeNotes) Write(_ context.Context, path string, content []byte, _ domain.FileStat) (domain.FileStat, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.files[path] = slices.Clone(content)
	return domain.FileStat{Path: path}, nil
}

func (n *fakeNotes) Create(_ context.Context, path string, content []byte) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.files[path] = slices.Clone(content)
	return nil
}

func (n *fakeNotes) Scan(_ context.Context, _ []string) error {
	return nil
}

func (n *fakeNotes) ListPathsOfType(_ context.Context, _ domain.NoteType) ([]string, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.listErr != nil {
		return nil, n.listErr
	}
	if n.listOut != nil {
		return slices.Clone(n.listOut), nil
	}
	return slices.Sorted(maps.Keys(n.files)), nil
}

type fakeLookup struct {
	mu   sync.Mutex
	refs map[string]domain.NoteRef
	err  error
}

func (l *fakeLookup) GetNotes(_ context.Context, paths []string) (map[string]domain.NoteRef, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.err != nil {
		return maps.Clone(l.refs), l.err
	}
	out := make(map[string]domain.NoteRef, len(paths))
	for _, p := range paths {
		if ref, ok := l.refs[p]; ok {
			out[p] = ref
		}
	}
	return out, nil
}

type fakeStore struct {
	mu        sync.Mutex
	files     map[string][]byte
	readErr   error
	listErr   error
	writeErr  error
	deleteErr error
}

func (s *fakeStore) Read(_ context.Context, name string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.readErr != nil {
		return nil, s.readErr
	}
	raw, ok := s.files[name]
	if !ok {
		return nil, host.ErrNotExist
	}
	return slices.Clone(raw), nil
}

func (s *fakeStore) List(_ context.Context) ([]host.StoreFile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listErr != nil {
		return nil, s.listErr
	}
	names := slices.Sorted(maps.Keys(s.files))
	out := make([]host.StoreFile, 0, len(names))
	for _, name := range names {
		out = append(out, host.StoreFile{Name: name, Size: int64(len(s.files[name]))})
	}
	return out, nil
}

func (s *fakeStore) Write(_ context.Context, name string, content []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.writeErr != nil {
		return s.writeErr
	}
	s.files[name] = slices.Clone(content)
	return nil
}

func (s *fakeStore) Delete(_ context.Context, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.deleteErr != nil {
		return s.deleteErr
	}
	delete(s.files, name)
	return nil
}

type fakeSearch struct {
	mu        sync.Mutex
	nextID    rune
	started   []host.SearchStart
	reads     []host.SearchRead
	deleted   []string
	startErr  error
	deleteErr error
	onStart   func(ctx context.Context, start host.SearchStart) (string, error)
	onCheck   func(ctx context.Context, query string) ([]host.SearchProblem, error)
	onGet     func(ctx context.Context, id string, read host.SearchRead, call int) (host.SearchState, error)
	getCalls  int
}

func (s *fakeSearch) CheckSearchQuery(ctx context.Context, query string) ([]host.SearchProblem, error) {
	if s.onCheck != nil {
		return s.onCheck(ctx, query)
	}
	return nil, ctx.Err()
}

func (s *fakeSearch) StartSearch(ctx context.Context, start host.SearchStart) (string, error) {
	s.mu.Lock()
	s.started = append(s.started, start)
	s.nextID++
	id := "s-" + string('0'+s.nextID)
	startErr := s.startErr
	cb := s.onStart
	s.mu.Unlock()
	if cb != nil {
		return cb(ctx, start)
	}
	if startErr != nil {
		return "", startErr
	}
	return id, nil
}

func (s *fakeSearch) GetSearch(ctx context.Context, id string, read host.SearchRead) (host.SearchState, error) {
	s.mu.Lock()
	s.reads = append(s.reads, read)
	s.getCalls++
	call := s.getCalls
	cb := s.onGet
	s.mu.Unlock()
	if cb != nil {
		return cb(ctx, id, read, call)
	}
	return host.SearchState{Results: []host.SearchResult{}, ScoreKind: "words"}, nil
}

func (s *fakeSearch) DeleteSearch(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deleted = append(s.deleted, id)
	return s.deleteErr
}

func (s *fakeSearch) ListSearchFunctions(_ context.Context) (host.SearchFunctions, error) {
	return host.SearchFunctions{}, nil
}

type fakeTasks struct {
	mu          sync.Mutex
	reports     []host.Task
	finished    []string
	reportErrAt int
	reportErr   error
	finishErr   error
}

func (t *fakeTasks) ReportTask(_ context.Context, task host.Task) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.reports = append(t.reports, task)
	if t.reportErr != nil && (t.reportErrAt == 0 || len(t.reports) == t.reportErrAt) {
		return t.reportErr
	}
	return nil
}

func (t *fakeTasks) FinishTask(_ context.Context, id string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.finished = append(t.finished, id)
	return t.finishErr
}

type fakeRig struct {
	notes       *fakeNotes
	lookup      *fakeLookup
	store       *fakeStore
	search      *fakeSearch
	tasks       *fakeTasks
	log         *fakeLog
	clock       *fakeClock
	settings    Settings
	batch       *Batch
	interactive *Interactive
	view        *View
	runs        *runner
	locks       *vaultLocks
	watchers    *watchers
	timers      *timers
}

func newFakeRig(t *testing.T, refreshMinutes int) *fakeRig {
	t.Helper()
	rig := &fakeRig{
		notes:    &fakeNotes{files: map[string][]byte{}, readErrs: map[string]error{}},
		lookup:   &fakeLookup{refs: map[string]domain.NoteRef{}},
		store:    &fakeStore{files: map[string][]byte{}},
		search:   &fakeSearch{},
		tasks:    &fakeTasks{},
		log:      &fakeLog{},
		clock:    &fakeClock{now: getUnitTime()},
		settings: Settings{RefreshMinutes: refreshMinutes},
	}
	rig.batch, rig.interactive, rig.view = New(Dependencies{
		Open: func(_ domain.VaultID) Vault {
			return Vault{Notes: rig.notes, Lookup: rig.lookup, Search: rig.search, Store: rig.store, Records: recordjson.Codec{}}
		},
		Tasks: rig.tasks,
		Log:   rig.log,
		Timer: clock.System{},
	}, func() Settings { return rig.settings }, rig.clock)
	rig.runs = getPart[*runner](t, rig.batch.runs)
	rig.locks = getPart[*vaultLocks](t, rig.batch.locks)
	rig.watchers = getPart[*watchers](t, rig.batch.watches)
	rig.timers = getPart[*timers](t, rig.batch.timers)
	return rig
}

func (r *fakeRig) setSearchNote(path, id, query string) {
	r.notes.mu.Lock()
	r.notes.files[path] = []byte(formatUnitSearchNote(id, query))
	r.notes.mu.Unlock()
	if id != "" {
		r.lookup.mu.Lock()
		r.lookup.refs[path] = domain.NoteRef{ID: id}
		r.lookup.mu.Unlock()
	}
}

func (r *fakeRig) setRecord(name string, record resultcache.Record) {
	raw, err := recordjson.Codec{}.Encode(record)
	if err != nil {
		raw = []byte(err.Error())
	}
	r.store.mu.Lock()
	r.store.files[name] = raw
	r.store.mu.Unlock()
}

func (r *fakeRig) readRecord(name string) (resultcache.Record, bool) {
	r.store.mu.Lock()
	raw, ok := r.store.files[name]
	r.store.mu.Unlock()
	if !ok {
		return resultcache.Record{}, false
	}
	return recordjson.Codec{}.Decode(raw)
}

func getPart[T any](t *testing.T, part any) T {
	t.Helper()
	got, isPart := part.(T)
	if !isPart {
		t.Fatalf("the part is %T", part)
	}
	return got
}
