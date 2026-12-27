package flashcards_test

import (
	"encoding/json"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/adapter/reviewjson"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/vaulttest"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/flashcards"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/presets"
)

// Answers per day are counted from the vault's own answers, and each answer
// belongs to the day it began on.
func TestCountAnswers_GroupsByDay(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())
	on := review.CardID{Card: "k7m2xq9fzp", Template: "Recognize"}
	other := review.CardID{Card: "zpqrstvwxy", Template: "Recognize"}

	yesterday := vaulttest.GetEpoch().AddDate(0, 0, -1)
	past := s.run(t, yesterday)
	if _, err := past.Answer(t.Context(), on, review.Good, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := past.Answer(t.Context(), other, review.Good, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.run(t, vaulttest.GetEpoch()).Answer(t.Context(), on, review.Good, 0); err != nil {
		t.Fatal(err)
	}

	got, err := s.counted.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if got.Answered != 3 {
		t.Errorf("the vault holds %d answers, want 3", got.Answered)
	}
	if got.Days[getToday().GetName(yesterday)].Answered != 2 {
		t.Errorf("yesterday came to %d, want 2: %v", got.Days[getToday().GetName(yesterday)].Answered, got.Days)
	}
	if got.Days[getToday().GetName(vaulttest.GetEpoch())].Answered != 1 {
		t.Errorf("today came to %d, want 1: %v", got.Days[getToday().GetName(vaulttest.GetEpoch())].Answered, got.Days)
	}
	if got.Streak != 2 {
		t.Errorf("the streak is %d, want the two days answered", got.Streak)
	}
}

// not a failure.
func TestCountAnswers_EmptyVaultHasNoDays(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())

	got, err := s.counted.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Days) != 0 || got.Streak != 0 || got.Answered != 0 {
		t.Errorf("counted %+v", got)
	}
}

// A run that has not changed is not read again. What a day came to is a sum, so
// the counting is kept by run and only what grew is counted afresh — which is
// what a schedule cannot do, because where an answer leaves a card depends on
// every answer before it.
func TestARunThatHasNotChangedIsNotCountedAgain(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())
	on := review.CardID{Card: "k7m2xq9fzp", Template: "Recognize"}

	first := s.run(t, vaulttest.GetEpoch().AddDate(0, 0, -1))
	if _, err := first.Answer(t.Context(), on, review.Good, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.counted.Execute(t.Context(), s.vault); err != nil {
		t.Fatal(err)
	}

	// The run is left at its current position and its content is replaced with a line
	// nothing can read. A count that read it again would lose the day it holds.
	target := getRunFiles(t, s)
	if len(target) != 1 {
		t.Fatalf("the vault holds %v", target)
	}
	was, err := s.env.Stub.Store.Read(t.Context(), target[0])
	if err != nil {
		t.Fatal(err)
	}
	s.env.Stub.Store.WriteFile(target[0], spaces(len(was)))

	got, err := s.counted.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if got.Answered != 1 {
		t.Errorf("a run of the same length was read again: %+v", got)
	}
}

// A run that grew is counted afresh, so a session's own answers are in the
// counting as they are written.
func TestARunThatGrewIsCountedAfresh(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())
	on := review.CardID{Card: "k7m2xq9fzp", Template: "Recognize"}
	other := review.CardID{Card: "zpqrstvwxy", Template: "Recognize"}

	record := s.run(t, vaulttest.GetEpoch())
	if _, err := record.Answer(t.Context(), on, review.Good, 0); err != nil {
		t.Fatal(err)
	}
	first, err := s.counted.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if first.Answered != 1 {
		t.Fatalf("counted %+v", first)
	}

	if _, err := record.Answer(t.Context(), other, review.Good, 0); err != nil {
		t.Fatal(err)
	}
	second, err := s.counted.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if second.Answered != 2 {
		t.Errorf("the answer written after the counting is not in it: %+v", second)
	}
}

// One identifier is one answer, however many files carry it. A synchronizer
// that meets a conflict leaves a second copy of a run next to the first, and the
// day counts the answer once.
func TestARunCopiedBelowAnotherNameIsCountedOnce(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())
	on := review.CardID{Card: "k7m2xq9fzp", Template: "Recognize"}
	if _, err := s.run(t, vaulttest.GetEpoch()).Answer(t.Context(), on, review.Good, 0); err != nil {
		t.Fatal(err)
	}
	writeConflictedCopies(t, s)

	// Once from the files, and again from what the first counting kept.
	for _, from := range []string{"the files", "the counting kept"} {
		got, err := s.counted.Execute(t.Context(), s.vault)
		if err != nil {
			t.Fatal(err)
		}
		if got.Answered != 1 {
			t.Errorf("counted from %s, the vault holds %d answers, want the one given",
				from, got.Answered)
		}
		if day := got.Days[getToday().GetName(vaulttest.GetEpoch())].Answered; day != 1 {
			t.Errorf("counted from %s, today came to %d, want 1: %v", from, day, got.Days)
		}
	}
}

func writeConflictedCopies(t *testing.T, s vaulted) {
	t.Helper()
	for _, name := range getRunFiles(t, s) {
		raw, err := s.env.Stub.Store.Read(t.Context(), name)
		if err != nil {
			t.Fatal(err)
		}
		stem := strings.TrimSuffix(name, ".jsonl") +
			" (conflicted copy).jsonl"
		s.env.Stub.Store.WriteFile(stem, raw)
	}
}

func getRunFiles(t *testing.T, s vaulted) []string {
	t.Helper()
	entries, err := s.env.Stub.Store.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, one := range entries {
		out = append(out, one.Name)
	}
	return out
}

func spaces(n int) []byte {
	out := make([]byte, n)
	for item := range out {
		out[item] = ' '
	}
	return out
}

// Upcoming cards are counted by the day they fall due, which covers the week
// ahead as well as the year behind.
func TestWhatIsStillToComeIsCountedByDay(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())
	on := review.CardID{Card: "k7m2xq9fzp", Template: "Recognize"}

	// Answered easily, so it is days away and not minutes.
	if _, err := s.run(t, vaulttest.GetEpoch()).Answer(t.Context(), on, review.Easy, 0); err != nil {
		t.Fatal(err)
	}

	schedules, err := s.schedules.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	due := schedules[on].Due

	got, err := s.counted.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if got.Due[getToday().GetName(due)] != 1 {
		t.Errorf("the day it falls on comes to %d, want the card: %v", got.Due[getToday().GetName(due)], got.Due)
	}
	if len(got.Due) != 1 {
		t.Errorf("what is still to come is %v, want the one card", got.Due)
	}
}

func TestACardDueTodayIsNotCountedAsStillToCome(t *testing.T) {
	t.Parallel()
	s := openVault(t, newStudiedNotes(40))
	run := s.run(t, vaulttest.GetEpoch())
	for i := range 40 {
		rating := review.Again
		if i%2 == 0 {
			rating = review.Easy
		}
		if _, err := run.Answer(t.Context(), review.CardID{Card: cardID(i), Template: "Recognize"}, rating, 0); err != nil {
			t.Fatal(err)
		}
	}

	got, err := s.counted.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	total := 0
	for _, cards := range got.Due {
		total += cards
	}
	if total != 20 {
		t.Errorf("%d cards are still to come, want the 20 answered easily: %v", total, got.Due)
	}
}

func TestCountAnswers_EmptyVaultHasNoDueCards(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())

	got, err := s.counted.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Due) != 0 {
		t.Errorf("a vault nobody answered has %v still to come", got.Due)
	}
}

// countedCache is the day counts as a test writes them: enough of the shape to
// say what the cache claims, and to say it under a version of its own.
type countedCache struct {
	V    int                `json:"v"`
	Day  string             `json:"day"`
	Runs []countedCachedRun `json:"runs"`
}

type countedTally struct {
	Answered int `json:"answered"`
	Again    int `json:"again"`
	Hard     int `json:"hard"`
	Good     int `json:"good"`
	Easy     int `json:"easy"`
}

type countedCachedRun struct {
	Name string                  `json:"name"`
	Size int                     `json:"size"`
	Days map[string]countedTally `json:"days"`
	IDs  []string                `json:"ids"`
}

func writeCache(t *testing.T, s vaulted, version int, days map[string]review.Tally) {
	t.Helper()
	if _, err := s.counted.Execute(t.Context(), s.vault); err != nil {
		t.Fatal(err)
	}
	raw, err := s.counted.Cache.Read(t.Context(), s.vault.ID)
	if err != nil {
		t.Fatal(err)
	}
	var was countedCache
	if err := json.Unmarshal(raw, &was); err != nil {
		t.Fatal(err)
	}
	if len(was.Runs) != 1 {
		t.Fatalf("the counting was kept from %d runs, want the one", len(was.Runs))
	}
	was.V, was.Runs[0].Days = version, make(map[string]countedTally, len(days))
	for name, tally := range days {
		was.Runs[0].Days[name] = countedTally(tally)
	}

	now, err := json.Marshal(was)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.counted.Cache.Write(t.Context(), s.vault.ID, now); err != nil {
		t.Fatal(err)
	}
}

// A cache written in another shape is not read: its contents differ from what
// this build writes, and the answers are counted again.
func TestACacheOfAnotherShapeIsCountedAfresh(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())
	on := review.CardID{Card: "k7m2xq9fzp", Template: "Recognize"}
	if _, err := s.run(t, vaulttest.GetEpoch()).Answer(t.Context(), on, review.Good, 0); err != nil {
		t.Fatal(err)
	}

	writeCache(t, s, 0, map[string]review.Tally{"1999-01-01": {Answered: 99, Good: 99}})

	got, err := s.counted.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if _, target := got.Days["1999-01-01"]; target {
		t.Errorf("a cache of another shape was believed: %v", got.Days)
	}
	if got.Answered != 1 {
		t.Errorf("the vault holds %d answers, want the one written", got.Answered)
	}
}

// A cache in the shape this build writes is trusted. The shape, and not the
// file name, decides whether the cache is read.
func TestACacheOfThisShapeIsBelieved(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())
	on := review.CardID{Card: "k7m2xq9fzp", Template: "Recognize"}
	if _, err := s.run(t, vaulttest.GetEpoch()).Answer(t.Context(), on, review.Good, 0); err != nil {
		t.Fatal(err)
	}

	writeCache(t, s, 2, map[string]review.Tally{"1999-01-01": {Answered: 99, Good: 99}})

	got, err := s.counted.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if got.Days["1999-01-01"].Answered != 99 {
		t.Errorf("the cache was not read: %v", got.Days)
	}
}

// A build that caches nothing counts the whole log at every launch and returns
// the same result as one that caches.
func TestAVaultIsCountedWithNothingCached(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())
	on := review.CardID{Card: "k7m2xq9fzp", Template: "Recognize"}
	if _, err := s.run(t, vaulttest.GetEpoch()).Answer(t.Context(), on, review.Good, 0); err != nil {
		t.Fatal(err)
	}

	countReviews := s.counted
	countReviews.Cache = nil

	got, err := countReviews.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if got.Answered != 1 || got.Days[getToday().GetName(vaulttest.GetEpoch())].Answered != 1 {
		t.Errorf("counted %+v", got)
	}
}

// Upcoming cards are computed from the schedules. A counting without a
// scheduler reports the answers and no upcoming cards, and does not fail.
func TestWithNoSchedulerNothingIsStillToCome(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())
	on := review.CardID{Card: "k7m2xq9fzp", Template: "Recognize"}
	if _, err := s.run(t, vaulttest.GetEpoch()).Answer(t.Context(), on, review.Easy, 0); err != nil {
		t.Fatal(err)
	}

	scheds := flashcards.NewSchedules(s.logs, reviewjson.Codec{}, nil, getToday(), flashcards.ListReviewCards{}, presets.OpenReads{})
	blind := flashcards.NewCountReviews(s.logs, reviewjson.Codec{}, scheds, getToday(), vaulttest.NewClock())

	got, err := blind.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Due) != 0 {
		t.Errorf("what is still to come is %v, want nothing", got.Due)
	}
	if got.Answered != 1 {
		t.Errorf("the vault holds %d answers, want the one written", got.Answered)
	}
}

// A card due today is not counted as upcoming, however it was answered.
func TestACardDueTodayIsNotStillToCome(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())
	on := review.CardID{Card: "k7m2xq9fzp", Template: "Recognize"}

	// Answered again, so it is due again within minutes and is due today.
	if _, err := s.run(t, vaulttest.GetEpoch()).Answer(t.Context(), on, review.Again, 0); err != nil {
		t.Fatal(err)
	}

	got, err := s.counted.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Due) != 0 {
		t.Errorf("a card counter today is counted as still to come: %v", got.Due)
	}
}
