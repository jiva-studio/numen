package flashcards

import (
	"context"
	"errors"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/adapter/reviewjson"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/format"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
	machineclock "github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/adapter/clock"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/vaulttest"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/ports"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/cards"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/presets"
)

func TestCurveInternalsAndErrors(t *testing.T) {
	ctx := t.Context()
	v := domain.Vault{ID: "v1"}
	now := time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC)
	day := review.Day{Starts: 0, In: time.UTC}
	errBoom := errors.New("boom")

	pc := NewProjectCurve(ListReviewCards{}, Schedules{}, presets.OpenReads{}, day, newFakeClock(now))
	if pc.Cores != 0 || pc.GetScheduler != nil {
		t.Fatalf("expected Cores=0 and By=nil from NewProjectCurve, got %+v", pc)
	}

	goalDatePreset := review.NewDefaultPreset()
	goalDatePreset.Goal = review.GoalDate
	goalDatePreset.By = time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	if err := checkGoal(goalDatePreset); err != nil {
		t.Fatalf("expected nil from checkGoal for GoalDate, got %v", err)
	}

	// Test getScheduledDecks branches: path == "", links == nil, backlinks error.
	rcDecks := NewListReviewCards(
		stubVaultReaders{},
		stubNoteQueries{has: true, paths: map[domain.NoteType][]string{format.TypeDeck: {"decks/A.md"}}},
		cards.NewRead(stubVaultReaders{}, nil),
	)
	pcNoLinks := NewProjectCurve(rcDecks, Schedules{}, presets.NewOpenReads(presets.Config{}), day, newFakeClock(now))
	decks1, err := pcNoLinks.getScheduledDecks(ctx, v, "P.md")
	if err != nil || !slices.Equal(decks1, []string{"decks/A.md"}) {
		t.Fatalf("expected all decks when links == nil, got %v, %v", decks1, err)
	}
	pcBacklinkErr := NewProjectCurve(
		rcDecks, Schedules{}, presets.NewOpenReads(presets.Config{Links: stubLinkQueries{backlinksErr: errBoom}}), day, newFakeClock(now),
	)
	if _, err := pcBacklinkErr.getScheduledDecks(ctx, v, "P.md"); !errors.Is(err, errBoom) {
		t.Fatalf("expected backlinks error, got %v", err)
	}
	decksDefault, err := pcBacklinkErr.getScheduledDecks(ctx, v, "")
	if err != nil || !slices.Equal(decksDefault, []string{"decks/A.md"}) {
		t.Fatalf("expected all decks when path is empty even if backlinks would fail, got %v, %v", decksDefault, err)
	}

	// Test readScheduledCards error, caching per deck, and continue on non-matching deck.
	readsFail := presets.NewOpenReads(presets.Config{Links: stubLinkQueries{linksErr: errBoom}}).Execute()
	c1 := ReviewCard{ID: review.CardID{Card: "c1", Template: "T"}, Deck: "decks/A.md"}
	c2 := ReviewCard{ID: review.CardID{Card: "c2", Template: "T"}, Deck: "decks/A.md"}
	c3 := ReviewCard{ID: review.CardID{Card: "c3", Template: "T"}, Deck: "decks/B.md"}
	if _, err := pc.readScheduledCards(ctx, v, readsFail, "P.md", []ReviewCard{c1}, nil); !errors.Is(err, errBoom) {
		t.Fatalf("expected readScheduledCards error, got %v", err)
	}
	if _, err := pc.countPointingDecks(ctx, v, readsFail, "P.md", []string{"decks/A.md"}, nil); !errors.Is(err, errBoom) {
		t.Fatalf("expected countPointingDecks error, got %v", err)
	}

	env := vaulttest.New(t, vaulttest.Notes{
		"Term.md": vaulttest.NewCardModel("Term", "---\ntype: card-model\nfields:\n  - Front\n---\n\n## Card\n\n### Front\n\n{{Front}}\n\n### Back\n\n{{Front}}\n"),
		"P.md":    vaulttest.NewPreset("P", "---\ntype: preset\n---\n"),
		"Q.md":    vaulttest.NewPreset("Q", "---\ntype: preset\n---\n"),
		"decks/A.md": vaulttest.NewDeck("---\ntype: deck\nlinks:\n  - to: P\n    role: ref\n    type: preset\n---\n"+
			"\n## One ^k7m2xq9fzp\n\n[[Term]]\n\n### Front\n\na\n\n## Two ^3f4g5h6j7k\n\n[[Term]]\n\n### Front\n\nb\n", vaulttest.NewPresetLink("P", "P.md")),
		"decks/B.md": vaulttest.NewDeck("---\ntype: deck\nlinks:\n  - to: Q\n    role: ref\n    type: preset\n---\n"+
			"\n## Three ^9z8y7x6w5v\n\n[[Term]]\n\n### Front\n\nc\n", vaulttest.NewPresetLink("Q", "Q.md")),
	})
	deckPresets := presets.NewOpenReads(presets.Config{
		Readers: env.Ports.Readers,
		Writers: env.Ports.Writers,
		Links:   env.Queries,
		Notes:   env.Queries,
		Index:   indexNothing,
		Now:     newFakeClock(now),
		Day:     day,
	})
	sc, err := pc.readScheduledCards(
		ctx, env.Vault, deckPresets.Execute(), "P.md",
		[]ReviewCard{c3, c1, c2},
		map[review.CardID]review.Schedule{c1.ID: {Due: now.Add(-24 * time.Hour), Reps: 1}},
	)
	if err != nil {
		t.Fatal(err)
	}
	if !sc.decks["decks/A.md"] || sc.decks["decks/B.md"] || sc.unreviewed != 1 || len(sc.schedules) != 1 {
		t.Fatalf("unexpected scheduledCards: %+v", sc)
	}

	// Test computePlaces error propagation and custom By scheduler.
	if err := pc.computePlaces(3, func(index int) error {
		if index == 1 {
			return errBoom
		}
		return nil
	}); !errors.Is(err, errBoom) {
		t.Fatalf("expected computePlaces to return place error, got %v", err)
	}
	calledBy := false
	pcCustom := pc
	pcCustom.GetScheduler = func(retention float64) review.Scheduler {
		calledBy = true
		return review.NewFSRSAt(retention)
	}
	_ = pcCustom.getScheduler(0.9)
	if !calledBy {
		t.Fatal("expected custom By scheduler to be called")
	}

	// Test ProjectCurve.Execute error branches (log read error, assignment error, countPointingDecks error, simulation error)
	// and Overdue / Unbegun population.
	rcEnv := NewListReviewCards(env.Ports.Readers, env.Queries, cards.NewRead(env.Ports.Readers, env.Queries))
	schedLogErr := NewSchedules(stubLogStores{openErr: errBoom}, reviewjson.Codec{}, review.NewFSRS(), day, rcEnv, deckPresets)
	if _, err := NewProjectCurve(rcEnv, schedLogErr, deckPresets, day, newFakeClock(now)).Execute(
		ctx, env.Vault, "P.md", review.NewDefaultPreset(),
	); !errors.Is(err, errBoom) {
		t.Fatalf("expected log error in ProjectCurve.Execute, got %v", err)
	}

	// Assignment error when path == "" (so getScheduledDecks doesn't use links) and presets.links fails on GetForDeck.
	presetsLinkFail := presets.NewOpenReads(presets.Config{
		Readers: env.Ports.Readers,
		Writers: env.Ports.Writers,
		Links:   stubLinkQueries{linksErr: errBoom},
		Notes:   env.Queries,
		Index:   indexNothing,
		Now:     newFakeClock(now),
	})
	schedLinkFail := NewSchedules(env.Ports.Logs, reviewjson.Codec{}, review.NewFSRS(), day, rcEnv, presetsLinkFail)
	if _, err := NewProjectCurve(rcEnv, schedLinkFail, presetsLinkFail, day, newFakeClock(now)).Execute(
		ctx, env.Vault, "", review.NewDefaultPreset(),
	); !errors.Is(err, errBoom) {
		t.Fatalf("expected assignment error in ProjectCurve.Execute, got %v", err)
	}

	// countPointingDecks error when an empty deck (no reviewCards) fails GetForDeck.
	envEmptyDeck := vaulttest.New(t, vaulttest.Notes{
		"decks/Empty.md": vaulttest.NewDeck("---\ntype: deck\n---\n"),
	})
	rcEmptyDeck := NewListReviewCards(envEmptyDeck.Ports.Readers, envEmptyDeck.Queries, cards.NewRead(envEmptyDeck.Ports.Readers, envEmptyDeck.Queries))
	presetsEmptyFail := presets.NewOpenReads(presets.Config{
		Readers: envEmptyDeck.Ports.Readers,
		Writers: envEmptyDeck.Ports.Writers,
		Links:   stubLinkQueries{linksErr: errBoom},
		Notes:   envEmptyDeck.Queries,
		Index:   indexNothing,
		Now:     newFakeClock(now),
	})

	schedEmptyDeck := NewSchedules(envEmptyDeck.Ports.Logs, reviewjson.Codec{}, review.NewFSRS(), day, rcEmptyDeck, presetsEmptyFail)
	if _, err := NewProjectCurve(rcEmptyDeck, schedEmptyDeck, presetsEmptyFail, day, newFakeClock(now)).Execute(
		ctx, envEmptyDeck.Vault, "", review.NewDefaultPreset(),
	); !errors.Is(err, errBoom) {
		t.Fatalf("expected countPointingDecks error in ProjectCurve.Execute, got %v", err)
	}

	// Canceled context triggers run.Curve error at line 155.
	ctxCancel, cancel := context.WithCancel(ctx)
	cancel()
	schedEnv := NewSchedules(env.Ports.Logs, reviewjson.Codec{}, review.NewFSRS(), day, rcEnv, deckPresets)
	if _, err := NewProjectCurve(rcEnv, schedEnv, deckPresets, day, newFakeClock(now)).Execute(
		ctxCancel, env.Vault, "P.md", review.NewDefaultPreset(),
	); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled from run.Curve in ProjectCurve.Execute, got %v", err)
	}

	// Successful Execute with 1 overdue card and 1 unbegun card in decks/A.md.
	writer, err := Log{Stores: env.Ports.Logs, Entropy: machineclock.Entropy{}, Format: reviewjson.Codec{}}.Open(ctx, env.Vault, now.Add(-48*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewRecord(newFakeClock(now.Add(-48*time.Hour)), machineclock.Entropy{}).Answer(
		ctx, writer, review.CardID{Card: "k7m2xq9fzp", Template: "Card"}, review.Again, time.Second,
	); err != nil {
		t.Fatal(err)
	}
	gotCurve, err := NewProjectCurve(rcEnv, schedEnv, deckPresets, day, newFakeClock(now)).Execute(
		ctx, env.Vault, "P.md", review.NewDefaultPreset(),
	)
	if err != nil {
		t.Fatal(err)
	}
	if gotCurve.Overdue != 1 || gotCurve.Unbegun != 1 {
		t.Fatalf("expected Overdue=1 and Unbegun=1, got Overdue=%d Unbegun=%d", gotCurve.Overdue, gotCurve.Unbegun)
	}
}

func TestLogInternalsAndErrors(t *testing.T) {
	ctx := t.Context()
	v := domain.Vault{ID: "v1"}
	now := time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC)
	errBoom := errors.New("boom")

	a := review.Answer{
		ID:         "01J00000000000000000000001",
		ReviewCard: review.CardID{Card: "c1", Template: "T"},
		At:         now,
		Rating:     review.Good,
	}
	rl := ReviewLog{Answers: []review.Answer{a}}
	if len(rl.GetHistory()) != 1 {
		t.Fatalf("expected GetHistory with nil order to order answers, got %+v", rl.GetHistory())
	}

	logFail := Log{Stores: stubLogStores{openErr: errBoom}, Format: reviewjson.Codec{}}
	if _, err := logFail.GetLogFiles(ctx, v); !errors.Is(err, errBoom) {
		t.Fatalf("expected Open error in GetLogFiles, got %v", err)
	}
	if _, err := logFail.Read(ctx, v); !errors.Is(err, errBoom) {
		t.Fatalf("expected Open error in Read, got %v", err)
	}
	if _, err := logFail.Open(ctx, v, now); !errors.Is(err, errBoom) {
		t.Fatalf("expected Open error in Log.Open, got %v", err)
	}

	storeGone := stubLogStore{
		readFn: func(_ context.Context, _ string) ([]byte, error) {
			return nil, fs.ErrNotExist
		},
	}
	lfGone, err := (Log{Format: reviewjson.Codec{}}).ReadFile(ctx, storeGone, ports.Entry{Run: "gone"})
	if err != nil || !lfGone.IsGone || lfGone.Size != 0 || lfGone.Skipped != 0 {
		t.Fatalf("expected IsGone with Size=0 Skipped=0, got %+v, %v", lfGone, err)
	}

	storeLocked := stubLogStore{
		readFn: func(_ context.Context, _ string) ([]byte, error) {
			return nil, ports.ErrLockedByAnother
		},
	}
	lfLocked, err := (Log{Format: reviewjson.Codec{}}).ReadFile(ctx, storeLocked, ports.Entry{Run: "locked"})
	if err != nil || !lfLocked.IsUnreadable || lfLocked.Size != 0 || lfLocked.Skipped != 1 {
		t.Fatalf("expected IsUnreadable with Size=0 Skipped=1, got %+v, %v", lfLocked, err)
	}

	rec := NewRecord(newFakeClock(now), machineclock.Entropy{})
	writer := &LogWriter{store: stubLogStore{}, format: reviewjson.Codec{}, run: "r1"}
	if _, err := rec.Answer(ctx, writer, review.CardID{Card: "c1", Template: "T"}, review.Rating(99), 0); !errors.Is(err, ErrNoRating) {
		t.Fatalf("expected wrapped ErrNoRating, got %v", err)
	}
	undone, err := rec.TakeBack(ctx, writer, "01J00000000000000000000001")
	if err != nil {
		t.Fatal(err)
	}
	if undone.Undoes != "01J00000000000000000000001" || undone.Rating != 0 || undone.Took != 0 || undone.ReviewCard != (review.CardID{}) {
		t.Fatalf("unexpected TakeBack answer: %+v", undone)
	}

	writerFail := &LogWriter{store: stubLogStore{appendErr: errBoom}, format: reviewjson.Codec{}, run: "r2"}
	if _, err := rec.TakeBack(ctx, writerFail, "01J00000000000000000000001"); !errors.Is(err, errBoom) {
		t.Fatalf("expected TakeBack append error, got %v", err)
	}
}

func TestAssignCardIDsInternalsAndErrors(t *testing.T) {
	ctx := t.Context()
	v := domain.Vault{ID: "v1"}
	errBoom := errors.New("boom")

	// Test AssignCardIDs: nil notes, ListPathsOfType error, deck read error followed by valid deck.
	ac := cards.NewAssignCardIDs(nil, nil, nil)
	resNil, err := ac.Execute(ctx, v)
	if err != nil || len(resNil.Unwritten) != 0 {
		t.Fatalf("expected empty result when notes is nil, got %+v, %v", resNil, err)
	}
	acErr := cards.NewAssignCardIDs(stubNoteQueries{pathsErr: map[domain.NoteType]error{format.TypeDeck: errBoom}}, nil, nil)
	if _, err := acErr.Execute(ctx, v); !errors.Is(err, errBoom) {
		t.Fatalf("expected ListPathsOfType error from AssignCardIDs, got %v", err)
	}
	acReadErr := cards.NewAssignCardIDs(
		stubNoteQueries{paths: map[domain.NoteType][]string{format.TypeDeck: {"Broken.md"}}},
		cards.NewRead(stubVaultReaders{openErr: errBoom}, nil), nil,
	)
	resReadErr, err := acReadErr.Execute(ctx, v)
	if err != nil || len(resReadErr.Unwritten) != 0 {
		t.Fatalf("expected a deck with a read error to be skipped, got %+v, %v", resReadErr, err)
	}

	env := vaulttest.New(t, vaulttest.Notes{
		"NotADeck.md":   vaulttest.NewPage("NotADeck", "plain note\n"),
		"decks/Good.md": vaulttest.NewDeck("---\ntype: deck\n---\n\n## One\n\n[[Term]]\n\n### Front\n\nhi\n"),
	})
	acMulti := cards.NewAssignCardIDs(
		stubNoteQueries{
			paths: map[domain.NoteType][]string{
				format.TypeDeck: {"Missing.md", "NotADeck.md", "decks/Good.md"},
			},
		},
		cards.NewRead(env.Ports.Readers, env.Queries),
		cards.NewWrite(env.Ports.Readers, env.Ports.Writers, env.Queries, indexNothing,
			newFakeClock(time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC)), machineclock.Entropy{}),
	)
	if _, err := acMulti.Execute(ctx, env.Vault); err != nil {
		t.Fatal(err)
	}
	goodRaw := readVaultFile(t, env, "decks/Good.md")
	if !strings.Contains(goodRaw, "^") {
		t.Fatalf("expected decks/Good.md to receive card ID after skipping unreadable/non-deck notes, got %q", goodRaw)
	}
}
