package flashcards_test

import (
	"context"
	"errors"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/adapter/reviewjson"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/vaulttest"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/cards"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/flashcards"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/presets"
)

// Counting a vault reads it once: every deck is opened once and queried once
// for the preset that schedules it.
func TestCountingAVaultReadsItsDecksOnce(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Term.md":        vaulttest.NewCardModel("Term", term),
		"Sanskrit.md":    preset("new_a_day: 8\nreviews_a_day: 45\n"),
		"decks/One.md":   deckOf("Sanskrit", 2, 0),
		"decks/Two.md":   deckOf("Sanskrit", 2, 100),
		"decks/Three.md": deckOf("", 2, 200),
	})

	reads := map[string]int{}
	counted := counting{VaultReaders: s.env.Ports.Readers, reads: reads}
	standings := flashcards.NewListReviewCards(counted, s.notes, cards.NewRead(counted, s.links))

	looks := map[string]int{}
	deckPresets := presets.NewOpenReads(presets.Config{
		Readers: s.env.Ports.Readers,
		Writers: s.env.Ports.Writers,
		Links:   lookups{LinkQueries: s.links, looks: looks},
		Notes:   s.notes,
		Index:   s.scan,
		Now:     vaulttest.NewClock(),
	})

	schedules := flashcards.NewSchedules(s.logs, reviewjson.Codec{}, review.NewFSRS(), getToday(), standings, deckPresets)
	counter := flashcards.NewCountCardsDue(standings, s.notes, schedules, deckPresets, getToday(), newFakeClock(getSaturday()))

	if _, err := counter.Execute(t.Context(), s.vault); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{"decks/One.md", "decks/Two.md", "decks/Three.md"} {
		if reads[path] != 1 {
			t.Errorf("%s was read %d times", path, reads[path])
		}
		if looks[path] != 1 {
			t.Errorf("%s was asked for its preset %d times", path, looks[path])
		}
	}
}

// A preset note is opened once however many decks name it.
func TestAPresetIsOpenedOncePerCall(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Term.md":        vaulttest.NewCardModel("Term", term),
		"Sanskrit.md":    preset("new_a_day: 8\nreviews_a_day: 45\n"),
		"decks/One.md":   deckOf("Sanskrit", 2, 0),
		"decks/Two.md":   deckOf("Sanskrit", 2, 100),
		"decks/Three.md": deckOf("Sanskrit", 2, 200),
	})

	reads := map[string]int{}
	deckPresets := presets.NewOpenReads(presets.Config{
		Readers: counting{VaultReaders: s.env.Ports.Readers, reads: reads},
		Writers: s.env.Ports.Writers,
		Links:   s.links,
		Notes:   s.notes,
		Index:   s.scan,
		Now:     vaulttest.NewClock(),
	})

	schedules := flashcards.NewSchedules(s.logs, reviewjson.Codec{}, review.NewFSRS(), getToday(), s.standings, deckPresets)
	counter := flashcards.NewCountCardsDue(s.standings, s.notes, schedules, deckPresets, getToday(), newFakeClock(getSaturday()))

	if _, err := counter.Execute(t.Context(), s.vault); err != nil {
		t.Fatal(err)
	}
	if reads["Sanskrit.md"] != 1 {
		t.Errorf("the preset three decks name was opened %d times", reads["Sanskrit.md"])
	}
}

// The answers are read once at a launch: the due count and the schedules are
// both computed from that one read.
func TestTheAnswerLogIsReadOnce(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Term.md":        vaulttest.NewCardModel("Term", term),
		"decks/Roots.md": deckOf("", 3, 0),
	})
	answer(t, s.run(t, getSaturday().AddDate(0, 0, -1)), "card000000", 6*time.Second)

	reads := map[string]int{}
	schedules := flashcards.NewSchedules(
		tallied{LogStores: s.logs, reads: reads}, reviewjson.Codec{},
		review.NewFSRS(), getToday(), s.standings, s.presets,
	)
	counter := flashcards.NewCountCardsDue(s.standings, s.notes, schedules, s.presets, getToday(), newFakeClock(getSaturday()))

	if _, err := counter.Execute(t.Context(), s.vault); err != nil {
		t.Fatal(err)
	}
	for name, times := range reads {
		if times != 1 {
			t.Errorf("%s was read %d times", name, times)
		}
	}
	if len(reads) == 0 {
		t.Error("nothing of the log was read")
	}
}

// A curve is a long walk, and a caller that has given up on it is answered with
// what it gave up on.
func TestACurveAnswersTheCallersCancellation(t *testing.T) {
	t.Parallel()
	s := openVault(t, newStudiedNotes(30))
	p := review.Preset{Goal: review.GoalMinutes, MinutesADay: 20, NewADay: 8, ReviewsADay: 45}

	ctx, stop := context.WithCancel(t.Context())
	stop()
	_, err := s.curves(getNoon()).Execute(ctx, s.vault, "Sanskrit.md", p)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("a canceled curve said %v", err)
	}
}

func loadZone(t *testing.T, name string) *time.Location {
	t.Helper()
	in, err := time.LoadLocation(name)
	if err != nil {
		t.Skipf("this machine carries no zone database: %v", err)
	}
	return in
}

// A day with no zone of its own is counted in the machine's zone, so a machine
// moved to another zone puts the boundaries of its days elsewhere and the
// schedules kept under the old ones are stale. The test is not parallel because
// it changes the zone of the whole process.
func TestTheScheduleCacheIsWorkedOutAgainAfterTheMachinesZoneChanges(t *testing.T) {
	was := time.Local
	t.Cleanup(func() { time.Local = was })
	time.Local = loadZone(t, "America/New_York")

	s := openVault(t, getVault())
	on := review.CardID{Card: "k7m2xq9fzp", Template: "Recognize"}
	if _, err := s.run(t, vaulttest.GetEpoch()).Answer(t.Context(), on, review.Good, 0); err != nil {
		t.Fatal(err)
	}
	counts := &loadCounts{}
	schedules := flashcards.NewSchedules(s.logs, reviewjson.Codec{}, review.NewFSRS(), getToday(), s.standings, s.presets)
	cache := countingKept{inner: s.env.Ports.GetScheduleStore("zones"), on: counts}
	schedules.Cache = cache
	if _, err := schedules.Execute(t.Context(), s.vault); err != nil {
		t.Fatal(err)
	}

	time.Local = loadZone(t, "Asia/Tokyo")
	*counts = loadCounts{}
	schedules = flashcards.NewSchedules(s.logs, reviewjson.Codec{}, review.NewFSRS(), getToday(), s.standings, s.presets)
	schedules.Cache = cache
	if _, err := schedules.Execute(t.Context(), s.vault); err != nil {
		t.Fatal(err)
	}
	if counts.Rewritten != 1 {
		t.Errorf("the cache kept under New York days was rewritten %d times under Tokyo days, want 1",
			counts.Rewritten)
	}
}
