package flashcards_test

import (
	"context"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/adapter/reviewjson"
	"os"
	"path/filepath"
	"strings"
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

func getVault() map[string]string {
	return map[string]string{
		"Animal.md": "---\ntype: card-model\nfields:\n  - Name\n  - Height\n---\n" +
			"\n## Recognize\n\n### Front\n\n{{Name}}\n\n### Back\n\n{{Height}}\n" +
			"\n## Name it\n\n### Front\n\nWhat is {{Height}} at the shoulder?\n\n### Back\n\n{{Name}}\n",
		"Term.md": "---\ntype: card-model\nfields:\n  - Word\n  - Meaning\n---\n" +
			"\n## Say it\n\n### Front\n\n{{Word}}\n\n### Back\n\n{{Meaning}}\n",
		"decks/Mammals.md": "---\ntype: deck\n---\n" +
			"\n# The ones with fur\n" +
			"\n## Llama ^k7m2xq9fzp\n\n[[Animal]]\n\n### Name\n\nLlama\n\n### Height\n\nabout 45\"\n" +
			"\n## Otter ^zpqrstvwxy\n\n[[Animal]]\n\n### Name\n\nOtter\n\n### Height\n\nabout 12\"\n",
		"decks/Words.md": "---\ntype: deck\n---\n" +
			"\n## Leaf mold ^3f4g5h6j7k\n\n[[Term]]\n\n### Word\n\nLeaf mold\n" +
			"\n### Meaning\n\nCompost made of fallen leaves alone\n",
	}
}

// vaulted is one vault on disk, and the scenarios built over it.
type vaulted struct {
	vault         domain.Vault
	env           vaulttest.Env
	standings     flashcards.ListReviewCards
	presets       presets.OpenReads
	readPreset    presets.Read
	savePreset    presets.Save
	getDeckPreset presets.GetForDeck
	assigning     ports.CardIDAssigner
	schedules     flashcards.Schedules
	counted       flashcards.CountReviews
	logs          ports.LogStores
	notes         vaulttest.Queries
	links         ports.LinkQueries
	scan          func(ctx context.Context, v domain.Vault, paths []string) error
}

func openVault(tb testing.TB, notes map[string]string) vaulted {
	tb.Helper()
	env := vaulttest.New(tb, notes)
	scanned := func(_ context.Context, _ domain.Vault, _ []string) error {
		env.Host.Reindex()
		return nil
	}

	logs := env.Ports.Logs
	standings := flashcards.NewListReviewCards(env.Ports.Readers, env.Queries, cards.NewRead(env.Ports.Readers, env.Queries))
	presetsConfig := presets.Config{
		Readers:  env.Ports.Readers,
		Writers:  env.Ports.Writers,
		Links:    env.Queries,
		Notes:    env.Queries,
		Problems: env.Queries,
		Index:    scanned,
		Now:      vaulttest.NewClock(),
	}
	deckPresets := presets.NewOpenReads(presetsConfig)
	// Each card is scheduled with the share of cards its own preset specifies, as
	// the application builds it.
	schedules := flashcards.NewSchedules(logs, reviewjson.Codec{}, review.NewFSRS(), getToday(), standings, deckPresets)
	schedules.Cache = env.Ports.GetScheduleStore("schedules")

	counted := flashcards.NewCountReviews(logs, reviewjson.Codec{}, schedules, getToday(), vaulttest.NewClock())
	counted.Cache = env.Ports.GetScheduleStore("days")

	return vaulted{
		vault:         env.Vault,
		env:           env,
		standings:     standings,
		presets:       deckPresets,
		readPreset:    presets.NewRead(presetsConfig),
		savePreset:    presets.NewSave(presetsConfig),
		getDeckPreset: presets.NewGetForDeck(presetsConfig),
		assigning: cards.NewAssignCardIDs(env.Queries, cards.NewRead(env.Ports.Readers, env.Queries),
			cards.NewWrite(env.Ports.Readers, env.Ports.Writers, env.Queries, scanned, vaulttest.NewClock(), machineclock.Entropy{})),
		schedules: schedules,
		counted:   counted,
		logs:      logs,
		notes:     env.Queries,
		links:     env.Queries,
		scan:      scanned,
	}
}

func write(t *testing.T, s vaulted, path, body string) {
	t.Helper()
	pos := filepath.Join(s.vault.Path, filepath.FromSlash(path))
	if err := os.WriteFile(pos, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.scan(t.Context(), s.vault, []string{path}); err != nil {
		t.Fatal(err)
	}
}

func remove(t *testing.T, s vaulted, path string) {
	t.Helper()
	if err := os.Remove(filepath.Join(s.vault.Path, filepath.FromSlash(path))); err != nil {
		t.Fatal(err)
	}
	if err := s.scan(t.Context(), s.vault, []string{path}); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, v domain.Vault, path string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(v.Path, filepath.FromSlash(path)))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// timedRun is a run and the time its answers are given at.
type timedRun struct {
	run    *flashcards.LogWriter
	record flashcards.Record
}

func newTimedRun(run *flashcards.LogWriter, now ports.Clock) timedRun {
	return timedRun{run: run, record: flashcards.NewRecord(now, machineclock.Entropy{})}
}

func (s timedRun) Answer(
	ctx context.Context, on review.CardID, r review.Rating, took time.Duration,
) (review.Answer, error) {
	return s.record.Answer(ctx, s.run, on, r, took)
}

func (s timedRun) TakeBack(ctx context.Context, id string) (review.Answer, error) {
	return s.record.TakeBack(ctx, s.run, id)
}

func (s vaulted) run(t *testing.T, pos time.Time) timedRun {
	t.Helper()
	run, err := flashcards.Log{Stores: s.logs, Entropy: machineclock.Entropy{}, Format: reviewjson.Codec{}}.Open(t.Context(), s.vault, pos)
	if err != nil {
		t.Fatal(err)
	}
	return newTimedRun(run, newFakeClock(pos))
}

func (s vaulted) runNamedReview(t *testing.T, named, reviewedAt time.Time) timedRun {
	t.Helper()
	run, err := flashcards.Log{Stores: s.logs, Entropy: machineclock.Entropy{}, Format: reviewjson.Codec{}}.Open(t.Context(), s.vault, named)
	if err != nil {
		t.Fatal(err)
	}
	return newTimedRun(run, newFakeClock(reviewedAt))
}

func (s vaulted) newCountCardsDue(day review.Day) flashcards.CountCardsDue {
	return s.newCountCardsDueAt(day, vaulttest.NewClock())
}

func (s vaulted) newCountCardsDueAt(day review.Day, now ports.Clock) flashcards.CountCardsDue {
	return flashcards.NewCountCardsDue(
		s.standings, s.notes, s.schedules, s.presets, day, now,
	)
}

func (s vaulted) session(day review.Day) flashcards.Session {
	return flashcards.NewSession(
		s.assigning, s.standings, s.schedules,
		presets.NewOpenReads(presets.Config{Now: vaulttest.NewClock(), Day: day}), day, vaulttest.NewClock(),
	)
}

func getToday() review.Day {
	return review.Day{Starts: review.DayStartTime, In: time.Local}
}

// A card appears once for each review card of the card model that cuts it, because each
// review card presents a different prompt.
func TestACardExistsOnceForEachCardOfItsCardModel(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())

	status, err := s.standings.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if len(status) != 5 {
		t.Fatalf("two cards of two review cards and one of one review card is five, got %d", len(status))
	}

	reviewCards := map[string]int{}
	for _, one := range status {
		reviewCards[one.ID.Template]++
		front, back := one.Lay()
		if one.ID.Card == "" || front == "" || back == "" {
			t.Errorf("nothing laid out for %+v", one.ID)
		}
	}
	for reviewCard, want := range map[string]int{"Recognize": 2, "Name it": 2, "Say it": 1} {
		if reviewCards[reviewCard] != want {
			t.Errorf("the review card %q stands %d times, want %d", reviewCard, reviewCards[reviewCard], want)
		}
	}
}

// The review card is laid out with this card's values, so the displayed text is
// the user's own writing.
func TestACardIsLaidOutWithTheCardsOwnValues(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())

	status, err := s.standings.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	for _, one := range status {
		if one.ID.Card != "k7m2xq9fzp" || one.ID.Template != "Name it" {
			continue
		}
		front, back := one.Lay()
		if front != "What is about 45\" at the shoulder?" || back != "Llama" {
			t.Errorf("laid out front %q, back %q", front, back)
		}
		if one.Heading != "Llama" || one.Section != "The ones with fur" {
			t.Errorf("heading %q under %q", one.Heading, one.Section)
		}
		return
	}
	t.Error("card not found in vault")
}

func getHandwrittenVault() map[string]string {
	return map[string]string{
		"Term.md": getVault()["Term.md"],
		"decks/Own.md": "---\ntype: deck\n---\n" +
			"\n## Leaf mold\n\n[[Term]]\n\n### Word\n\nLeaf mold\n\n### Meaning\n\nLeaves\n",
	}
}

// A card with no card id has no key to record an answer against, so it produces
// no review card. Reading a vault writes nothing.
func TestACardWithNoMarkExistsForNothing(t *testing.T) {
	t.Parallel()
	s := openVault(t, getHandwrittenVault())
	before := read(t, s.vault, "decks/Own.md")

	status, err := s.standings.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if len(status) != 0 {
		t.Errorf("stands = %+v, want nothing", status)
	}
	if after := read(t, s.vault, "decks/Own.md"); after != before {
		t.Errorf("the deck was written\n was %q\n now %q", before, after)
	}
}

func getMixedVault() map[string]string {
	return map[string]string{
		"Term.md": getVault()["Term.md"],
		"decks/Mine.md": "---\ntype: deck\n---\n" +
			"\nWhat I keep meaning to learn, and never do.\n" +
			"\n# The ones from the garden\n" +
			"\n## Leaf mold ^k7m2xq9fzp\n\n[[Term]]\n" +
			"\n### Слово\n\nLeaf mold\n\n### Значение\n\nCompost made of fallen leaves\n" +
			"\n## Loam\n\n[[Term]]\n" +
			"\n### Слово\n\nLoam\n\n### Значение\n\nSand, silt and clay in the right measure\n",
	}
}

// assigning card ids changes the card ids and nothing else. A card id assigned
// over an existing one would orphan every answer recorded for that card.
func TestMarkingChangesTheMarksAndNothingElse(t *testing.T) {
	t.Parallel()
	s := openVault(t, getMixedVault())
	before := read(t, s.vault, "decks/Mine.md")

	if _, err := s.assigning.Execute(t.Context(), s.vault); err != nil {
		t.Fatal(err)
	}
	after := read(t, s.vault, "decks/Mine.md")

	if !strings.Contains(after, "## Leaf mold ^k7m2xq9fzp") {
		t.Error("the card id the card already carried is not the card id it carries now")
	}
	for _, fragment := range []string{
		"What I keep meaning to learn, and never do.",
		"# The ones from the garden",
		"Sand, silt and clay in the right measure",
		"### Слово",
	} {
		if !strings.Contains(after, fragment) {
			t.Errorf("%q is not in the deck any more", fragment)
		}
	}

	status, err := s.standings.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if len(status) != 2 {
		t.Fatalf("two cards of a one-template card model stand twice, got %d", len(status))
	}

	if after == before {
		t.Error("the deck held a card with no card id and was not written")
	}

	// A deck whose cards all carry card ids is not written again. A rewrite of
	// identical content produces the same bytes, so the check is the file's
	// modification time: an unneeded write notifies every watcher on the vault and
	// reindexes the deck.
	was := getModTime(t, s.vault, "decks/Mine.md")
	again, err := s.assigning.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if len(again.Unwritten) != 0 {
		t.Errorf("could not write %v", again.Unwritten)
	}
	if now := getModTime(t, s.vault, "decks/Mine.md"); !now.Equal(was) {
		t.Errorf("a deck with nothing to card id was written at %v, having stood at %v", now, was)
	}
	if now := read(t, s.vault, "decks/Mine.md"); now != after {
		t.Errorf("a deck with nothing to card id was changed\n was %q\n now %q", after, now)
	}
}

func getModTime(t *testing.T, v domain.Vault, path string) time.Time {
	t.Helper()
	pos, err := os.Stat(filepath.Join(v.Path, filepath.FromSlash(path)))
	if err != nil {
		t.Fatal(err)
	}
	return pos.ModTime()
}

// Starting a session on a vault assigns card ids to its cards, and the session
// presents those cards.
func TestSessionDownToAVaultMarksItsCards(t *testing.T) {
	t.Parallel()
	s := openVault(t, getHandwrittenVault())

	if _, err := s.assigning.Execute(t.Context(), s.vault); err != nil {
		t.Fatal(err)
	}
	status, err := s.standings.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if len(status) != 1 {
		t.Fatalf("one card of a one-template card model appears once, got %d", len(status))
	}
	if status[0].ID.Card == "" {
		t.Error("the card came back with no card id to record an answer against")
	}
}

// Counting due cards writes nothing to the vault: opening the application counts
// every vault without writing to any of them.
func TestCountingAVaultWritesNothingToIt(t *testing.T) {
	t.Parallel()
	s := openVault(t, getHandwrittenVault())
	before := read(t, s.vault, "decks/Own.md")

	if _, err := s.newCountCardsDue(getToday()).Execute(t.Context(), s.vault); err != nil {
		t.Fatal(err)
	}
	if after := read(t, s.vault, "decks/Own.md"); after != before {
		t.Errorf("the deck was written\n was %q\n now %q", before, after)
	}
}

// A card whose wikilink targets a note that is not a card model has no review
// card. It is omitted, and the rest of the vault is reviewed.
func TestACardWithNoCardModelIsLeftOut(t *testing.T) {
	t.Parallel()
	notes := map[string]string{
		"Term.md":    getVault()["Term.md"],
		"Weather.md": "# Weather\n\nAn ordinary note.\n",
		"decks/Mixed.md": "---\ntype: deck\n---\n" +
			"\n## Leaf mold ^3f4g5h6j7k\n\n[[Term]]\n\n### Word\n\nLeaf mold\n\n### Meaning\n\nLeaves\n" +
			"\n## Rain ^m9n8b7v6c5\n\n[[Weather]]\n\n### Word\n\nRain\n",
	}
	s := openVault(t, notes)

	status, err := s.standings.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if len(status) != 1 || status[0].ID.Card != "3f4g5h6j7k" {
		t.Errorf("stands = %+v, want the one card whose card model is one", status)
	}
}

// A review card missing a front or a back lays out nothing, so it is not presented.
// The card model's other review cards are presented as usual.
func TestListReviewCards_SkipsCardMissingSide(t *testing.T) {
	t.Parallel()
	notes := map[string]string{
		"Half.md": "---\ntype: card-model\nfields:\n  - Word\n  - Meaning\n---\n" +
			"\n## Say it\n\n### Front\n\n{{Word}}\n\n### Back\n\n{{Meaning}}\n" +
			"\n## Half a review card\n\n### Front\n\n{{Meaning}}\n",
		"decks/Half.md": "---\ntype: deck\n---\n" +
			"\n## Leaf mold ^3f4g5h6j7k\n\n[[Half]]\n\n### Word\n\nLeaf mold\n" +
			"\n### Meaning\n\nLeaves\n",
	}
	s := openVault(t, notes)

	status, err := s.standings.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if len(status) != 1 || status[0].ID.Template != "Say it" {
		t.Errorf("stands = %+v, want the one review card with both its sides", status)
	}
}

// A card with an empty field is presented like any other: the placeholder lays out
// as empty text, and the card remains a valid card.
func TestRanking_KeepsCardWithEmptyField(t *testing.T) {
	t.Parallel()
	notes := map[string]string{
		"Term.md": getVault()["Term.md"],
		"decks/Empty.md": "---\ntype: deck\n---\n" +
			"\n## Leaf mold ^3f4g5h6j7k\n\n[[Term]]\n\n### Word\n\nLeaf mold\n\n### Meaning\n\n",
	}
	s := openVault(t, notes)

	status, err := s.standings.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if len(status) != 1 {
		t.Fatalf("stands = %+v, want the one card", status)
	}
	if front, back := status[0].Lay(); front != "Leaf mold" || back != "" {
		t.Errorf("laid out front %q, back %q", front, back)
	}
}

// reached.
func TestCountCardsDue_UnansweredVaultIsAllNew(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())

	counts, err := s.newCountCardsDue(getToday()).Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if counts.ReviewCards != 5 || counts.New != 5 || counts.Due != 0 {
		t.Errorf("counts = %+v, want five review cards and five of them new", counts)
	}
	if len(counts.Decks) != 2 {
		t.Errorf("counted %d decks, want 2", len(counts.Decks))
	}
}

// A card scheduled days ahead is not due until those days have passed. A card
// is due on the day its schedule falls on, and a card answered easily is not due
// that day.
func TestACardInsertDaysAwayIsNotDueToday(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())
	on := review.CardID{Card: "k7m2xq9fzp", Template: "Recognize"}
	if _, err := s.run(t, vaulttest.GetEpoch()).Answer(t.Context(), on, review.Easy, 0); err != nil {
		t.Fatal(err)
	}

	counts, err := s.newCountCardsDue(getToday()).Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if counts.ReviewCards != 5 || counts.New != 4 || counts.Due != 0 {
		t.Errorf("counts = %+v, want the answered review card counted as neither new nor due", counts)
	}
	for _, deck := range counts.Decks {
		if deck.Deck == "decks/Mammals.md" && (deck.New != 3 || deck.Due != 0) {
			t.Errorf("the deck it is in comes to %+v", deck)
		}
	}

	session, err := s.session(getToday()).Execute(t.Context(), s.vault, flashcards.Scope{})
	if err != nil {
		t.Fatal(err)
	}
	for _, one := range session.Queue {
		if one.ID == on {
			t.Error("the card is days away and was asked today")
		}
	}
}

// A card is due on the day its schedule falls on, at any hour: a card scheduled
// days ahead is due again when those days have passed.
func TestACardReachesBackOnTheDayItsScheduleFallsOn(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())
	on := review.CardID{Card: "k7m2xq9fzp", Template: "Recognize"}
	if _, err := s.run(t, vaulttest.GetEpoch()).Answer(t.Context(), on, review.Good, 0); err != nil {
		t.Fatal(err)
	}

	schedules, err := s.schedules.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	due := schedules[on].Due
	if due.IsZero() {
		t.Fatal("the answer left no schedule")
	}

	// The count is taken on the day the card falls on, and the card is due.
	counter := s.newCountCardsDueAt(getToday(), newFakeClock(due))
	counts, err := counter.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if counts.Due != 1 {
		t.Errorf("counts = %+v on the day it falls on, want the card counter", counts)
	}

	// And the day before it, it is not.
	counterBefore := s.newCountCardsDueAt(getToday(), newFakeClock(due.AddDate(0, 0, -1)))
	before, err := counterBefore.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if before.Due != 0 {
		t.Errorf("counts = %+v the day before it falls on, want nothing counter", before)
	}
}
