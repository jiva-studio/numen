package flashcards

import (
	"context"
	"errors"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/adapter/reviewjson"
	"io/fs"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/format"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/vaulttest"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/ports"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/cards"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/presets"
)

func TestRowsOfDecksAreSortedByPath(t *testing.T) {
	rows := make(deckRows)
	want := make([]string, 0, 26)
	for letter := 'A'; letter <= 'Z'; letter++ {
		want = append(want, "decks/"+string(letter)+".md")
		rows.get("decks/" + string('Z'-letter+'A') + ".md")
	}

	got := make([]string, 0, len(want))
	for _, row := range rows.getSortedRows() {
		got = append(got, row.Deck)
	}
	if !slices.Equal(got, want) {
		t.Errorf("the rows are %v, want %v", got, want)
	}
}

func TestCardsDueInternalsAndErrors(t *testing.T) {
	ctx := t.Context()
	v := domain.Vault{ID: "v1"}
	now := time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC)
	day := review.Day{Starts: 0, In: time.UTC}
	errBoom := errors.New("boom")

	c1 := ReviewCard{ID: review.CardID{Card: "c1", Template: "T"}, Deck: "decks/B.md"}
	c2 := ReviewCard{ID: review.CardID{Card: "c2", Template: "T"}, Deck: "decks/A.md"}
	rows := make(deckRows)
	bDue := &budgets{
		reviewCardPresets: map[review.CardID]string{c1.ID: "P.md", c2.ID: "P.md"},
		cards:             map[string]int{"P.md": 2},
		allowances:        map[string]*allowance{"P.md": {}},
	}
	var out review.CardsDue
	dueMap, newMap := rows.countDueAndNew(bDue, cardSelection{dueCards: []ReviewCard{c1, c2}}, &out)
	if rows.get("decks/B.md").Due != 1 || rows.get("decks/A.md").Due != 1 {
		t.Fatalf("expected per-deck Due incremented, got %+v, %+v", rows["decks/A.md"], rows["decks/B.md"])
	}
	sortedDecks := rows.getSortedRows()
	if len(sortedDecks) != 2 || sortedDecks[0].Deck != "decks/A.md" || sortedDecks[1].Deck != "decks/B.md" {
		t.Fatalf("expected sorted decks, got %+v", sortedDecks)
	}
	presetDue := bDue.getCardsDue(dueMap, newMap)
	if len(presetDue) != 1 || presetDue[0].Decks != 0 || presetDue[0].Due != 2 {
		t.Fatalf("unexpected getCardsDue: %+v", presetDue)
	}

	uNoNotes := NewCountCardsDue(ListReviewCards{}, nil, Schedules{}, presets.OpenReads{}, day, newFakeClock(now))
	gotNoNotes, err := uNoNotes.getPresets(ctx, v, nil, bDue, dueMap, newMap)
	if err != nil || len(gotNoNotes) != 1 || gotNoNotes[0].Decks != 0 {
		t.Fatalf("expected getPresets without notes to return out directly, got %+v, %v", gotNoNotes, err)
	}

	uDeckErr := NewCountCardsDue(ListReviewCards{}, stubNoteQueries{pathsErr: map[domain.NoteType]error{format.TypeDeck: errBoom}}, Schedules{}, presets.OpenReads{}, day, newFakeClock(now))
	if _, err := uDeckErr.getPresets(ctx, v, nil, bDue, dueMap, newMap); !errors.Is(err, errBoom) {
		t.Fatalf("expected deck paths error from getPresets, got %v", err)
	}

	uForDeckErr := NewCountCardsDue(ListReviewCards{}, stubNoteQueries{paths: map[domain.NoteType][]string{format.TypeDeck: {"decks/A.md"}}}, Schedules{}, presets.OpenReads{}, day, newFakeClock(now))
	readsLinkErr := presets.NewOpenReads(presets.Config{Links: stubLinkQueries{linksErr: errBoom}}).Execute()
	if _, err := uForDeckErr.getPresets(ctx, v, readsLinkErr, bDue, dueMap, newMap); !errors.Is(err, errBoom) {
		t.Fatalf("expected GetForDeck error from getPresets, got %v", err)
	}

	uPresetPathsErr := NewCountCardsDue(ListReviewCards{}, stubNoteQueries{
		paths:    map[domain.NoteType][]string{format.TypeDeck: nil},
		pathsErr: map[domain.NoteType]error{format.TypePreset: errBoom},
	}, Schedules{}, presets.OpenReads{}, day, newFakeClock(now))
	if _, err := uPresetPathsErr.getPresets(ctx, v, presets.OpenReads{}.Execute(), bDue, dueMap, newMap); !errors.Is(err, errBoom) {
		t.Fatalf("expected preset paths error from getPresets, got %v", err)
	}

	uPresetReadErr := NewCountCardsDue(ListReviewCards{}, stubNoteQueries{
		paths: map[domain.NoteType][]string{
			format.TypePreset: {"P.md", "Q.md"},
		},
	}, Schedules{}, presets.OpenReads{}, day, newFakeClock(now))
	readsOpenErr := presets.NewOpenReads(presets.Config{Readers: stubVaultReaders{openErr: errBoom}, Now: newFakeClock(now)}).Execute()
	if _, err := uPresetReadErr.getPresets(ctx, v, readsOpenErr, bDue, dueMap, newMap); !errors.Is(err, errBoom) {
		t.Fatalf("expected read error for second preset Q.md after pointed P.md, got %v", err)
	}

	env := vaulttest.New(t, vaulttest.Notes{
		"Term.md":    vaulttest.NewCardModel("Term", "---\ntype: card-model\nfields:\n  - Front\n---\n\n## Card\n\n### Front\n\n{{Front}}\n\n### Back\n\n{{Front}}\n"),
		"decks/A.md": vaulttest.NewDeck("---\ntype: deck\n---\n\n## One ^k7m2xq9fzp\n\n[[Term]]\n\n### Front\n\nhi\n"),
	})
	rc := NewListReviewCards(env.Ports.Readers, env.Queries, cards.NewRead(env.Ports.Readers, env.Queries))
	deckPresets := presets.NewOpenReads(presets.Config{
		Readers: env.Ports.Readers,
		Writers: env.Ports.Writers,
		Links:   env.Queries,
		Notes:   env.Queries,
		Index:   indexNothing,
		Now:     newFakeClock(now),
		Day:     day,
	})
	sched := NewSchedules(env.Ports.Logs, reviewjson.Codec{}, review.NewFSRS(), day, rc, deckPresets)
	dueUC := NewCountCardsDue(rc, env.Queries, sched, deckPresets, day, newFakeClock(now))

	if _, err := NewCountCardsDue(
		NewListReviewCards(env.Ports.Readers, stubNoteQueries{hasErr: errBoom}, cards.NewRead(env.Ports.Readers, env.Queries)),
		stubNoteQueries{hasErr: errBoom},
		sched, deckPresets, day, newFakeClock(now),
	).readInputs(ctx, v); !errors.Is(err, errBoom) {
		t.Fatalf("expected reviewCards error in readInputs, got %v", err)
	}

	if _, err := NewCountCardsDue(
		rc,
		env.Queries,
		NewSchedules(stubLogStores{openErr: errBoom}, reviewjson.Codec{}, review.NewFSRS(), day, rc, deckPresets),
		deckPresets, day, newFakeClock(now),
	).readInputs(ctx, env.Vault); !errors.Is(err, errBoom) {
		t.Fatalf("expected log read error in readInputs, got %v", err)
	}

	badPresets := presets.NewOpenReads(presets.Config{
		Readers: env.Ports.Readers,
		Writers: env.Ports.Writers,
		Links:   stubLinkQueries{linksErr: errBoom},
		Notes:   env.Queries,
		Index:   indexNothing,
		Now:     newFakeClock(now),
	})
	if _, err := NewCountCardsDue(
		rc,
		env.Queries,
		NewSchedules(env.Ports.Logs, reviewjson.Codec{}, review.NewFSRS(), day, rc, badPresets),
		badPresets, day, newFakeClock(now),
	).readInputs(ctx, env.Vault); !errors.Is(err, errBoom) {
		t.Fatalf("expected assignment error in readInputs, got %v", err)
	}

	// Trigger getPresets error at line 124 of Execute by having a preset path fail on read.
	notesWithBadPreset := stubNoteQueries{
		has: true,
		paths: map[domain.NoteType][]string{
			format.TypeDeck:   nil,
			format.TypePreset: {"BadPreset.md"},
		},
	}
	rcEmpty := NewListReviewCards(stubVaultReaders{openErr: errBoom}, notesWithBadPreset, cards.NewRead(stubVaultReaders{openErr: errBoom}, nil))
	presetsOpenFail := presets.NewOpenReads(presets.Config{
		Readers: stubVaultReaders{openErr: errBoom},
		Notes:   notesWithBadPreset,
		Now:     newFakeClock(now),
	})
	schedEmpty := NewSchedules(env.Ports.Logs, reviewjson.Codec{}, review.NewFSRS(), day, rcEmpty, presetsOpenFail)
	if _, err := NewCountCardsDue(rcEmpty, notesWithBadPreset, schedEmpty, presetsOpenFail, day, newFakeClock(now)).Execute(ctx, env.Vault); !errors.Is(err, errBoom) {
		t.Fatalf("expected getPresets error in CountCardsDue.Execute, got %v", err)
	}
	_ = dueUC
}

type countingLogStores struct {
	calls      int
	failOnCall int
	err        error
	store      ports.LogStore
}

func (c *countingLogStores) Open(_ domain.Vault) (ports.LogStore, error) {
	c.calls++
	if c.calls == c.failOnCall {
		return nil, c.err
	}
	return c.store, nil
}

type cancelingNoteQueries struct {
	stubNoteQueries
	cancel context.CancelFunc
}

func (c cancelingNoteQueries) ListPathsOfType(
	ctx context.Context, id domain.VaultID, kind domain.NoteType,
) ([]string, error) {
	if c.cancel != nil {
		c.cancel()
	}
	return c.stubNoteQueries.ListPathsOfType(ctx, id, kind)
}

type cancelingScheduleStore struct {
	stubScheduleStore
	cancel context.CancelFunc
}

func (c *cancelingScheduleStore) Read(ctx context.Context, id domain.VaultID) ([]byte, error) {
	if c.cancel != nil {
		c.cancel()
	}
	return c.stubScheduleStore.Read(ctx, id)
}

func TestCardsDueCancellationPaths(t *testing.T) {
	v := domain.Vault{ID: "v1"}
	now := time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC)
	day := review.Day{Starts: 0, In: time.UTC}

	ctx1, cancel1 := context.WithCancel(t.Context())
	rcCancel := NewListReviewCards(
		stubVaultReaders{reader: stubVaultReader{}},
		cancelingNoteQueries{
			stubNoteQueries: stubNoteQueries{has: true},
			cancel:          cancel1,
		},
		cards.NewRead(stubVaultReaders{reader: stubVaultReader{}}, nil),
	)
	uCancelAfterRC := NewCountCardsDue(rcCancel, cancelingNoteQueries{stubNoteQueries: stubNoteQueries{has: true}, cancel: cancel1}, Schedules{}, presets.OpenReads{}, day, newFakeClock(now))
	if _, err := uCancelAfterRC.readInputs(ctx1, v); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled after reviewCards.Execute, got %v", err)
	}

	ctx2, cancel2 := context.WithCancel(t.Context())
	rcOk := NewListReviewCards(
		stubVaultReaders{reader: stubVaultReader{}},
		stubNoteQueries{has: true},
		cards.NewRead(stubVaultReaders{reader: stubVaultReader{}}, nil),
	)
	schedCancel := NewSchedules(
		stubLogStores{store: stubLogStore{}}, reviewjson.Codec{},
		review.NewFSRS(), day, rcOk, presets.OpenReads{},
	)
	schedCancel.Cache = &cancelingScheduleStore{cancel: cancel2}
	uCancelAfterSched := NewCountCardsDue(rcOk, stubNoteQueries{has: true}, schedCancel, presets.OpenReads{}, day, newFakeClock(now))
	if _, err := uCancelAfterSched.readInputs(ctx2, v); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled after getSchedulesCached, got %v", err)
	}
}

func TestCountReviewsInternalsAndErrors(t *testing.T) {
	ctx := t.Context()
	v := domain.Vault{ID: "v1"}
	now := time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC)
	day := review.Day{Starts: 0, In: time.UTC}
	errBoom := errors.New("boom")

	uListFail := NewCountReviews(stubLogStores{openErr: errBoom}, reviewjson.Codec{}, Schedules{}, day, newFakeClock(now))
	if _, err := uListFail.Execute(ctx, v); !errors.Is(err, errBoom) {
		t.Fatalf("expected GetLogFiles error, got %v", err)
	}

	secondOpenFail := &countingLogStores{failOnCall: 2, err: errBoom, store: stubLogStore{}}
	uOpen2Fail := NewCountReviews(secondOpenFail, reviewjson.Codec{}, Schedules{}, day, newFakeClock(now))
	if _, err := uOpen2Fail.Execute(ctx, v); !errors.Is(err, errBoom) {
		t.Fatalf("expected second Open error, got %v", err)
	}

	t1 := addTallies(
		review.Tally{Answered: 4, Again: 1, Hard: 1, Good: 1, Easy: 1},
		review.Tally{Answered: 8, Again: 2, Hard: 2, Good: 2, Easy: 2},
	)
	if t1 != (review.Tally{Answered: 12, Again: 3, Hard: 3, Good: 3, Easy: 3}) {
		t.Fatalf("unexpected addTallies: %+v", t1)
	}

	a1 := review.Answer{
		ID:         "01J00000000000000000000001",
		ReviewCard: review.CardID{Card: "c1", Template: "T"},
		At:         now.Add(-48 * time.Hour),
		Rating:     review.Good,
	}
	a2 := review.Answer{
		ID:         "01J00000000000000000000002",
		ReviewCard: review.CardID{Card: "c1", Template: "T"},
		At:         now.Add(-24 * time.Hour),
		Rating:     review.Easy,
	}
	uncounted := getUncountedAnswers([]review.Answer{a1, a2}, map[string]bool{a1.ID: true})
	if len(uncounted) != 1 || uncounted[0].ID != a2.ID {
		t.Fatalf("unexpected getUncountedAnswers: %+v", uncounted)
	}
	if gotEmpty := getUncountedAnswers(nil, map[string]bool{}); gotEmpty == nil || len(gotEmpty) != 0 {
		t.Fatalf("expected non-nil empty slice from getUncountedAnswers, got %#v", gotEmpty)
	}

	raw1, err := reviewjson.Codec{}.WriteAnswer(a1)
	if err != nil {
		t.Fatal(err)
	}
	raw2, err := reviewjson.Codec{}.WriteAnswer(a2)
	if err != nil {
		t.Fatal(err)
	}

	// Test countFile with cached run that has repeated IDs and was not opened initially (coming == false),
	// and also test gone/unreadable files not appended to run.answers.
	storeRepeated := stubLogStore{
		entries: []ports.Entry{
			{Run: "01-gone", Size: 10},
			{Run: "02-unreadable", Size: 10},
			{Run: "03-first", Size: len(raw1)},
			{Run: "04-cached-repeat", Size: len(raw1) + len(raw2)},
		},
		readFn: func(_ context.Context, run string) ([]byte, error) {
			switch run {
			case "01-gone":
				return nil, fs.ErrNotExist
			case "02-unreadable":
				return nil, fs.ErrPermission
			case "03-first":
				return raw1, nil
			case "04-cached-repeat":
				return append(slices.Clone(raw1), raw2...), nil
			default:
				return nil, errBoom
			}
		},
	}
	uNoSched := NewCountReviews(stubLogStores{store: storeRepeated}, reviewjson.Codec{}, Schedules{}, day, newFakeClock(now))
	runState := reviewCounter{
		was: map[string]review.RunCache{
			"04-cached-repeat": {
				Name: "04-cached-repeat",
				Size: len(raw1) + len(raw2),
				Days: review.GetDayTallies(day, []review.Answer{a1, a2}),
				IDs:  []string{a1.ID, a2.ID},
			},
		},
		out:        ReviewCounts{Days: make(map[string]review.Tally)},
		countedIDs: make(map[string]bool),
		coming:     false,
	}
	logHelper := Log{Stores: stubLogStores{store: storeRepeated}, Format: reviewjson.Codec{}}
	for _, entry := range storeRepeated.entries {
		if err := uNoSched.countFile(ctx, logHelper, storeRepeated, entry, &runState); err != nil {
			t.Fatal(err)
		}
	}
	if runState.out.Answered != 2 {
		t.Fatalf("expected 2 unique answers counted across repeated cached run, got %d", runState.out.Answered)
	}
	if len(runState.answers) != 1 {
		t.Fatalf("expected only opened valid run appended when coming=false, got %d", len(runState.answers))
	}

	// Test countFile error on lazy read when !didOpen and isRepeated is true.
	storeFailLazy := stubLogStore{
		readFn: func(_ context.Context, _ string) ([]byte, error) {
			return nil, errBoom
		},
	}
	runFailLazy := reviewCounter{
		was: map[string]review.RunCache{
			"04-cached-repeat": {
				Name: "04-cached-repeat",
				Size: 10,
				IDs:  []string{a1.ID},
			},
		},
		out:        ReviewCounts{Days: make(map[string]review.Tally)},
		countedIDs: map[string]bool{a1.ID: true},
		coming:     false,
	}
	if err := uNoSched.countFile(
		ctx, Log{Stores: stubLogStores{store: storeFailLazy}, Format: reviewjson.Codec{}}, storeFailLazy,
		ports.Entry{Run: "04-cached-repeat", Size: 10}, &runFailLazy,
	); !errors.Is(err, errBoom) {
		t.Fatalf("expected error on lazy ReadFile for repeated cached run, got %v", err)
	}

	// Test getDueAndRetained when scheduler is nil (returns non-nil falls map),
	// when GetFromLog fails, when schedule IsNew() is skipped, and Retained is returned.
	fallsNil, retNil, err := uNoSched.getDueAndRetained(ctx, v, ReviewLog{})
	if err != nil || fallsNil == nil || retNil != nil {
		t.Fatalf("expected non-nil empty falls and nil retained when scheduler is nil, got %#v, %#v, %v",
			fallsNil, retNil, err)
	}

	schedFail := NewSchedules(
		stubLogStores{store: stubLogStore{}}, reviewjson.Codec{},
		review.NewFSRS(), day,
		NewListReviewCards(stubVaultReaders{}, stubNoteQueries{hasErr: errBoom}, cards.NewRead(stubVaultReaders{}, nil)),
		presets.NewOpenReads(presets.Config{Links: stubLinkQueries{}}),
	)
	uSchedFail := NewCountReviews(stubLogStores{store: stubLogStore{}}, reviewjson.Codec{}, schedFail, day, newFakeClock(now))
	if _, _, err := uSchedFail.getDueAndRetained(ctx, v, ReviewLog{}); !errors.Is(err, errBoom) {
		t.Fatalf("expected GetFromLog error from getDueAndRetained, got %v", err)
	}
	if _, err := uSchedFail.Execute(ctx, v); !errors.Is(err, errBoom) {
		t.Fatalf("expected Execute to propagate getDueAndRetained error, got %v", err)
	}

	// Test getDueAndRetained with a cached schedule that is IsNew() (Due is zero) so s.IsNew() is exercised,
	// plus an Easy answer that moves c1 into review and a second answer on it, so Retained is non-empty.
	aEasy := a1
	aEasy.Rating = review.Easy
	rawEasy, err := reviewjson.Codec{}.WriteAnswer(aEasy)
	if err != nil {
		t.Fatal(err)
	}
	schedWithNew := NewSchedules(stubLogStores{store: stubLogStore{
		entries: []ports.Entry{{Run: "01", Size: len(rawEasy) + len(raw2)}},
		readFn: func(_ context.Context, _ string) ([]byte, error) {
			return append(slices.Clone(rawEasy), raw2...), nil
		},
	}}, reviewjson.Codec{}, review.NewFSRS(), day, ListReviewCards{}, presets.OpenReads{})
	uWithRetained := NewCountReviews(schedWithNew.logs, reviewjson.Codec{}, schedWithNew, day, newFakeClock(now))
	uWithRetained.Cache = &stubScheduleStore{readErr: errBoom}
	counts, err := uWithRetained.Execute(ctx, v)
	if err != nil {
		t.Fatal(err)
	}
	if len(counts.Retained) == 0 {
		t.Fatalf("expected non-empty Retained map, got %+v", counts.Retained)
	}

	// Test GetReviewDays filtering Due, Retained, and error propagation.
	daysFail := NewGetReviewDays(uListFail)
	if _, err := daysFail.Execute(ctx, v, "", ""); !errors.Is(err, errBoom) {
		t.Fatalf("expected GetReviewDays error propagation, got %v", err)
	}
	daysOK := NewGetReviewDays(uWithRetained)
	filtered, err := daysOK.Execute(ctx, v, "2099-01-01", "2099-01-02")
	if err != nil {
		t.Fatal(err)
	}
	if len(filtered.Days) != 0 || len(filtered.Due) != 0 || len(filtered.Retained) != 0 {
		t.Fatalf("expected all maps filtered out for 2099 range, got Days=%v Due=%v Retained=%v",
			filtered.Days, filtered.Due, filtered.Retained)
	}
}
