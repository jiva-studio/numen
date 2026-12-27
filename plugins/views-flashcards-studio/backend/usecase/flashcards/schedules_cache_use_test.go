package flashcards_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
	machineclock "github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/adapter/clock"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/adapter/reviewjson"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/vaulttest"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/ports"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/flashcards"
)

// A warm request over a vault of two hundred cards answered over thirty days.
// The counts below measure the work of a request and not its size, so a small
// vault gives the same counts as a large one.
const (
	loadCards  = 200
	loadDays   = 30
	loadPerDay = 20
)

// TestCountCardsDue_UsesScheduleCache covers the schedule cache. The answers are
// replayed once, and every later request is served from the replay result.
func TestCountCardsDue_UsesScheduleCache(t *testing.T) {
	t.Parallel()
	l := load(t, loadCards, loadDays, loadPerDay)
	ctx := t.Context()

	first := l.countLoads(t, func() error { _, err := l.counter.Execute(ctx, l.vault); return err })
	if first.Rewritten != 1 {
		t.Errorf("the first request wrote the cache %d times, want 1", first.Rewritten)
	}

	cached := l.countLoads(t, func() error { _, err := l.counter.Execute(ctx, l.vault); return err })
	if cached.Consulted == 0 {
		t.Error("a warm request never consulted the cache")
	}
	if cached.Rewritten != 0 {
		t.Errorf("a warm request rewrote the cache %d times", cached.Rewritten)
	}
}

// person starting one waits for a listing and not for the whole history.
func TestStartingASessionConsultsTheScheduleCache(t *testing.T) {
	t.Parallel()
	l := load(t, loadCards, loadDays, loadPerDay)
	ctx := t.Context()

	if _, err := l.counter.Execute(ctx, l.vault); err != nil {
		t.Fatal(err)
	}
	cached := l.countLoads(t, func() error {
		_, err := l.sat.Execute(ctx, l.vault, flashcards.Scope{})
		return err
	})
	if cached.Consulted == 0 {
		t.Error("starting a session never consulted the cache")
	}
	if cached.Rewritten != 0 {
		t.Errorf("starting a session rewrote the cache %d times", cached.Rewritten)
	}
}

// Opening the history consults the cache and leaves it currently.
func TestTheHistoryConsultsTheScheduleCache(t *testing.T) {
	t.Parallel()
	l := load(t, loadCards, loadDays, loadPerDay)
	ctx := t.Context()

	if _, err := l.counter.Execute(ctx, l.vault); err != nil {
		t.Fatal(err)
	}
	cached := l.countLoads(t, func() error { _, err := l.review.Execute(ctx, l.vault); return err })
	// The day counts are kept in a cache of their own, and the first request
	// over this vault fills it.
	if cached.Rewritten > 1 {
		t.Errorf("opening the history wrote a cache %d times", cached.Rewritten)
	}
}

// A vault answered the same way is left in the same place whether the cache
// answered or the answers were replayed.
func TestTheCacheAnswersWhatAReplayAnswers(t *testing.T) {
	t.Parallel()
	l := load(t, loadCards, loadDays, loadPerDay)
	ctx := t.Context()

	replayed, err := l.schedules.Execute(ctx, l.vault)
	if err != nil {
		t.Fatal(err)
	}
	remembered, err := l.schedules.Execute(ctx, l.vault)
	if err != nil {
		t.Fatal(err)
	}
	if len(replayed) == 0 {
		t.Fatal("the answers left no review card anywhere")
	}
	if len(replayed) != len(remembered) {
		t.Fatalf("the replay left %d review cards and the cache %d",
			len(replayed), len(remembered))
	}
	for reviewCard, was := range replayed {
		if now := remembered[reviewCard]; !now.Due.Equal(was.Due) || now.Reps != was.Reps {
			t.Errorf("%+v is at %+v, and the replay left it at %+v", reviewCard, now, was)
		}
	}
}

// loadCounts is the calls one request made to the store, the cache and the
// scheduler. Each of these is work a request does once, so each is counted.
type loadCounts struct {
	Listed    int
	Opened    int
	Consulted int
	Rewritten int
	Dated     int
}

// countingStores counts the calls a use case makes to one vault's store.
type countingStores struct {
	inner ports.LogStores
	on    *loadCounts
}

func (s countingStores) Open(v domain.Vault) (ports.LogStore, error) {
	one, err := s.inner.Open(v)
	if err != nil {
		return nil, err
	}
	return countingStore{inner: one, on: s.on}, nil
}

type countingStore struct {
	inner ports.LogStore
	on    *loadCounts
}

func (s countingStore) ReadLog(ctx context.Context, name string) ([]byte, error) {
	s.on.Opened++
	return s.inner.ReadLog(ctx, name)
}

func (s countingStore) ListLogs(ctx context.Context) ([]ports.Entry, error) {
	s.on.Listed++
	return s.inner.ListLogs(ctx)
}

func (s countingStore) AppendLog(ctx context.Context, name string, content []byte) error {
	return s.inner.AppendLog(ctx, name, content)
}

// countingKept counts the calls a use case makes to the cache.
type countingKept struct {
	inner ports.ScheduleStore
	on    *loadCounts
}

func (k countingKept) Read(ctx context.Context, vaultID domain.VaultID) ([]byte, error) {
	k.on.Consulted++
	return k.inner.Read(ctx, vaultID)
}

func (k countingKept) Write(ctx context.Context, vaultID domain.VaultID, content []byte) error {
	k.on.Rewritten++
	return k.inner.Write(ctx, vaultID, content)
}

// countingBy counts how often the scheduler is called for a next date.
type countingBy struct {
	inner review.Scheduler
	on    *loadCounts
}

func (b countingBy) GetName() string { return b.inner.GetName() }

func (b countingBy) Next(s review.Schedule, pos time.Time, r review.Rating) review.Schedule {
	b.on.Dated++
	return b.inner.Next(s, pos, r)
}

func (b countingBy) ComputeEndings(s review.Schedule, pos time.Time) (review.Schedule, review.Schedule) {
	b.on.Dated += 2
	return b.inner.ComputeEndings(s, pos)
}

func (b countingBy) IsSpaced(s review.Schedule) bool { return b.inner.IsSpaced(s) }

// loaded is a vault of many cards and many run files, with every call to the
// store, the cache and the scheduler counted.
type loaded struct {
	vaulted
	on          *loadCounts
	schedules   flashcards.Schedules
	logs        ports.LogStores
	counter     flashcards.CountCardsDue
	sat         flashcards.Session
	review      flashcards.CountReviews
	reviewCards int
}

func load(tb testing.TB, cards, days, perDay int) loaded {
	tb.Helper()
	return loadAt(tb, vaulttest.NewClock(), cards, days, perDay)
}

func loadAt(tb testing.TB, now ports.Clock, cards, days, perDay int) loaded {
	tb.Helper()

	s := openVault(tb, loadDeck(cards))
	on := &loadCounts{}
	logs := countingStores{inner: s.logs, on: on}
	schedules := flashcards.NewSchedules(
		logs, reviewjson.Codec{},
		countingBy{inner: review.NewFSRS(), on: on},
		getToday(),
		s.standings,
		s.presets,
	)
	schedules.Cache = countingKept{inner: s.env.Ports.GetScheduleStore("reviewCards"), on: on}
	loadAnswers(tb, s, now.Now(), cards, days, perDay)
	reviewUseCase := flashcards.NewCountReviews(logs, reviewjson.Codec{}, schedules, getToday(), now)
	reviewUseCase.Cache = countingKept{inner: s.env.Ports.GetScheduleStore("days"), on: on}
	return loaded{
		vaulted:   s,
		on:        on,
		schedules: schedules,
		logs:      logs,
		counter: flashcards.NewCountCardsDue(
			s.standings, s.notes, schedules, s.presets,
			getToday(), now,
		),
		sat: flashcards.NewSession(
			s.assigning, s.standings, schedules,
			s.presets, getToday(), now,
		),
		review:      reviewUseCase,
		reviewCards: cards,
	}
}

func (l loaded) logRead(tb testing.TB) (flashcards.ReviewLog, error) {
	tb.Helper()
	return flashcards.Log{Stores: l.logs, Format: reviewjson.Codec{}}.Read(tb.Context(), l.vault)
}

func (l loaded) countLoads(tb testing.TB, run func() error) loadCounts {
	tb.Helper()
	*l.on = loadCounts{}
	if err := run(); err != nil {
		tb.Fatal(err)
	}
	return *l.on
}

func loadDeck(cards int) vaulttest.Notes {
	const decks = 20
	out := vaulttest.Notes{"Term.md": getVault()["Term.md"]}
	constructed := make([]*strings.Builder, decks)
	for item := range constructed {
		constructed[item] = &strings.Builder{}
		constructed[item].WriteString("---\ntype: deck\n---\n")
	}
	for entry := range cards {
		fmt.Fprintf(constructed[entry%decks],
			"\n## Card %d ^%s\n\n[[Term]]\n\n### Word\n\nword %d\n\n### Meaning\n\nmeaning %d\n",
			entry, createCardID(entry), entry, entry)
	}
	for elem, one := range constructed {
		out[fmt.Sprintf("decks/Deck%02d.md", elem)] = vaulttest.NewDeck(one.String())
	}
	return out
}

func createCardID(n int) string {
	const alphabet = "0123456789abcdefghjkmnpqrstvwxyz"
	out := make([]byte, 10)
	for item := range out {
		out[item] = alphabet[n%len(alphabet)]
		n /= len(alphabet)
	}
	return string(out)
}

func loadAnswers(tb testing.TB, s vaulted, now time.Time, cards, days, perDay int) {
	tb.Helper()
	ctx := tb.Context()

	store, err := s.logs.Open(s.vault)
	if err != nil {
		tb.Fatal(err)
	}
	log := flashcards.Log{Stores: s.logs, Entropy: machineclock.Entropy{}, Format: reviewjson.Codec{}}
	y, m, d := getToday().GetDate(now).Date()
	card := 0
	for day := range days {
		when := time.Date(y, m, d-days+day, 12, 0, 0, 0, time.Local)
		run, err := log.Open(ctx, s.vault, when)
		if err != nil {
			tb.Fatal(err)
		}
		var lines []byte
		for one := range perDay {
			raw, err := reviewjson.Codec{}.WriteAnswer(review.Answer{
				ID:         fmt.Sprintf("%06d%010d", day, one),
				ReviewCard: review.CardID{Card: createCardID(card % cards), Template: "Say it"},
				At:         when.Add(time.Duration(one) * time.Minute),
				Rating:     review.Rating(one%4 + 1),
				Took:       4 * time.Second,
			})
			if err != nil {
				tb.Fatal(err)
			}
			lines = append(lines, raw...)
			card++
		}
		if err := store.AppendLog(ctx, run.GetName(), lines); err != nil {
			tb.Fatal(err)
		}
	}
}

// The requests a window makes of a vault, over fifty thousand review cards answered a hundred
// and fifty times a day for six months.
// The first three are warm, with the caches filled before the clock starts: the cost of a
// repeated query within a session. The last is the history screen on a build without a counting
// cache: the cost of the first query after a launch.
func BenchmarkVault(b *testing.B) {
	l := load(b, 50000, 180, 150)
	ctx := b.Context()
	if _, err := l.counter.Execute(ctx, l.vault); err != nil {
		b.Fatal(err)
	}
	if _, err := l.review.Execute(ctx, l.vault); err != nil {
		b.Fatal(err)
	}

	b.Run("FrontDoor", func(b *testing.B) {
		for b.Loop() {
			if _, err := l.counter.Execute(ctx, l.vault); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("Session", func(b *testing.B) {
		for b.Loop() {
			if _, err := l.sat.Execute(ctx, l.vault, flashcards.Scope{}); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("History", func(b *testing.B) {
		for b.Loop() {
			if _, err := l.review.Execute(ctx, l.vault); err != nil {
				b.Fatal(err)
			}
		}
	})

	uncounted := flashcards.NewCountReviews(l.logs, reviewjson.Codec{}, l.schedules, getToday(), vaulttest.NewClock())
	b.Run("HistoryUncounted", func(b *testing.B) {
		for b.Loop() {
			if _, err := uncounted.Execute(ctx, l.vault); err != nil {
				b.Fatal(err)
			}
		}
	})
}

// counting is a vault's files with a tally of what was opened, by path.
type counting struct {
	ports.VaultReaders
	reads map[string]int
}

func (c counting) Open(v domain.Vault) (ports.VaultReader, error) {
	reader, err := c.VaultReaders.Open(v)
	if err != nil {
		return nil, err
	}
	return countingReader{VaultReader: reader, reads: c.reads}, nil
}

type countingReader struct {
	ports.VaultReader
	reads map[string]int
}

func (c countingReader) Read(ctx context.Context, path string) ([]byte, error) {
	c.reads[path]++
	return c.VaultReader.Read(ctx, path)
}

// tallied is a vault's answers with a tally of the files read out of them.
type tallied struct {
	ports.LogStores
	reads map[string]int
}

func (s tallied) Open(v domain.Vault) (ports.LogStore, error) {
	store, err := s.LogStores.Open(v)
	if err != nil {
		return nil, err
	}
	return talliedStore{LogStore: store, reads: s.reads}, nil
}

type talliedStore struct {
	ports.LogStore
	reads map[string]int
}

func (s talliedStore) ReadLog(ctx context.Context, name string) ([]byte, error) {
	s.reads[name]++
	return s.LogStore.ReadLog(ctx, name)
}

// lookups is a vault's links with a tally of the notes whose links were looked
// up, by path.
type lookups struct {
	ports.LinkQueries
	looks map[string]int
}

func (a lookups) ListLinks(ctx context.Context, vaultID domain.VaultID, from string) ([]domain.ResolvedLink, error) {
	a.looks[from]++
	return a.LinkQueries.ListLinks(ctx, vaultID, from)
}

// A cache that cannot be written is reported where a report is wanted, and the
// schedules and the counts are returned all the same. A cache that is written
// is not reported.
func TestSchedulesAndCounts_ReportOnlyAFailedCacheWrite(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())
	on := review.CardID{Card: "k7m2xq9fzp", Template: "Recognize"}
	if _, err := s.run(t, vaulttest.GetEpoch()).Answer(t.Context(), on, review.Good, 0); err != nil {
		t.Fatal(err)
	}
	var reported []string
	report := func(what string, err error) {
		if err == nil {
			t.Errorf("%q was reported with no error", what)
		}
		reported = append(reported, what)
	}

	schedules, counted := s.schedules, s.counted
	schedules.Cache, counted.Cache = unwritableCache{}, unwritableCache{}
	if _, err := schedules.Execute(t.Context(), s.vault); err != nil {
		t.Errorf("the schedules with nothing to report to failed: %v", err)
	}
	if _, err := counted.Execute(t.Context(), s.vault); err != nil {
		t.Errorf("the counts with nothing to report to failed: %v", err)
	}

	schedules.Report, counted.Report = report, report
	schedules.Cache, counted.Cache = s.env.Ports.GetScheduleStore("kept-schedules"), s.env.Ports.GetScheduleStore("kept-days")
	if _, err := schedules.Execute(t.Context(), s.vault); err != nil {
		t.Fatal(err)
	}
	if _, err := counted.Execute(t.Context(), s.vault); err != nil {
		t.Fatal(err)
	}
	if len(reported) != 0 {
		t.Errorf("a cache that was written reported %v", reported)
	}

	schedules.Cache, counted.Cache = unwritableCache{}, unwritableCache{}
	if _, err := schedules.Execute(t.Context(), s.vault); err != nil {
		t.Errorf("the schedules failed with the cache: %v", err)
	}
	if _, err := counted.Execute(t.Context(), s.vault); err != nil {
		t.Errorf("the counts failed with the cache: %v", err)
	}
	want := []string{"keep the schedules of " + string(s.vault.ID), "keep the count of reviews of " + string(s.vault.ID)}
	if !slices.Equal(reported, want) {
		t.Errorf("reported %v, want %v", reported, want)
	}
}

var errUnwritable = errors.New("the cache cannot be written")

// unwritableCache holds nothing and refuses every write.
type unwritableCache struct{}

func (unwritableCache) Read(context.Context, domain.VaultID) ([]byte, error) {
	return nil, fs.ErrNotExist
}

func (unwritableCache) Write(context.Context, domain.VaultID, []byte) error { return errUnwritable }
