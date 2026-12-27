package flashcards_test

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/adapter/reviewjson"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
	machineclock "github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/adapter/clock"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/vaulttest"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/ports"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/cards"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/flashcards"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/presets"
)

// An answer is written to the vault's own folder and read back at the next
// launch: the card is answered.
func TestAnAnswerIsSavedDownAndReadBack(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())
	when := vaulttest.GetEpoch()
	on := review.CardID{Card: "k7m2xq9fzp", Template: "Recognize"}

	if _, err := s.run(t, when).Answer(t.Context(), on, review.Good, 4*time.Second); err != nil {
		t.Fatal(err)
	}

	schedules, err := s.schedules.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	got, target := schedules[on]
	if !target {
		t.Fatalf("the answer left no schedule: %+v", schedules)
	}
	if got.IsNew() || got.Reps != 1 {
		t.Errorf("schedule = %+v, want one answer behind it", got)
	}
	if !got.Due.After(when) {
		t.Errorf("due %v, which is not after the answer at %v", got.Due, when)
	}
}

// A withdrawn answer is not counted, and the card is unanswered again.
func TestAnAnswerTakenBackPreservesTheCardUnanswered(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())
	when := vaulttest.GetEpoch()
	on := review.CardID{Card: "k7m2xq9fzp", Template: "Recognize"}

	record := s.run(t, when)
	provided, err := record.Answer(t.Context(), on, review.Good, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := record.TakeBack(t.Context(), provided.ID); err != nil {
		t.Fatal(err)
	}

	schedules, err := s.schedules.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if _, target := schedules[on]; target {
		t.Errorf("the answer was taken back and the schedule stands: %+v", schedules)
	}
}

// to say about their own recall.
func TestAnAnswerOutsideTheFourIsRefused(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())
	record := s.run(t, vaulttest.GetEpoch())

	if _, err := record.Answer(
		t.Context(), review.CardID{Card: "k7m2xq9fzp", Template: "Recognize"}, review.Rating(9), 0,
	); err == nil {
		t.Error("a rating of nine was written down")
	}
}

// A session orders cards that are due or already answered before new cards,
// with the longest-waiting card first.
func TestASessionAsksWhatIsDueBeforeWhatIsNew(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())
	long := vaulttest.GetEpoch().Add(-30 * 24 * time.Hour)
	recent := vaulttest.GetEpoch().Add(-3 * 24 * time.Hour)

	waited := review.CardID{Card: "k7m2xq9fzp", Template: "Recognize"}
	lately := review.CardID{Card: "zpqrstvwxy", Template: "Recognize"}
	if _, err := s.run(t, long).Answer(t.Context(), waited, review.Good, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.run(t, recent).Answer(t.Context(), lately, review.Good, 0); err != nil {
		t.Fatal(err)
	}

	session, err := s.session(getToday()).Execute(t.Context(), s.vault, flashcards.Scope{})
	if err != nil {
		t.Fatal(err)
	}
	request := session.Queue
	if len(request) < 2 {
		t.Fatalf("asked %d", len(request))
	}
	if request[0].ID != waited {
		t.Errorf("asked %+v first, want the one waiting longest", request[0].ID)
	}
	for i, one := range request {
		if !one.Schedule.IsNew() {
			continue
		}
		for _, after := range request[i:] {
			if !after.Schedule.IsNew() {
				t.Errorf("unreached card at %d precedes reached card", i)
				break
			}
		}
		break
	}
}

// A session over one deck presents that deck's cards and no others.
func TestASessionOverOneDeckAsksThatDeckAlone(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())

	session, err := s.session(getToday()).Execute(t.Context(), s.vault, flashcards.Scope{Deck: "decks/Words.md"})
	if err != nil {
		t.Fatal(err)
	}
	request := session.Queue
	if len(request) != 1 || request[0].Deck != "decks/Words.md" || request[0].ID.Card != "3f4g5h6j7k" {
		t.Errorf("asked %+v, want the one card of that deck", request)
	}
}

// A cache read back returns the same values as a replay of the answers, to the
// last number. It cannot schedule a card on a day that was never computed.
func TestACacheReadBackReturnsWhatTheAnswersSay(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())
	on := review.CardID{Card: "k7m2xq9fzp", Template: "Recognize"}
	when := vaulttest.GetEpoch().Add(-72 * time.Hour)

	record := s.run(t, when)
	for _, r := range []review.Rating{review.Good, review.Again, review.Hard, review.Easy} {
		if _, err := record.Answer(t.Context(), on, r, time.Second); err != nil {
			t.Fatal(err)
		}
	}

	// The first working out fills the cache; the second is answered from it.
	if _, err := s.schedules.Execute(t.Context(), s.vault); err != nil {
		t.Fatal(err)
	}
	cached, err := s.schedules.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}

	target, err := flashcards.Log{Stores: s.logs, Format: reviewjson.Codec{}}.Read(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	replayed := review.SortAnswers(target.Answers).Replay(getToday(), review.ScheduleBy(review.NewFSRS()))

	if len(cached) != len(replayed) {
		t.Fatalf("the cache holds %d review cards and the answers say %d", len(cached), len(replayed))
	}
	for reviewCard, want := range replayed {
		if got := cached[reviewCard]; got != want {
			t.Errorf("the cache says %+v for %+v, the answers say %+v", got, reviewCard, want)
		}
	}
}

// A cache of a shape this build does not know is thrown away, because what it
// means is what the build that wrote it meant.
func TestACacheOfAShapeThisBuildDoesNotKnowIsThrownAway(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())
	on := review.CardID{Card: "k7m2xq9fzp", Template: "Recognize"}
	invented := review.CardID{Card: "nobodyhasit", Template: "Recognize"}

	if _, err := s.run(t, vaulttest.GetEpoch()).Answer(t.Context(), on, review.Good, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.schedules.Execute(t.Context(), s.vault); err != nil {
		t.Fatal(err)
	}
	rewrite(t, s, func(was *plantedCache) {
		was.V++
		was.ReviewCards = append(was.ReviewCards, plantedCard{
			Card: invented.Card, Template: invented.Template,
			Due: formatTime(vaulttest.GetEpoch()), Last: formatTime(vaulttest.GetEpoch()), Reps: 7,
		})
	})

	got, err := s.schedules.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if _, target := got[invented]; target {
		t.Error("a cache of another shape was read")
	}
	if got[on].Reps != 1 {
		t.Errorf("the answers were not read again: %+v", got[on])
	}
}

// What was worked out is kept between launches, and a run the cache has not seen
// is the whole history read again.
func TestARunTheCacheHasNotObservedIsCountedIn(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())
	on := review.CardID{Card: "k7m2xq9fzp", Template: "Recognize"}
	when := vaulttest.GetEpoch().Add(-24 * time.Hour)

	if _, err := s.run(t, when).Answer(t.Context(), on, review.Good, 0); err != nil {
		t.Fatal(err)
	}
	first, err := s.schedules.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if first[on].Reps != 1 {
		t.Fatalf("one answer left %d behind it", first[on].Reps)
	}

	// A second run writes a second file, as when a file arrives from another
	// machine after the first was counted.
	if _, err := s.run(t, vaulttest.GetEpoch()).Answer(t.Context(), on, review.Good, 0); err != nil {
		t.Fatal(err)
	}
	second, err := s.schedules.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if second[on].Reps != 2 {
		t.Errorf("two answers left %d behind them", second[on].Reps)
	}
}

// A session appends to one file all evening, so what was worked out before an
// answer was written is out of date the moment it is. A cache that went by the
// names alone would call itself current and never count the rest of the file.
func TestAnAnswerAppendedToARunAlreadyCountedIsCountedIn(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())
	on := review.CardID{Card: "k7m2xq9fzp", Template: "Recognize"}
	record := s.run(t, vaulttest.GetEpoch())

	if _, err := record.Answer(t.Context(), on, review.Good, 0); err != nil {
		t.Fatal(err)
	}
	first, err := s.schedules.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if first[on].Reps != 1 {
		t.Fatalf("one answer left %d behind it", first[on].Reps)
	}

	// The same session and file: a second answer appended under the name the cache
	// already contains.
	if _, err := record.Answer(t.Context(), on, review.Good, 0); err != nil {
		t.Fatal(err)
	}
	second, err := s.schedules.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if second[on].Reps != 2 {
		t.Errorf("two answers left %d behind them", second[on].Reps)
	}
}

// An answer taken back in the session it was given in is not counted, for the
// same reason: the line is appended to a file already read.
func TestAnAnswerTakenBackInTheSameRunIsNotCounted(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())
	on := review.CardID{Card: "k7m2xq9fzp", Template: "Recognize"}
	record := s.run(t, vaulttest.GetEpoch())

	provided, err := record.Answer(t.Context(), on, review.Good, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.schedules.Execute(t.Context(), s.vault); err != nil {
		t.Fatal(err)
	}

	if _, err := record.TakeBack(t.Context(), provided.ID); err != nil {
		t.Fatal(err)
	}
	after, err := s.schedules.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if _, target := after[on]; target {
		t.Errorf("the answer was taken back and the schedule stands: %+v", after[on])
	}
}

// An answer at 02:00 belongs to the day before while days begin at 04:00, and to
// its own date once they begin at midnight. The run file has not changed, and the
// counts kept for it were made under the old start.
func TestCountReviewsRecountsAfterTheDayStartChanges(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())
	on := review.CardID{Card: "k7m2xq9fzp", Template: "Recognize"}
	at := time.Date(2026, time.March, 10, 2, 0, 0, 0, time.UTC)
	if _, err := s.run(t, at).Answer(t.Context(), on, review.Good, 0); err != nil {
		t.Fatal(err)
	}
	kept := s.env.Ports.GetScheduleStore("counts")

	atFour := flashcards.NewCountReviews(s.logs, reviewjson.Codec{}, s.schedules, review.Day{Starts: 4 * time.Hour, In: time.UTC}, newFakeClock(at))
	atFour.Cache = kept
	before, err := atFour.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if got := before.Days["2026-03-09"].Answered; got != 1 {
		t.Fatalf("under days beginning at 04:00, 2026-03-09 holds %d answers, want 1", got)
	}

	atMidnight := flashcards.NewCountReviews(s.logs, reviewjson.Codec{}, s.schedules, review.Day{Starts: 0, In: time.UTC}, newFakeClock(at))
	atMidnight.Cache = kept
	after, err := atMidnight.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if got := after.Days["2026-03-10"].Answered; got != 1 {
		t.Errorf("under days beginning at midnight, 2026-03-10 holds %d answers, want 1; the days are %v",
			got, after.Days)
	}
}

// A cache filled by another scheduler is thrown away and the answers are read
// again, because the numbers one scheduler carries are its own.
func TestACacheFilledByAnotherSchedulerIsThrownAway(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())
	on := review.CardID{Card: "k7m2xq9fzp", Template: "Recognize"}
	invented := review.CardID{Card: "nobodyhasit", Template: "Recognize"}

	if _, err := s.run(t, vaulttest.GetEpoch()).Answer(t.Context(), on, review.Good, 0); err != nil {
		t.Fatal(err)
	}

	// A cache another scheduler left, current in every other way and saying
	// what no reading of the answers could: the card answered seven times, and
	// a review card the vault has never held.
	other := flashcards.NewSchedules(s.logs, reviewjson.Codec{}, named{Scheduler: review.NewFSRS(), name: "another-one"}, getToday(), s.standings, s.presets)
	other.Cache = s.schedules.Cache
	if _, err := other.Execute(t.Context(), s.vault); err != nil {
		t.Fatal(err)
	}
	rewrite(t, s, func(was *plantedCache) {
		was.ReviewCards = append(was.ReviewCards, plantedCard{
			Card: invented.Card, Template: invented.Template,
			Due: formatTime(vaulttest.GetEpoch()), Last: formatTime(vaulttest.GetEpoch()), Reps: 1,
		})
		for item := range was.ReviewCards {
			was.ReviewCards[item].Reps = 7
		}
	})

	got, err := s.schedules.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if got[on].Reps != 1 {
		t.Errorf("the answers were not read again: %+v", got[on])
	}
	if _, target := got[invented]; target {
		t.Error("a review card only the other scheduler's cache names came back")
	}
}

// plantedCache is the cache file as a test writes one, which is the shape the
// scheduler reads and no more of it than a test needs.
type plantedCache struct {
	V           int           `json:"v"`
	By          string        `json:"by"`
	Files       []plantedFile `json:"files"`
	ReviewCards []plantedCard `json:"templates"`
}

type plantedFile struct {
	Name string `json:"name"`
	Size int    `json:"size"`
}

type plantedCard struct {
	Card     string `json:"card"`
	Template string `json:"template"`
	Due      string `json:"due"`
	Last     string `json:"last"`
	Reps     int    `json:"reps"`
}

func formatTime(pos time.Time) string { return pos.UTC().Format(review.TimestampLayout) }

func rewrite(t *testing.T, s vaulted, change func(*plantedCache)) {
	t.Helper()
	raw, err := s.schedules.Cache.Read(t.Context(), s.vault.ID)
	if err != nil {
		t.Fatal(err)
	}
	var was plantedCache
	if err := json.Unmarshal(raw, &was); err != nil {
		t.Fatal(err)
	}
	change(&was)
	now, err := json.Marshal(was)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.schedules.Cache.Write(t.Context(), s.vault.ID, now); err != nil {
		t.Fatal(err)
	}
}

// named is a scheduler under another name, which is what a cache is judged
// against.
type named struct {
	review.Scheduler
	name string
}

func (n named) GetName() string { return n.name }

func (s vaulted) newAssignCardIDs(index func(ctx context.Context, v domain.Vault, paths []string) error) ports.CardIDAssigner {
	return cards.NewAssignCardIDs(s.env.Queries, cards.NewRead(s.env.Ports.Readers, s.env.Queries),
		cards.NewWrite(s.env.Ports.Readers, s.env.Ports.Writers, s.env.Queries, index, vaulttest.NewClock(), machineclock.Entropy{}))
}

type failOnceLinks struct {
	ports.LinkQueries
	calls atomic.Int32
}

func (f *failOnceLinks) ListLinks(ctx context.Context, v domain.VaultID, path string) ([]domain.ResolvedLink, error) {
	if f.calls.Add(1) == 1 {
		return nil, errors.New("links boom")
	}
	return f.LinkQueries.ListLinks(ctx, v, path)
}

type statCountReaders struct {
	inner     ports.VaultReaders
	target    string
	statCalls atomic.Int32
}

func (r *statCountReaders) Open(v domain.Vault) (ports.VaultReader, error) {
	inner, err := r.inner.Open(v)
	if err != nil {
		return nil, err
	}
	return &statCountReader{VaultReader: inner, parent: r}, nil
}

type statCountReader struct {
	ports.VaultReader
	parent *statCountReaders
}

func (r *statCountReader) StatFile(ctx context.Context, path string) (domain.FileStat, error) {
	if path == r.parent.target {
		r.parent.statCalls.Add(1)
	}
	return r.VaultReader.StatFile(ctx, path)
}

func TestReviewsBudgetDividesAcrossDecksAndColdCacheSkipsExtraStat(t *testing.T) {
	t.Parallel()
	notes := vaulttest.Notes{
		"Term.md": getVault()["Term.md"],
		"Cap.md":  vaulttest.NewPreset("Cap", "---\ntype: preset\ngoal: retention\nreviews_a_day: 2\nnew_a_day: 10\nminutes_a_day: 60\n---\n"),
		"decks/A.md": vaulttest.NewDeck("---\ntype: deck\nlinks:\n  - to: Cap\n    role: ref\n    type: preset\n---\n"+
			"\n## One ^a000000001\n\n[[Term]]\n\n### Word\n\nOne\n\n### Meaning\n\n1\n"+
			"\n## Two ^a000000002\n\n[[Term]]\n\n### Word\n\nTwo\n\n### Meaning\n\n2\n", vaulttest.NewPresetLink("Cap", "Cap.md")),
		"decks/B.md": vaulttest.NewDeck("---\ntype: deck\nlinks:\n  - to: Cap\n    role: ref\n    type: preset\n---\n"+
			"\n## Three ^b000000001\n\n[[Term]]\n\n### Word\n\nThree\n\n### Meaning\n\n3\n"+
			"\n## Four ^b000000002\n\n[[Term]]\n\n### Word\n\nFour\n\n### Meaning\n\n4\n", vaulttest.NewPresetLink("Cap", "Cap.md")),
	}
	s := openVault(t, notes)
	past := vaulttest.GetEpoch().Add(-30 * 24 * time.Hour)
	rec := s.run(t, past)
	for _, cid := range []string{"a000000001", "a000000002", "b000000001", "b000000002"} {
		if _, err := rec.Answer(t.Context(), review.CardID{Card: cid, Template: "Say it"}, review.Again, time.Second); err != nil {
			t.Fatal(err)
		}
	}

	counts, err := s.newCountCardsDue(getToday()).Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if counts.Due != 2 {
		t.Fatalf("total Due = %d, want 2", counts.Due)
	}
	for _, d := range counts.Decks {
		if d.Due != 1 {
			t.Fatalf("deck %s Due = %d, want 1", d.Deck, d.Due)
		}
	}

	// CountCardsDue propagates an error from getAssignmentFrom on the first GetForDeck call.
	flakyLinks := &failOnceLinks{LinkQueries: s.links}
	flakyPresets := presets.NewOpenReads(presets.Config{
		Readers: s.env.Ports.Readers,
		Links:   flakyLinks,
		Now:     vaulttest.NewClock(),
	})
	flakyDue := flashcards.NewCountCardsDue(s.standings, s.notes, s.schedules, flakyPresets, getToday(), vaulttest.NewClock())
	if _, err := flakyDue.Execute(t.Context(), s.vault); err == nil {
		t.Fatal("expected error from getAssignmentFrom when GetForDeck fails")
	}

	// Cold cache miss in ListReviewCards does not call StatFile inside getCachedCards before parseDeck.
	counting := &statCountReaders{inner: s.env.Ports.Readers, target: "decks/A.md"}
	coldList := flashcards.NewListReviewCards(counting, s.notes, cards.NewRead(counting, s.links))
	if got := listCards(t, s, coldList); len(got) != 4 {
		t.Fatalf("ListReviewCards = %d, want 4", len(got))
	}
	if got := counting.statCalls.Load(); got != 1 {
		t.Fatalf("StatFile calls on cold cache miss = %d, want 1", got)
	}

	// ProjectCurve countPointingDecks stops on the first GetForDeck error over empty decks.
	remove(t, s, "decks/A.md")
	remove(t, s, "decks/B.md")
	write(t, s, "decks/Empty1.md", vaulttest.NewDeck("---\ntype: deck\n---\n"))
	write(t, s, "decks/Empty2.md", vaulttest.NewDeck("---\ntype: deck\n---\n"))
	flakyCurveLinks := &failOnceLinks{LinkQueries: s.links}
	flakyCurvePresets := presets.NewOpenReads(presets.Config{
		Readers: s.env.Ports.Readers,
		Links:   flakyCurveLinks,
		Now:     vaulttest.NewClock(),
	})
	curves := flashcards.NewProjectCurve(s.standings, s.schedules, flakyCurvePresets, getToday(), vaulttest.NewClock())
	if _, err := curves.Execute(t.Context(), s.vault, "", review.NewDefaultPreset()); err == nil {
		t.Fatal("expected error from ProjectCurve when GetForDeck fails")
	}
}
