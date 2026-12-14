package flashcards_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/adapter/reviewjson"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/vaulttest"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/ulid"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
	machineclock "github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/adapter/clock"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/ports"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/flashcards"
)

// A run file is listed and then removed by another machine's synchronizer before
// it can be read. That is a missing file, not a vault whose history cannot be
// read: every other recorded answer remains valid.
func TestARunTakenAwayBeforeItWasReadIsMissing(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())
	store, err := s.logs.Open(s.vault)
	if err != nil {
		t.Fatal(err)
	}

	ran, err := flashcards.Log{Stores: s.logs, Format: reviewjson.Codec{}}.ReadFile(t.Context(), store, ports.Entry{
		Run: "01ARZ3NDEKTSV4RRFFQ69G5FAV",
	})
	if err != nil {
		t.Fatalf("a run that is no longer there was trouble: %v", err)
	}
	if !ran.IsGone {
		t.Error("a run that is no longer there did not say so")
	}
	if len(ran.Answers) != 0 {
		t.Errorf("a run that is no longer there held %d answers", len(ran.Answers))
	}
}

// What a vault holds is every answer of every run, and the runs it was read
// from at the length they were read at — which is what a cache is measured
// against.
func TestWhatAVaultContainsIsEveryRunItWasReadFrom(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())
	on := review.CardID{Card: "k7m2xq9fzp", Template: "Recognize"}
	other := review.CardID{Card: "zpqrstvwxy", Template: "Recognize"}

	if _, err := s.run(t, vaulttest.GetEpoch().AddDate(0, 0, -1)).Answer(
		t.Context(), on, review.Good, 0,
	); err != nil {
		t.Fatal(err)
	}
	if _, err := s.run(t, vaulttest.GetEpoch()).Answer(t.Context(), other, review.Good, 0); err != nil {
		t.Fatal(err)
	}

	target, err := flashcards.Log{Stores: s.logs, Format: reviewjson.Codec{}}.Read(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if len(target.Answers) != 2 {
		t.Errorf("the vault holds %d answers, want the two written", len(target.Answers))
	}
	if len(target.Files) != 2 {
		t.Errorf("read from %d runs, want the two sessions", len(target.Files))
	}
	for _, one := range target.Files {
		if one.Size == 0 {
			t.Errorf("%s was read at no length at all", one.Run)
		}
	}
	if target.Skipped != 0 {
		t.Errorf("%d lines could not be acted on, want none", target.Skipped)
	}
}

// phantom is a vault's store that lists one run that is not there. It is a
// synchronizer taking a file away between the listing and the reading, which is
// the one moment nothing else can arrange.
type phantom struct {
	ports.LogStores
	name string
}

func (p phantom) Open(v domain.Vault) (ports.LogStore, error) {
	store, err := p.LogStores.Open(v)
	if err != nil {
		return nil, err
	}
	return listing{LogStore: store, name: p.name}, nil
}

type listing struct {
	ports.LogStore
	name string
}

func (l listing) ListLogs(ctx context.Context) ([]ports.Entry, error) {
	target, err := l.LogStore.ListLogs(ctx)
	if err != nil {
		return nil, err
	}
	return append(target, ports.Entry{Run: l.name, Size: 120}), nil
}

// A run taken away between the listing and the reading is left out, and the
// runs that are still there are read. A vault's history is not rejected because
// another machine tidied up while this one was reading.
func TestARunTakenAwayIsLeftOutAndTheRestAreRead(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())
	on := review.CardID{Card: "k7m2xq9fzp", Template: "Recognize"}
	if _, err := s.run(t, vaulttest.GetEpoch()).Answer(t.Context(), on, review.Good, 0); err != nil {
		t.Fatal(err)
	}

	removed := phantom{LogStores: s.logs, name: "01ARZ3NDEKTSV4RRFFQ69G5FAV"}
	target, err := flashcards.Log{Stores: removed, Format: reviewjson.Codec{}}.Read(t.Context(), s.vault)
	if err != nil {
		t.Fatalf("a run taken away failed the whole history: %v", err)
	}
	if len(target.Answers) != 1 {
		t.Errorf("the vault holds %d answers, want the one written", len(target.Answers))
	}
	if len(target.Files) != 1 {
		t.Errorf("read from %d runs, want the one that is there", len(target.Files))
	}
}

// reordered is a vault's store whose listing alternates between ascending and
// descending order on each call, because a directory listing is not guaranteed to
// keep the same order across two calls.
type reordered struct {
	ports.LogStore
	reverse bool
}

func (r *reordered) ListLogs(ctx context.Context) ([]ports.Entry, error) {
	target, err := r.LogStore.ListLogs(ctx)
	if err != nil {
		return nil, err
	}
	out := slices.Clone(target)
	if r.reverse {
		slices.Reverse(out)
	}
	r.reverse = !r.reverse
	return out, nil
}

// reorderedStores opens the one store whose listing order flips on every call, so
// the listing of the same vault keeps flipping across all calls that request it.
type reorderedStores struct {
	ports.LogStores
	store *reordered
}

func (s *reorderedStores) Open(v domain.Vault) (ports.LogStore, error) {
	if s.store == nil {
		inner, err := s.LogStores.Open(v)
		if err != nil {
			return nil, err
		}
		s.store = &reordered{LogStore: inner}
	}
	return s.store, nil
}

// GetLogFiles sorts what the store lists, so the same runs are returned in the same
// order whatever order the store's own listing returned them in.
func TestGetLogFilesSortsWhateverOrderTheStoreLists(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())
	on := review.CardID{Card: "k7m2xq9fzp", Template: "Recognize"}
	for _, item := range []time.Time{
		vaulttest.GetEpoch().AddDate(0, 0, -2),
		vaulttest.GetEpoch().AddDate(0, 0, -1),
		vaulttest.GetEpoch(),
	} {
		if _, err := s.run(t, item).Answer(t.Context(), on, review.Good, 0); err != nil {
			t.Fatal(err)
		}
	}

	log := flashcards.Log{Stores: &reorderedStores{LogStores: s.logs}, Format: reviewjson.Codec{}}
	first, err := log.GetLogFiles(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	second, err := log.GetLogFiles(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 3 || len(second) != 3 {
		t.Fatalf("listed %d and then %d files, want the three runs each time", len(first), len(second))
	}
	byName := func(a, b ports.Entry) int { return strings.Compare(a.Run, b.Run) }
	for _, one := range [][]ports.Entry{first, second} {
		if !slices.IsSortedFunc(one, byName) {
			t.Errorf("%v is not sorted by name", one)
		}
	}
	for entry := range first {
		if first[entry].Run != second[entry].Run {
			t.Errorf("the same runs came back in another order: %v then %v", first, second)
		}
	}
}

// refusing is a vault's store that cannot be read at all, as with an unavailable
// disk or a folder with closed permissions.
type refusing struct {
	ports.LogStores
}

func (r refusing) Open(v domain.Vault) (ports.LogStore, error) {
	store, err := r.LogStores.Open(v)
	if err != nil {
		return nil, err
	}
	return closed{LogStore: store}, nil
}

type closed struct{ ports.LogStore }

var errClosed = errors.New("the folder cannot be read")

func (closed) ReadLog(context.Context, string) ([]byte, error) {
	return nil, errClosed
}

// A vault whose answers cannot be read is not a vault with no answers. The
// difference is the user's whole history, so the read fails with an error and does
// not count as zero.
func TestAVaultWhoseAnswersCannotBeReadIsRefused(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())
	on := review.CardID{Card: "k7m2xq9fzp", Template: "Recognize"}
	if _, err := s.run(t, vaulttest.GetEpoch()).Answer(t.Context(), on, review.Good, 0); err != nil {
		t.Fatal(err)
	}

	if _, err := (flashcards.Log{Stores: refusing{LogStores: s.logs}, Format: reviewjson.Codec{}}).Read(
		t.Context(), s.vault,
	); !errors.Is(err, errClosed) {
		t.Errorf("a folder that cannot be read came back with %v", err)
	}

	counter := flashcards.NewCountReviews(refusing{LogStores: s.logs}, reviewjson.Codec{}, s.schedules, getToday(), vaulttest.NewClock())
	if _, err := counter.Execute(t.Context(), s.vault); !errors.Is(err, errClosed) {
		t.Errorf("the counting came back with %v", err)
	}
}

// A vault folder that is gone mid-session is not somewhere to go on answering
// into. An unmounted disk and a sync folder that vanished leave a path the
// application would fill with a stub, and an evening of answers in it is
// shadowed the moment the real vault is returned.
func TestASessionIntoAVaultThatIsMissingStops(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())
	on := review.CardID{Card: "k7m2xq9fzp", Template: "Recognize"}
	writing := s.run(t, vaulttest.GetEpoch())
	if _, err := writing.Answer(t.Context(), on, review.Good, 0); err != nil {
		t.Fatal(err)
	}

	if err := os.RemoveAll(s.vault.Path); err != nil {
		t.Fatal(err)
	}

	if _, err := writing.Answer(t.Context(), on, review.Good, 0); err == nil {
		t.Error("an answer into a folder that is no longer the vault said it landed")
	}
	if _, err := os.Stat(s.vault.Path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the vault was made again to answer into: %v", err)
	}

	log := flashcards.Log{Stores: s.logs, Format: reviewjson.Codec{}}
	if _, err := log.Read(t.Context(), s.vault); err == nil {
		t.Error("the history of a vault that is gone was read as no history at all")
	}
}

// brimming is a store that accepts one append and rejects every later one,
// which simulates a disk filling up during a session.
type brimming struct {
	ports.LogStores
	store *filling
}

func (b *brimming) Open(v domain.Vault) (ports.LogStore, error) {
	if b.store == nil {
		store, err := b.LogStores.Open(v)
		if err != nil {
			return nil, err
		}
		b.store = &filling{LogStore: store}
	}
	return b.store, nil
}

type filling struct {
	ports.LogStore
	callCount int
}

var errNoSpace = errors.New("no room left on the disk")

func (f *filling) AppendLog(ctx context.Context, name string, content []byte) error {
	f.callCount++
	if f.callCount > 1 {
		return errNoSpace
	}
	return f.LogStore.AppendLog(ctx, name, content)
}

// A run whose append did not land stops. The file it was writing ends where a
// line ends, and going on would put the next answer behind whatever landed.
func TestARunWhoseAppendDidNotLandStops(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())
	on := review.CardID{Card: "k7m2xq9fzp", Template: "Recognize"}

	full := &brimming{LogStores: s.logs}
	run, err := flashcards.Log{Stores: full, Entropy: machineclock.Entropy{}, Format: reviewjson.Codec{}}.Open(t.Context(), s.vault, vaulttest.GetEpoch())
	if err != nil {
		t.Fatal(err)
	}
	writing := newTimedRun(run, vaulttest.NewClock())

	if _, err := writing.Answer(t.Context(), on, review.Good, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := writing.Answer(t.Context(), on, review.Good, 0); !errors.Is(err, errNoSpace) {
		t.Fatalf("an answer that did not land came back with %v", err)
	}
	if _, err := writing.Answer(t.Context(), on, review.Good, 0); !errors.Is(err, errNoSpace) {
		t.Errorf("the answer after it came back with %v", err)
	}
	if full.store.callCount != 2 {
		t.Errorf("the run wrote to the file %d times, want it to stop at the one that did not land",
			full.store.callCount)
	}

	target, err := flashcards.Log{Stores: s.logs, Format: reviewjson.Codec{}}.Read(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if len(target.Answers) != 1 || target.Skipped != 0 {
		t.Errorf("the vault holds %d answers and %d lines it could not act on, want the one that landed",
			len(target.Answers), target.Skipped)
	}
}

// A run file that cannot be read counts as one failed run, not as the whole
// window. The reader already skips a torn line and counts it, and a file that
// cannot be opened is the same event: every other recorded answer is
// returned.
func TestARunThatCannotBeOpenedIsCountedAndTheRestAreRead(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())
	on := review.CardID{Card: "k7m2xq9fzp", Template: "Recognize"}

	yesterday := vaulttest.GetEpoch().AddDate(0, 0, -1)
	yesterdayRun, err := flashcards.Log{Stores: s.logs, Entropy: machineclock.Entropy{}, Format: reviewjson.Codec{}}.Open(t.Context(), s.vault, yesterday)
	if err != nil {
		t.Fatal(err)
	}
	yesterdaySession := newTimedRun(yesterdayRun, newFakeClock(yesterday))
	if _, err := yesterdaySession.Answer(t.Context(), on, review.Good, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.run(t, vaulttest.GetEpoch()).Answer(t.Context(), on, review.Good, 0); err != nil {
		t.Fatal(err)
	}
	s.env.Store.Refuse(yesterdayRun.GetName()+".jsonl", fs.ErrPermission)

	target, err := flashcards.Log{Stores: s.logs, Format: reviewjson.Codec{}}.Read(t.Context(), s.vault)
	if err != nil {
		t.Fatalf("one file nobody may open failed the whole history: %v", err)
	}
	if len(target.Answers) != 1 {
		t.Errorf("the vault holds %d answers, want the one that could be read", len(target.Answers))
	}
	if len(target.Files) != 1 {
		t.Errorf("read from %d runs, want the one that could be read", len(target.Files))
	}
	if target.Skipped != 1 {
		t.Errorf("%d could not be acted on, want the one file that could not be opened",
			target.Skipped)
	}

	if _, err := s.session(getToday()).Execute(t.Context(), s.vault, flashcards.Scope{}); err != nil {
		t.Errorf("starting a session came back with %v", err)
	}
	if _, err := s.counted.Execute(t.Context(), s.vault); err != nil {
		t.Errorf("the counting came back with %v", err)
	}
}

// A vault with no reviews has no folder and no files, which is a valid empty
// result and not a failure.
func TestAnUnreviewedVaultContainsNoRuns(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())

	target, err := flashcards.Log{Stores: s.logs, Format: reviewjson.Codec{}}.Read(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if len(target.Answers) != 0 || len(target.Files) != 0 {
		t.Errorf("read %+v", target)
	}
}

// A loaded log works its order out once, however many callers ask for it.
func TestALoadedLogIsInsertInOrderOnce(t *testing.T) {
	t.Parallel()
	l := load(t, loadCards, loadDays, loadPerDay)

	target, err := l.logRead(t)
	if err != nil {
		t.Fatal(err)
	}
	first, again := target.GetHistory(), target.GetHistory()
	if len(first) != loadDays*loadPerDay {
		t.Fatalf("the log came to %d answers where the vault holds %d",
			len(first), loadDays*loadPerDay)
	}
	if &first[0] != &again[0] {
		t.Error("the log was put in order twice")
	}
}

// An answer belongs to one card through one review card. A line missing either
// identifier is rejected before it is written, so it never enters the log for
// later reads to skip.
func TestAnAnswerReturnsWhichCardAndThroughWhichCard(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())
	record := s.run(t, vaulttest.GetEpoch())

	for _, on := range []review.CardID{
		{Card: "", Template: "Recognize"},
		{Card: "k7m2xq9fzp", Template: ""},
		{},
	} {
		if _, err := record.Answer(t.Context(), on, review.Good, 0); err == nil {
			t.Errorf("an answer on %+v was written", on)
		}
	}

	target, err := flashcards.Log{Stores: s.logs, Format: reviewjson.Codec{}}.Read(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if len(target.Answers) != 0 {
		t.Errorf("the vault holds %d answers, want none", len(target.Answers))
	}
}

// A Record built with no clock returns an error for an answer and does not panic.
func TestRecord_ErrorsWithoutClock(t *testing.T) {
	t.Parallel()
	on := review.CardID{Card: "k7m2xq9fzp", Template: "Recognize"}

	if _, err := (flashcards.Record{}).Answer(t.Context(), nil, on, review.Good, 0); err == nil {
		t.Error("an answer stamped by no clock was written")
	}
	if _, err := (flashcards.Record{}).TakeBack(t.Context(), nil, "a"); err == nil {
		t.Error("a taking back stamped by no clock was written")
	}
}

// A run, an answer and a taking back each get an identifier made from entropy.
// With no entropy none of them is opened or written.
func TestNothingIsWrittenWithoutEntropyForItsIdentifier(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())
	now := vaulttest.GetEpoch()
	on := review.CardID{Card: "k7m2xq9fzp", Template: "Recognize"}

	if _, err := (flashcards.Log{Stores: s.logs, Format: reviewjson.Codec{}}).Open(
		t.Context(), s.vault, now,
	); !errors.Is(err, ulid.ErrNoEntropy) {
		t.Errorf("a run opened with no entropy came back with %v", err)
	}

	run, err := flashcards.Log{Stores: s.logs, Entropy: machineclock.Entropy{}, Format: reviewjson.Codec{}}.Open(
		t.Context(), s.vault, now,
	)
	if err != nil {
		t.Fatal(err)
	}
	record := flashcards.NewRecord(newFakeClock(now), nil)
	if _, err := record.Answer(t.Context(), run, on, review.Good, 0); !errors.Is(err, ulid.ErrNoEntropy) {
		t.Errorf("an answer with no entropy came back with %v", err)
	}
	if _, err := record.TakeBack(t.Context(), run, "01ARZ3NDEKTSV4RRFFQ69G5FAV"); !errors.Is(err, ulid.ErrNoEntropy) {
		t.Errorf("a taking back with no entropy came back with %v", err)
	}

	if target := getRunFiles(t, s); len(target) != 0 {
		t.Errorf("the vault holds runs %v, want none", target)
	}
}

// Taking back an answer names the answer to take back. The call does not guess
// which of the session's answers is meant.
func TestTakingBackNamesTheAnswerItConsumesBack(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())

	if _, err := s.run(t, vaulttest.GetEpoch()).TakeBack(t.Context(), ""); !errors.Is(err, flashcards.ErrNoAnswer) {
		t.Errorf("an answer taken back without naming one came back with %v", err)
	}
}

// A run is known by the file it writes, which is what the counting is kept
// against: a run of the same name and length holds the same answers.
func TestARunIsKnownByTheFileItWrites(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())
	on := review.CardID{Card: "k7m2xq9fzp", Template: "Recognize"}

	now := vaulttest.GetEpoch()
	run, err := flashcards.Log{Stores: s.logs, Entropy: machineclock.Entropy{}, Format: reviewjson.Codec{}}.Open(t.Context(), s.vault, now)
	if err != nil {
		t.Fatal(err)
	}
	record := newTimedRun(run, newFakeClock(now))
	if _, err := record.Answer(t.Context(), on, review.Good, 0); err != nil {
		t.Fatal(err)
	}

	name := run.GetName()
	target := getRunFiles(t, s)
	if len(target) != 1 || target[0] != name+".jsonl" {
		t.Errorf("the run is known as %q and the vault holds %v", name, target)
	}
}

// The history screen opens each run file once. The days behind and the days
// ahead are two questions of one read.
func TestTheHistoryOpensEachRunFileOnce(t *testing.T) {
	t.Parallel()
	l := load(t, loadCards, loadDays, loadPerDay)
	ctx := t.Context()

	firstLoad := l.countLoads(t, func() error { _, err := l.review.Execute(ctx, l.vault); return err })
	if firstLoad.Opened != loadDays {
		t.Errorf("opened %d run files where the vault holds %d", firstLoad.Opened, loadDays)
	}
	if firstLoad.Listed != 1 {
		t.Errorf("listed the log %d times", firstLoad.Listed)
	}

	secondLoad := l.countLoads(t, func() error { _, err := l.review.Execute(ctx, l.vault); return err })
	if secondLoad.Opened != loadDays {
		t.Errorf("a warm request opened %d run files where the vault holds %d",
			secondLoad.Opened, loadDays)
	}
}

// What the screen shows is what it showed: the days, the streak, the answers,
// what is still to come and how much was recalled.
func TestTheHistoryShowsWhatItShowed(t *testing.T) {
	t.Parallel()
	l := load(t, loadCards, loadDays, loadPerDay)
	ctx := t.Context()

	first, err := l.review.Execute(ctx, l.vault)
	if err != nil {
		t.Fatal(err)
	}
	again, err := l.review.Execute(ctx, l.vault)
	if err != nil {
		t.Fatal(err)
	}

	if first.Answered != loadDays*loadPerDay {
		t.Errorf("counted %d answers where the vault holds %d",
			first.Answered, loadDays*loadPerDay)
	}
	if len(first.Days) != loadDays {
		t.Errorf("counted %d days where the vault was answered on %d",
			len(first.Days), loadDays)
	}
	if first.Answered != again.Answered || first.Streak != again.Streak {
		t.Errorf("%d answers over a streak of %d, then %d over %d",
			first.Answered, first.Streak, again.Answered, again.Streak)
	}
	if len(first.Due) != len(again.Due) || len(first.Retained) != len(again.Retained) {
		t.Errorf("%d days ahead and %d behind, then %d and %d",
			len(first.Due), len(first.Retained), len(again.Due), len(again.Retained))
	}
	for day, was := range first.Days {
		if now := again.Days[day]; now != was {
			t.Errorf("%s came to %+v, and was %+v", day, now, was)
		}
	}
	for day, was := range first.Retained {
		if now := again.Retained[day]; now != was {
			t.Errorf("%s kept %+v, and was %+v", day, now, was)
		}
	}
}

// The history counts one day of review for each day the vault was answered on,
// whatever the hour it is read at.
func TestTheHistoryCountsTheSameDaysAtAnyHour(t *testing.T) {
	t.Parallel()
	for _, item := range []time.Time{
		time.Date(2026, time.October, 17, 23, 59, 0, 0, time.UTC),
		time.Date(2026, time.October, 18, 0, 1, 0, 0, time.UTC),
		time.Date(2026, time.October, 18, 3, 45, 0, 0, time.UTC),
		time.Date(2026, time.October, 18, 4, 1, 0, 0, time.UTC),
	} {
		t.Run(item.Format("15:04"), func(t *testing.T) {
			t.Parallel()
			l := loadAt(t, newFakeClock(item), loadCards, loadDays, loadPerDay)

			got, err := l.review.Execute(t.Context(), l.vault)
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Days) != loadDays {
				t.Errorf("counted %d days where the vault was answered on %d",
					len(got.Days), loadDays)
			}
			if got.Streak != loadDays {
				t.Errorf("a streak of %d where the vault was answered on the %d days before",
					got.Streak, loadDays)
			}
			if got.Answered != loadDays*loadPerDay {
				t.Errorf("counted %d answers where the vault holds %d",
					got.Answered, loadDays*loadPerDay)
			}
		})
	}
}

// fullDisk is a store whose every append is rejected, as on a full disk.
type fullDisk struct{ ports.LogStores }

func (f fullDisk) Open(v domain.Vault) (ports.LogStore, error) {
	store, err := f.LogStores.Open(v)
	if err != nil {
		return nil, err
	}
	return refusedAppends{LogStore: store}, nil
}

type refusedAppends struct{ ports.LogStore }

func (refusedAppends) AppendLog(context.Context, string, []byte) error { return errNoSpace }

// The window sends the answers of one run as they are given, so two of them can
// be appended at once, and the run that stops is read and written by both.
func TestConcurrentAppendsToAFailingRunAllReturnTheFailure(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())
	run, err := flashcards.Log{Stores: fullDisk{LogStores: s.logs}, Entropy: machineclock.Entropy{}, Format: reviewjson.Codec{}}.Open(
		t.Context(), s.vault, vaulttest.GetEpoch())
	if err != nil {
		t.Fatal(err)
	}

	errs := make([]error, 8)
	var group sync.WaitGroup
	for i := range errs {
		group.Go(func() {
			errs[i] = run.Append(t.Context(), review.Answer{
				ID:         fmt.Sprintf("01J%d", i),
				ReviewCard: review.CardID{Card: "k7m2xq9fzp", Template: "Recognize"},
				At:         vaulttest.GetEpoch(),
				Rating:     review.Good,
			})
		})
	}
	group.Wait()
	for i, err := range errs {
		if !errors.Is(err, errNoSpace) {
			t.Errorf("append %d into a full disk came back with %v", i, err)
		}
	}
}
