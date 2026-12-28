package logs_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	domainlogs "github.com/jiva-studio/numen/libs/core/kernel/domain/logs"
	usecaselogs "github.com/jiva-studio/numen/libs/core/kernel/usecase/logs"
)

type stubClock struct{ now time.Time }

func (c stubClock) Now() time.Time { return c.now }

type memEntries struct {
	mu      sync.Mutex
	items   []domainlogs.Entry
	waiting []chan []domainlogs.Entry
}

func (m *memEntries) Append(entry domainlogs.Entry) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.items = append(m.items, entry)
	for _, ch := range m.waiting {
		ch <- []domainlogs.Entry{entry}
	}
}

func (m *memEntries) Watch(ctx context.Context, initial []domainlogs.Entry) <-chan []domainlogs.Entry {
	ch := make(chan []domainlogs.Entry, 16)
	m.mu.Lock()
	m.waiting = append(m.waiting, ch)
	if len(m.items) > 0 {
		ch <- slices.Clone(m.items)
	} else {
		ch <- slices.Clone(initial)
	}
	m.mu.Unlock()
	go func() {
		<-ctx.Done()
		m.mu.Lock()
		m.waiting = slices.DeleteFunc(m.waiting, func(one chan []domainlogs.Entry) bool { return one == ch })
		close(ch)
		m.mu.Unlock()
	}()
	return ch
}

type memStore struct {
	written []domainlogs.Entry
	decline bool
	err     error
}

func (m *memStore) WriteEntry(entry domainlogs.Entry) (bool, error) {
	if m.err != nil {
		return false, m.err
	}
	if m.decline {
		return false, nil
	}
	m.written = append(m.written, entry)
	return true, nil
}

type stubCrashes struct {
	crash   domainlogs.Crash
	found   bool
	cleared bool
}

func (s *stubCrashes) ReadCrash() (domainlogs.Crash, bool, error) {
	return s.crash, s.found, nil
}

func (s *stubCrashes) ClearCrash() error {
	s.cleared = true
	return nil
}

func (m *memStore) ReadRecent(_ time.Time, _ int) ([]domainlogs.Entry, error) {
	return m.written, nil
}

func TestRecordFiltersByConfiguredLevelAndStreamsToWatchers(t *testing.T) {
	instant := time.Date(2026, 11, 18, 15, 0, 0, 0, time.UTC)
	entries := &memEntries{}
	store := &memStore{}
	currentLevel := domainlogs.LevelInfo
	record := usecaselogs.NewRecord(entries, store, func() domainlogs.Level { return currentLevel }, stubClock{now: instant})
	watch := usecaselogs.NewWatch(entries, store, stubClock{now: instant})

	if err := record.Execute(domainlogs.Entry{
		Level:   domainlogs.LevelDebug,
		Source:  "sql",
		Message: "SQL query",
	}); err != nil {
		t.Fatal(err)
	}
	if len(store.written) != 0 {
		t.Fatalf("debug entry recorded at info level: %+v", store.written)
	}

	if err := record.Execute(domainlogs.Entry{
		Level:      domainlogs.LevelInfo,
		Source:     domainlogs.SourceCore,
		Message:    "vault opened",
		Properties: map[string]string{"vault": `"Test"`},
	}); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stream := watch.Execute(ctx)

	initial := <-stream
	if len(initial) != 1 || initial[0].Message != "vault opened" {
		t.Fatalf("initial stream = %+v, want vault opened", initial)
	}

	currentLevel = domainlogs.LevelDebug
	if err := record.Execute(domainlogs.Entry{
		Level:      domainlogs.LevelDebug,
		Source:     "sql",
		Message:    "SQL query",
		Properties: map[string]string{"sql": `"SELECT 1"`},
	}); err != nil {
		t.Fatal(err)
	}

	next := <-stream
	if len(next) != 1 || next[0].Message != "SQL query" || next[0].Properties["sql"] != `"SELECT 1"` {
		t.Fatalf("live stream batch = %+v, want SQL query", next)
	}
}

func TestReportCrashKeepsCrashFileWhenStoreDeclinesWrite(t *testing.T) {
	instant := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	entries := &memEntries{}
	store := &memStore{decline: true}
	record := usecaselogs.NewRecord(entries, store, func() domainlogs.Level { return domainlogs.LevelInfo }, stubClock{now: instant})
	crashes := &stubCrashes{
		crash: domainlogs.Crash{Text: "panic: boom\n", WrittenAt: instant.Add(-time.Minute)},
		found: true,
	}

	if err := usecaselogs.NewReportCrash(crashes, record).Execute(); err != nil {
		t.Fatalf("Execute() = %v, want nil", err)
	}
	if crashes.cleared {
		t.Error("ClearCrash was called when the store declined the write")
	}
	if len(store.written) != 0 {
		t.Errorf("store.written = %+v, want empty", store.written)
	}
	if len(entries.items) != 1 {
		t.Errorf("entries.items = %d, want 1 in-memory crash entry", len(entries.items))
	}
}

func TestReportCrashClearsCrashFileOnceStorePersistsEntry(t *testing.T) {
	instant := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	store := &memStore{}
	record := usecaselogs.NewRecord(&memEntries{}, store, func() domainlogs.Level { return domainlogs.LevelInfo }, stubClock{now: instant})
	crashes := &stubCrashes{
		crash: domainlogs.Crash{Text: "panic: boom\n", WrittenAt: instant.Add(-time.Minute)},
		found: true,
	}

	if err := usecaselogs.NewReportCrash(crashes, record).Execute(); err != nil {
		t.Fatalf("Execute() = %v, want nil", err)
	}
	if !crashes.cleared {
		t.Error("ClearCrash was not called after the store persisted the crash")
	}
	if len(store.written) != 1 {
		t.Fatalf("store.written = %d, want 1", len(store.written))
	}
	entry := store.written[0]
	if want := usecaselogs.CrashMessage + "\n\npanic: boom"; entry.Level != domainlogs.LevelError || entry.Message != want {
		t.Errorf("entry = %+v, want an error with the message %q", entry, want)
	}
	if !entry.Time.Equal(instant) {
		t.Errorf("the entry has the time %s, want the time of the report %s", entry.Time, instant)
	}
	if got := entry.Properties["crashedAt"]; got != `"2026-11-20T11:59:00Z"` {
		t.Errorf("crashedAt = %s, want the time of the crash file", got)
	}
}

func TestReportCrashKeepsCrashFileOnStoreError(t *testing.T) {
	instant := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	boom := errors.New("disk full")
	store := &memStore{err: boom}
	record := usecaselogs.NewRecord(&memEntries{}, store, func() domainlogs.Level { return domainlogs.LevelInfo }, stubClock{now: instant})
	crashes := &stubCrashes{
		crash: domainlogs.Crash{Text: "panic: boom\n", WrittenAt: instant.Add(-time.Minute)},
		found: true,
	}

	if err := usecaselogs.NewReportCrash(crashes, record).Execute(); !errors.Is(err, boom) {
		t.Fatalf("Execute() = %v, want %v", err, boom)
	}
	if crashes.cleared {
		t.Error("ClearCrash was called on store error")
	}
}

func TestRecordWriteDropsAnEntryBelowTheLevel(t *testing.T) {
	store := &memStore{}
	record := usecaselogs.NewRecord(&memEntries{}, store, func() domainlogs.Level { return domainlogs.LevelWarning }, stubClock{})

	written, err := record.Write(domainlogs.Entry{Level: domainlogs.LevelInfo, Message: "vault opened"})

	if err != nil || written || len(store.written) != 0 {
		t.Fatalf("Write() = (%v, %v), stored %+v, want (false, nil) and nothing stored", written, err, store.written)
	}
}

func TestRecordRejectsAnEntryWithoutAMessage(t *testing.T) {
	store := &memStore{}
	record := usecaselogs.NewRecord(&memEntries{}, store, func() domainlogs.Level { return domainlogs.LevelInfo }, stubClock{})
	entry := domainlogs.Entry{Level: domainlogs.LevelError, Message: "  "}

	if written, err := record.Write(entry); !errors.Is(err, domainlogs.ErrEmptyMessage) || written {
		t.Errorf("Write() = (%v, %v), want (false, %v)", written, err, domainlogs.ErrEmptyMessage)
	}
	if err := record.Execute(entry); !errors.Is(err, domainlogs.ErrEmptyMessage) {
		t.Errorf("Execute() = %v, want %v", err, domainlogs.ErrEmptyMessage)
	}
	if len(store.written) != 0 {
		t.Errorf("stored %+v, want nothing", store.written)
	}
}

// dayHistory is a log file of one day, oldest entry first.
type dayHistory struct{ entries []domainlogs.Entry }

func (h dayHistory) ReadRecent(_ time.Time, limit int) ([]domainlogs.Entry, error) {
	return h.entries[max(0, len(h.entries)-limit):], nil
}

func TestWatchStartsWithTheLastThousandEntriesOfToday(t *testing.T) {
	history := dayHistory{}
	for i := range 1500 {
		history.entries = append(history.entries, domainlogs.Entry{Level: domainlogs.LevelInfo, Message: fmt.Sprintf("note %d indexed", i)})
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	initial := <-usecaselogs.NewWatch(&memEntries{}, history, stubClock{}).Execute(ctx)

	if len(initial) != usecaselogs.MaxBufferedEntries || usecaselogs.MaxBufferedEntries != 1000 || initial[0].Message != "note 500 indexed" {
		t.Fatalf("initial stream holds %d entries starting at %+v, want the last 1000 from note 500", len(initial), initial[0])
	}
}

// unreadableHistory is a log file that cannot be read.
type unreadableHistory struct{}

func (unreadableHistory) ReadRecent(time.Time, int) ([]domainlogs.Entry, error) {
	return []domainlogs.Entry{{Level: domainlogs.LevelInfo, Message: "half a line"}}, errors.New("the log file is locked")
}

func TestWatchStartsEmptyWhenTodaysLogCannotBeRead(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	if initial := <-usecaselogs.NewWatch(&memEntries{}, unreadableHistory{}, stubClock{}).Execute(ctx); len(initial) != 0 {
		t.Fatalf("initial stream = %+v, want none", initial)
	}
}

// crashRecords is the crash file of an earlier run.
type crashRecords struct {
	crash    domainlogs.Crash
	readErr  error
	clearErr error
}

func (c *crashRecords) ReadCrash() (domainlogs.Crash, bool, error) {
	return c.crash, c.readErr == nil, c.readErr
}

func (c *crashRecords) ClearCrash() error {
	return c.clearErr
}

func TestReportCrashKeepsTheHeadOfALongCrashText(t *testing.T) {
	store := &memStore{}
	record := usecaselogs.NewRecord(&memEntries{}, store, func() domainlogs.Level { return domainlogs.LevelInfo }, stubClock{})
	head := strings.Repeat("goroutine 1 [running]\n", domainlogs.MaxCrashTextBytes/22+1)[:domainlogs.MaxCrashTextBytes]
	crashes := &crashRecords{crash: domainlogs.Crash{Text: head + "tail of the trace"}}

	if err := usecaselogs.NewReportCrash(crashes, record).Execute(); err != nil {
		t.Fatal(err)
	}

	if len(store.written) != 1 || store.written[0].Message != strings.TrimSpace(usecaselogs.CrashMessage+"\n\n"+head) {
		t.Fatalf("stored %d entries, want one with the crash message and the first %d bytes of the trace", len(store.written), domainlogs.MaxCrashTextBytes)
	}
}

func TestReportCrashReturnsTheErrorOfACrashFileThatCannotBeCleared(t *testing.T) {
	locked := errors.New("the crash file is locked")
	record := usecaselogs.NewRecord(&memEntries{}, &memStore{}, func() domainlogs.Level { return domainlogs.LevelInfo }, stubClock{})

	err := usecaselogs.NewReportCrash(&crashRecords{crash: domainlogs.Crash{Text: "panic: boom"}, clearErr: locked}, record).Execute()

	if !errors.Is(err, locked) {
		t.Fatalf("Execute() = %v, want %v", err, locked)
	}
}

func TestReportCrashRecordsNothingWithoutACrash(t *testing.T) {
	store := &memStore{}
	record := usecaselogs.NewRecord(&memEntries{}, store, func() domainlogs.Level { return domainlogs.LevelInfo }, stubClock{})
	crashes := &stubCrashes{}

	if err := usecaselogs.NewReportCrash(crashes, record).Execute(); err != nil {
		t.Fatal(err)
	}

	if len(store.written) != 0 || crashes.cleared {
		t.Errorf("stored %+v, cleared %v, want neither", store.written, crashes.cleared)
	}
}

func TestReportCrashReturnsTheErrorOfAnUnreadableCrashFile(t *testing.T) {
	locked := errors.New("the crash file is locked")
	store := &memStore{}
	record := usecaselogs.NewRecord(&memEntries{}, store, func() domainlogs.Level { return domainlogs.LevelInfo }, stubClock{})

	err := usecaselogs.NewReportCrash(&crashRecords{readErr: locked}, record).Execute()

	if !errors.Is(err, locked) || len(store.written) != 0 {
		t.Errorf("Execute() = %v, stored %+v, want %v and nothing stored", err, store.written, locked)
	}
}
