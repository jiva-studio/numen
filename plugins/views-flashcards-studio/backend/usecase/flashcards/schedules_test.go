package flashcards_test

import (
	"encoding/json"
	"fmt"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/adapter/reviewjson"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/projection"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/vaulttest"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/cards"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/flashcards"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/presets"
)

// A build without a cache computes the schedules from the answers at every
// launch and produces the same schedules as a build with a cache. The cache only
// saves work and never determines a result.
func TestSchedulesAreTheSameWithNothingCached(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())
	on := review.CardID{Card: "k7m2xq9fzp", Template: "Recognize"}

	record := s.run(t, vaulttest.GetEpoch())
	if _, err := record.Answer(t.Context(), on, review.Good, 0); err != nil {
		t.Fatal(err)
	}

	retained, err := s.schedules.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}

	uncached := s.schedules
	uncached.Cache = nil
	worked, err := uncached.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}

	if len(worked) != len(retained) {
		t.Fatalf("kept %d schedules, worked out %d", len(retained), len(worked))
	}
	if !worked[on].Due.Equal(retained[on].Due) || worked[on].Reps != retained[on].Reps {
		t.Errorf("worked out %+v, kept %+v", worked[on], retained[on])
	}
}

// A cache built from a listing in one order is recognized as fresh when the
// same runs are listed in another order at the next launch. A directory's own
// order is not promised to repeat between two listings of it.
func TestAScheduleCacheIsFreshAcrossAReorderedListing(t *testing.T) {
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

	counts := &loadCounts{}
	logs := countingStores{inner: &reorderedStores{LogStores: s.logs}, on: counts}
	schedules := flashcards.NewSchedules(logs, reviewjson.Codec{}, review.NewFSRS(), getToday(), s.standings, s.presets)
	schedules.Cache = countingKept{inner: s.schedules.Cache, on: counts}

	if _, err := schedules.Execute(t.Context(), s.vault); err != nil {
		t.Fatal(err)
	}
	if counts.Rewritten != 1 {
		t.Fatalf("the first request wrote the cache %d times, want 1", counts.Rewritten)
	}

	*counts = loadCounts{}
	if _, err := schedules.Execute(t.Context(), s.vault); err != nil {
		t.Fatal(err)
	}
	if counts.Rewritten != 0 {
		t.Errorf("a cache fresh under a reordered listing was rewritten %d times", counts.Rewritten)
	}
}

// The cache is written in one order whatever order the schedules were worked
// out in, so two machines that answered the same cards hold the same file and a
// synchronizer has nothing to reconcile.
func TestTheCacheIsSavedInOneOrder(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())
	// Both review cards of one card, so the order turns on the review card and not the card.
	recognize := review.CardID{Card: "k7m2xq9fzp", Template: "Recognize"}
	name := review.CardID{Card: "k7m2xq9fzp", Template: "Name it"}

	record := s.run(t, vaulttest.GetEpoch())
	if _, err := record.Answer(t.Context(), name, review.Good, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := record.Answer(t.Context(), recognize, review.Good, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.schedules.Execute(t.Context(), s.vault); err != nil {
		t.Fatal(err)
	}

	raw, err := s.schedules.Cache.Read(t.Context(), s.vault.ID)
	if err != nil {
		t.Fatal(err)
	}
	var was plantedCache
	if err := json.Unmarshal(raw, &was); err != nil {
		t.Fatal(err)
	}

	if len(was.ReviewCards) != 2 {
		t.Fatalf("the cache holds %d review cards, want the two answered", len(was.ReviewCards))
	}
	if was.ReviewCards[0].Template != "Name it" || was.ReviewCards[1].Template != "Recognize" {
		t.Errorf("the cache holds %s then %s", was.ReviewCards[0].Template, was.ReviewCards[1].Template)
	}
}

// A cache nothing can read is nothing remembered: the answers are there, and
// the schedules are worked out from them again.
func TestACacheNothingCanReadIsWorkedOutAgain(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())
	on := review.CardID{Card: "k7m2xq9fzp", Template: "Recognize"}

	if _, err := s.run(t, vaulttest.GetEpoch()).Answer(t.Context(), on, review.Good, 0); err != nil {
		t.Fatal(err)
	}
	want, err := s.schedules.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}

	if err := s.schedules.Cache.Write(t.Context(), s.vault.ID, []byte("not a cache")); err != nil {
		t.Fatal(err)
	}

	got, err := s.schedules.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatalf("a cache nothing can read rejected the schedules: %v", err)
	}
	if !got[on].Due.Equal(want[on].Due) {
		t.Errorf("worked out %+v, want %+v", got[on], want[on])
	}
}

func newTargetedNotes(high, low float64) vaulttest.Notes {
	return vaulttest.Notes{
		"Term.md": vaulttest.NewCardModel("Term", term),
		"High.md": preset(fmt.Sprintf("retention: %g\neven_load: false\n", high)),
		"Low.md":  preset(fmt.Sprintf("retention: %g\neven_load: false\n", low)),
		"decks/High.md": vaulttest.NewDeck("---\ntype: deck\nlinks:\n"+
			"  - to: High\n    role: ref\n    type: preset\n---\n"+
			"\n## One ^k7m2xq9fzp\n\n[[Term]]\n\n### Word\n\nbhu\n\n### Meaning\n\nto be\n", vaulttest.NewPresetLink("High", "High.md")),
		"decks/Low.md": vaulttest.NewDeck("---\ntype: deck\nlinks:\n"+
			"  - to: Low\n    role: ref\n    type: preset\n---\n"+
			"\n## Two ^zpqrstvwxy\n\n[[Term]]\n\n### Word\n\ngam\n\n### Meaning\n\nto go\n", vaulttest.NewPresetLink("Low", "Low.md")),
	}
}

func getUnderHigh() review.CardID {
	return review.CardID{Card: "k7m2xq9fzp", Template: "Say it"}
}

func getUnderLow() review.CardID {
	return review.CardID{Card: "zpqrstvwxy", Template: "Say it"}
}

func answerBothAlike(t *testing.T, s vaulted) {
	t.Helper()
	for day := range 3 {
		record := s.run(t, getSaturday().AddDate(0, 0, day-3))
		answer(t, record, getUnderHigh().Card, 6*time.Second)
		answer(t, record, getUnderLow().Card, 6*time.Second)
	}
}

// A card is scheduled at the retention its own preset requests, so two presets
// with different retention targets give the same answer different intervals.
func TestEachPresetSchedulesItsCardsAtItsOwnTarget(t *testing.T) {
	t.Parallel()
	s := openVault(t, newTargetedNotes(0.95, 0.75))
	answerBothAlike(t, s)

	got, err := s.schedules.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	high, low := got[getUnderHigh()], got[getUnderLow()]
	if high.Due.IsZero() || low.Due.IsZero() {
		t.Fatalf("the two cards came to %+v and %+v", high, low)
	}
	// A higher retention target gives shorter intervals.
	if !high.Due.Before(low.Due) {
		t.Errorf("asking for 0.95 comes round at %v and 0.75 at %v", high.Due, low.Due)
	}
}

// Moving one preset's target throws the cache away and works the schedules out
// again, so the cards under it come round somewhere else.
func TestMovingATargetWorksTheSchedulesOutAgain(t *testing.T) {
	t.Parallel()
	s := openVault(t, newTargetedNotes(0.95, 0.75))
	answerBothAlike(t, s)

	was, err := s.schedules.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}

	settings, err := s.readPreset.Execute(t.Context(), s.vault, "Low.md")
	if err != nil {
		t.Fatal(err)
	}
	moved := settings.Settings
	moved.Retention = 0.95
	if _, err := s.savePreset.Execute(t.Context(), s.vault, "Low.md", moved, domain.FileStat{}); err != nil {
		t.Fatal(err)
	}

	now, err := s.schedules.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if now[getUnderLow()].Due.Equal(was[getUnderLow()].Due) {
		t.Errorf("the target moved and the card still comes round at %v", now[getUnderLow()].Due)
	}
	// The two now ask for the same share, so they come round together.
	if !now[getUnderLow()].Due.Equal(now[getUnderHigh()].Due) {
		t.Errorf("two presets at one target come round at %v and %v",
			now[getUnderLow()].Due, now[getUnderHigh()].Due)
	}
}

// Pointing a deck at the other preset works the schedules out again. The two
// targets in force did not move; which card is placed under which did, and that is
// what the cache is held against.
func TestRepointingADeckWorksTheSchedulesOutAgain(t *testing.T) {
	t.Parallel()
	files := newTargetedNotes(0.95, 0.75)
	s := openVault(t, files)
	answerBothAlike(t, s)

	was, err := s.schedules.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if was[getUnderHigh()].Due.Equal(was[getUnderLow()].Due) {
		t.Fatalf("the two cards stand at one day, %v", was[getUnderHigh()].Due)
	}

	// The decks swap presets, so the card with the 0.95 target gets 0.75
	// and the reverse.
	write(t, s, "decks/High.md", vaulttest.NewDeck(
		strings.Replace(files["decks/High.md"].Text, "to: High", "to: Low", 1), vaulttest.NewPresetLink("Low", "Low.md")))
	write(t, s, "decks/Low.md", vaulttest.NewDeck(
		strings.Replace(files["decks/Low.md"].Text, "to: Low", "to: High", 1), vaulttest.NewPresetLink("High", "High.md")))

	now, err := s.schedules.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if !now[getUnderHigh()].Due.Equal(was[getUnderLow()].Due) || !now[getUnderLow()].Due.Equal(was[getUnderHigh()].Due) {
		t.Errorf("the decks swapped presets and the cards come round at %v and %v, want %v and %v",
			now[getUnderHigh()].Due, now[getUnderLow()].Due, was[getUnderLow()].Due, was[getUnderHigh()].Due)
	}
}

// A card moved into a deck under another preset is scheduled by that preset.
// Both decks go on holding cards and go on pointing where they pointed, so the
// two targets in force are the two that were in force.
func TestACardMovedToAnotherDeckIsScheduledByItsPreset(t *testing.T) {
	t.Parallel()
	// The card that moves is written in a form that can be cut from one deck and pasted
	// into the other.
	movedCard := "\n## One ^k7m2xq9fzp\n\n[[Term]]\n\n### Word\n\nbhu\n\n### Meaning\n\nto be\n"
	files := newTargetedNotes(0.95, 0.75)
	high, low := files["decks/High.md"], files["decks/Low.md"]
	high.Text += "\n## Stays ^card000001\n\n[[Term]]\n\n### Word\n\nkr\n" +
		"\n### Meaning\n\nto do\n"
	files["decks/High.md"] = high
	s := openVault(t, files)
	answerBothAlike(t, s)

	was, err := s.schedules.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}

	high.Text = strings.Replace(high.Text, movedCard, "", 1)
	low.Text += movedCard
	write(t, s, "decks/High.md", high)
	write(t, s, "decks/Low.md", low)

	now, err := s.schedules.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if !now[getUnderHigh()].Due.Equal(was[getUnderLow()].Due) {
		t.Errorf("the card moved under 0.75 and comes round at %v, want %v",
			now[getUnderHigh()].Due, was[getUnderLow()].Due)
	}
}

// A vault whose decks name no preset is scheduled with the defaults, which are
// the target for the whole vault.
func TestAVaultOfNoPresetsIsScheduledAsItWas(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())
	on := review.CardID{Card: "k7m2xq9fzp", Template: "Recognize"}
	if _, err := s.run(t, getSaturday()).Answer(t.Context(), on, review.Good, 0); err != nil {
		t.Fatal(err)
	}

	got, err := s.schedules.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}

	// The same answers, worked out by the one scheduler and nothing else.
	direct := flashcards.NewSchedules(
		s.logs, reviewjson.Codec{}, review.NewFSRS(), getToday(),
		flashcards.NewListReviewCards(s.env.Ports.Readers, nil, cards.NewRead(s.env.Ports.Readers, nil)),
		presets.NewOpenReads(presets.Config{Now: vaulttest.NewClock(), Day: getToday()}),
	)
	want, err := direct.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) || !got[on].Due.Equal(want[on].Due) {
		t.Errorf("worked out %+v, want %+v", got[on], want[on])
	}
}

// The due day of a card is the same whether the card is answered or projected. A preset that
// evens out the load moves the card to the day with no load, in the session and in the plot.
// The card is answered twice at the hour the day opens: a card answered zero time after its last
// answer is treated by the projection as certainly recalled, so both paths compute the same
// interval.
func TestSchedules_ReviewedAndProjectedCardShareDueDay(t *testing.T) {
	t.Parallel()
	when := time.Date(2026, 9, 7, 4, 0, 0, 0, time.Local)
	delta := review.NewFSRSAt(0.9)
	begun := delta.Next(review.Schedule{}, when, review.Good)
	fell := delta.Next(begun, when, review.Good).Due
	if away := fell.Sub(when).Hours() / 24; away < review.EvenFrom {
		t.Fatalf("the second answer sends the card %g days away", away)
	}

	s := openVault(t, vaulttest.Notes{
		"Term.md": vaulttest.NewCardModel("Term", term),
		"Even.md": preset(fmt.Sprintf(
			"new_a_day: 0\nreviews_a_day: 9999\nretention: 0.9\neven_load: true\nload: {%s: 0}\n",
			review.GetDayName(fell.Weekday()))),
		"decks/Even.md": deckNaming([]string{"Even"}, 1, 0),
	})
	on := review.CardID{Card: cardID(0), Template: "Say it"}
	read, err := s.readPreset.Execute(t.Context(), s.vault, "Even.md")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := s.run(t, when).Answer(t.Context(), on, review.Good, 0); err != nil {
		t.Fatal(err)
	}
	first, err := s.schedules.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}

	// The projection takes the card on from where the first answer left it, and
	// its one day of review is the day that answer is given in.
	by := flashcards.NewProjectionScheduler(delta, getToday())
	run := projection.Simulation{
		By: by, Rules: by, Day: getToday(),
		Cost: flashcards.ConvertCostToProjection(review.GetDefaultCost()), Days: 21,
	}
	projected, err := run.Run(t.Context(), when, flashcards.ConvertPresetToSettings(read.Settings), flashcards.ConvertSchedulesToCards(first), 0)
	if err != nil {
		t.Fatal(err)
	}
	comes := 0
	for day, load := range projected.Load {
		if day > 0 && load > 0 {
			comes = day
			break
		}
	}

	if _, err := s.run(t, when).Answer(t.Context(), on, review.Good, 0); err != nil {
		t.Fatal(err)
	}
	reply, err := s.schedules.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	actualDay := dayFrom(when, reply[on].Due)

	if comes == 0 || comes != actualDay {
		t.Errorf("the projection has the card back on day %d and the answer on day %d",
			comes, actualDay)
	}
	if actualDay == dayFrom(when, fell) {
		t.Errorf("the card stood on the %v it fell on", fell.Weekday())
	}
}

func dayFrom(from, pos time.Time) int {
	open := from
	for i := range 400 {
		if pos.Before(getToday().GetEnd(open)) {
			return i
		}
		open = getToday().GetEnd(open)
	}
	return -1
}

// A preset keeping no even load leaves a card where the scheduler puts it, so a
// card falls on a day carrying none of the load. Nothing is shown there: the
func TestACardFallingOnADayAtNoneOfTheLoadExistsOver(t *testing.T) {
	t.Parallel()
	when := time.Date(2026, 9, 7, 4, 0, 0, 0, time.Local)
	delta := review.NewFSRSAt(0.9)
	begun := delta.Next(review.Schedule{}, when, review.Good)
	fell := delta.Next(begun, when, review.Good).Due

	s := openVault(t, vaulttest.Notes{
		"Term.md": vaulttest.NewCardModel("Term", term),
		"Even.md": preset(fmt.Sprintf(
			"new_a_day: 0\nreviews_a_day: 9999\nretention: 0.9\neven_load: false\nload: {%s: 0}\n",
			review.GetDayName(fell.Weekday()))),
		"decks/Even.md": deckNaming([]string{"Even"}, 1, 0),
	})
	on := review.CardID{Card: cardID(0), Template: "Say it"}

	for range 2 {
		if _, err := s.run(t, when).Answer(t.Context(), on, review.Good, 0); err != nil {
			t.Fatal(err)
		}
	}
	reply, err := s.schedules.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if got := reply[on].Due; !got.Equal(fell) {
		t.Fatalf("the card comes round at %v, and the scheduler put it at %v", got, fell)
	}

	opens := getToday().GetEnd(fell).AddDate(0, 0, -1)
	if request := s.sessionAt(t, getToday(), opens.Add(6*time.Hour)).Queue; len(request) != 0 {
		t.Errorf("a %v carrying none of the load asked %d cards", fell.Weekday(), len(request))
	}
	after := getToday().GetEnd(fell).Add(6 * time.Hour)
	if requestVal := s.sessionAt(t, getToday(), after).Queue; len(requestVal) != 1 {
		t.Errorf("the day after asked %d cards, want the one standing over", len(requestVal))
	}
}
