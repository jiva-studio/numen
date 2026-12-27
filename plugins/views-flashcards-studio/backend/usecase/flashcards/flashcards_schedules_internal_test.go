package flashcards

import (
	"context"
	"errors"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/adapter/reviewjson"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock/clocktest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/format"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
	machineclock "github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/adapter/clock"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/vaulttest"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/ports"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/cards"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/presets"
)

func TestUseCasesSchedulesAndSessionInternals(t *testing.T) {
	ctx := t.Context()
	v := domain.Vault{ID: "v1"}
	now := time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC)
	errBoom := errors.New("boom")

	if keptVersion != 2 {
		t.Fatalf("expected keptVersion == 2, got %d", keptVersion)
	}

	// Test Schedules: getDayStartMark with non-nil In, getAssignment branches (nil links/notes, ErrNotCarried, error),
	// getAssignmentFrom branches (nil reads/links, GetForDeck error, multiple cards in same deck, mark digest),
	// getMark newline separator, Execute / GetFromLog errors, readRememberedRuns branches, remember sorting.
	loc := time.FixedZone("IST", 19800)
	dayLoc := review.Day{Starts: 2 * time.Hour, In: loc}
	sPlain := NewSchedules(stubLogStores{openErr: errBoom}, reviewjson.Codec{}, review.NewFSRS(), dayLoc, ListReviewCards{}, presets.OpenReads{})
	if !strings.HasSuffix(sPlain.getAssigner().getDayStartMark(), "\tIST") {
		t.Fatalf("expected timezone name in getDayStartMark, got %q", sPlain.getAssigner().getDayStartMark())
	}
	if getMark([]string{"ab", "c"}) == getMark([]string{"a", "bc"}) {
		t.Fatal("expected getMark newline separator to distinguish [ab,c] from [a,bc]")
	}

	assignPlain, err := sPlain.getAssignment(ctx, v)
	if err != nil || assignPlain.mark == "" {
		t.Fatalf("expected plain assignment when links/notes nil, got %+v, %v", assignPlain, err)
	}
	sNotCarried := NewSchedules(
		stubLogStores{}, reviewjson.Codec{}, review.NewFSRS(), dayLoc,
		NewListReviewCards(stubVaultReaders{}, stubNoteQueries{has: false}, cards.NewRead(stubVaultReaders{}, nil)),
		presets.NewOpenReads(presets.Config{Links: stubLinkQueries{}}),
	)
	if got, err := sNotCarried.getAssignment(ctx, v); err != nil || got.mark == "" {
		t.Fatalf("expected plain assignment on ErrNotCarried, got %+v, %v", got, err)
	}
	sHasErr := NewSchedules(
		stubLogStores{store: stubLogStore{}}, reviewjson.Codec{}, review.NewFSRS(), dayLoc,
		NewListReviewCards(stubVaultReaders{}, stubNoteQueries{hasErr: errBoom}, cards.NewRead(stubVaultReaders{}, nil)),
		presets.NewOpenReads(presets.Config{Links: stubLinkQueries{}}),
	)
	if _, err := sHasErr.getAssignment(ctx, v); !errors.Is(err, errBoom) {
		t.Fatalf("expected error from getAssignment when reviewCards.Execute fails, got %v", err)
	}
	if _, err := sHasErr.Execute(ctx, v); !errors.Is(err, errBoom) {
		t.Fatalf("expected getAssignment error in Schedules.Execute, got %v", err)
	}
	if _, err := sHasErr.GetFromLog(ctx, v, ReviewLog{}); !errors.Is(err, errBoom) {
		t.Fatalf("expected getAssignment error in Schedules.GetFromLog, got %v", err)
	}
	if _, err := sPlain.Execute(ctx, v); !errors.Is(err, errBoom) {
		t.Fatalf("expected GetLogFiles error in Schedules.Execute, got %v", err)
	}

	secondLogFail := &countingLogStores{failOnCall: 2, err: errBoom, store: stubLogStore{}}
	sReadFail := NewSchedules(secondLogFail, reviewjson.Codec{}, review.NewFSRS(), dayLoc, ListReviewCards{}, presets.OpenReads{})
	if _, err := sReadFail.Execute(ctx, v); !errors.Is(err, errBoom) {
		t.Fatalf("expected log.Read error in Schedules.Execute, got %v", err)
	}

	if got, err := sPlain.getAssigner().getAssignmentFrom(ctx, v, nil, nil); err != nil || got.mark == "" {
		t.Fatalf("expected plain assignment when reads is nil, got %+v, %v", got, err)
	}
	if got, err := sPlain.getAssigner().getAssignmentFrom(ctx, v, presets.OpenReads{}.Execute(), nil); err != nil || got.mark == "" {
		t.Fatalf("expected plain assignment when reads.links is nil, got %+v, %v", got, err)
	}
	c1 := ReviewCard{ID: review.CardID{Card: "c1", Template: "T"}, Deck: "decks/A.md"}
	c2 := ReviewCard{ID: review.CardID{Card: "c2", Template: "T"}, Deck: "decks/A.md"}
	if _, err := sPlain.getAssigner().getAssignmentFrom(
		ctx, v, presets.NewOpenReads(presets.Config{Links: stubLinkQueries{linksErr: errBoom}}).Execute(), []ReviewCard{c1},
	); !errors.Is(err, errBoom) {
		t.Fatalf("expected GetForDeck error in getAssignmentFrom, got %v", err)
	}
	readsCount := 0
	readerCount := stubVaultReader{
		statFn: func(_ context.Context, path string) (domain.FileStat, error) {
			readsCount++
			return domain.FileStat{Path: path, Kind: domain.KindNote, Size: 20}, nil
		},
		readFn: func(_ context.Context, _ string) ([]byte, error) {
			return []byte("---\ntype: preset\n---\n"), nil
		},
	}
	readsOnce := presets.NewOpenReads(presets.Config{
		Readers: stubVaultReaders{reader: readerCount},
		Links: stubLinkQueries{
			links: map[string][]domain.ResolvedLink{
				"decks/A.md": {{Link: domain.Link{Type: review.PresetLinkType, Target: domain.Address{Scheme: domain.SchemeNote, Value: "P.md"}}, To: "P.md"}},
			},
		},
		Now: newFakeClock(now),
	}).
		Execute()
	if _, err := sPlain.getAssigner().getAssignmentFrom(ctx, v, readsOnce, []ReviewCard{c1, c2}); err != nil {
		t.Fatal(err)
	}
	if readsCount != 1 {
		t.Fatalf("expected deck preset resolved once across two cards in same deck, got %d", readsCount)
	}

	// Test readRememberedRuns invalid JSON, invalid Due timestamp, invalid Last timestamp, mismatched file name,
	// and remember sorting by Card then Template.
	sCache := sPlain
	storeMem := &stubScheduleStore{data: make(map[domain.VaultID][]byte)}
	sCache.Cache = storeMem

	storeMem.data[v.ID] = []byte("{invalid-json")
	if _, ok := sCache.readRememberedRuns(ctx, v, nil, "m"); ok {
		t.Fatal("expected false on invalid JSON in schedule cache")
	}
	storeMem.data[v.ID] = []byte(`{"v":2,"by":"m","files":[],"templates":[{"card":"c","template":"t","due":"bad","last":"2026-06-10T00:00:00Z"}]}`)
	if _, ok := sCache.readRememberedRuns(ctx, v, nil, "m"); ok {
		t.Fatal("expected false on invalid Due timestamp in schedule cache")
	}
	storeMem.data[v.ID] = []byte(`{"v":2,"by":"m","files":[],"templates":[{"card":"c","template":"t","due":"2026-06-10T00:00:00Z","last":"bad"}]}`)
	if _, ok := sCache.readRememberedRuns(ctx, v, nil, "m"); ok {
		t.Fatal("expected false on invalid Last timestamp in schedule cache")
	}
	if read([]review.FileCache{{Name: "a", Size: 10}}, []ports.Entry{{Run: "b", Size: 10}}) {
		t.Fatal("expected read() false when file names differ")
	}

	sCache.remember(ctx, v, nil, "m", map[review.CardID]review.Schedule{
		{Card: "b", Template: "2"}: {Due: now, Last: now, Reps: 1},
		{Card: "a", Template: "2"}: {Due: now, Last: now, Reps: 1},
		{Card: "a", Template: "1"}: {Due: now, Last: now, Reps: 1},
	})
	rawRemembered := string(storeMem.data[v.ID])
	idxA1 := strings.Index(rawRemembered, `"card":"a","template":"1"`)
	idxA2 := strings.Index(rawRemembered, `"card":"a","template":"2"`)
	idxB2 := strings.Index(rawRemembered, `"card":"b","template":"2"`)
	if idxA1 < 0 || idxA2 < 0 || idxB2 < 0 || !(idxA1 < idxA2 && idxA2 < idxB2) {
		t.Fatalf("expected ReviewCards sorted by Card then Template in cache JSON: %s", rawRemembered)
	}

	// Test Session.Execute error branches (cardIDs error, reviewCards error, log error, assignment error),
	// due + new card count check when scope.IsNamed, queueCards unscheduled zero fields, and getIntervals nil checks.
	if got := getIntervals(nil, nil, c1.ID, review.Schedule{}, now); got != nil {
		t.Fatalf("expected nil from getIntervals when assign == nil, got %v", got)
	}
	if got := getIntervals(func(review.CardID) review.SchedulingPolicy {
		return review.SchedulingPolicy{By: nil}
	}, nil, c1.ID, review.Schedule{}, now); got != nil {
		t.Fatalf("expected nil from getIntervals when policy.By == nil, got %v", got)
	}
	queued := queueCards(
		cardSelection{newCards: []ReviewCard{c1}},
		map[review.CardID]review.Schedule{},
		review.ScheduleBy(review.NewFSRS()),
		review.NewDueByDay(dayLoc),
		now,
	)
	if len(queued) != 1 || queued[0].Schedule != (review.Schedule{}) || len(queued[0].Ahead) != 4 {
		t.Fatalf("expected zero Schedule and 4 intervals for new card in queueCards, got %+v", queued)
	}

	acFail := cards.NewAssignCardIDs(stubNoteQueries{pathsErr: map[domain.NoteType]error{format.TypeDeck: errBoom}}, nil, nil)
	if _, err := NewSession(acFail, ListReviewCards{}, Schedules{}, presets.OpenReads{}, dayLoc, newFakeClock(now)).Execute(ctx, v, Scope{}); !errors.Is(err, errBoom) {
		t.Fatalf("expected cardIDs error in Session.Execute, got %v", err)
	}
	rcFail := NewListReviewCards(nil, stubNoteQueries{hasErr: errBoom}, cards.NewRead(nil, nil))
	if _, err := NewSession(cards.AssignCardIDs{}, rcFail, Schedules{}, presets.OpenReads{}, dayLoc, newFakeClock(now)).Execute(ctx, v, Scope{}); !errors.Is(err, errBoom) {
		t.Fatalf("expected reviewCards error in Session.Execute, got %v", err)
	}
	rcEmptyOk := NewListReviewCards(stubVaultReaders{}, stubNoteQueries{has: true}, cards.NewRead(stubVaultReaders{}, nil))
	if _, err := NewSession(cards.AssignCardIDs{}, rcEmptyOk, sPlain, presets.OpenReads{}, dayLoc, newFakeClock(now)).Execute(ctx, v, Scope{}); !errors.Is(err, errBoom) {
		t.Fatalf("expected log.Read error in Session.Execute, got %v", err)
	}

	env := vaulttest.New(t, vaulttest.Notes{
		"Term.md": vaulttest.NewCardModel("Term", "---\ntype: card-model\nfields:\n  - Front\n---\n\n## Card\n\n### Front\n\n{{Front}}\n\n### Back\n\n{{Front}}\n"),
		"P.md":    vaulttest.NewPreset("P", "---\ntype: preset\n---\n"),
		"decks/A.md": vaulttest.NewDeck("---\ntype: deck\nlinks:\n  - to: P\n    role: ref\n    type: preset\n---\n"+
			"\n## One ^k7m2xq9fzp\n\n[[Term]]\n\n### Front\n\nhi\n", vaulttest.NewPresetLink("P", "P.md")),
	})
	rcEnv := NewListReviewCards(env.Ports.Readers, env.Queries, cards.NewRead(env.Ports.Readers, env.Queries))
	presetsFail := presets.NewOpenReads(presets.Config{
		Readers: env.Ports.Readers,
		Writers: env.Ports.Writers,
		Links:   stubLinkQueries{linksErr: errBoom},
		Notes:   env.Queries,
		Index:   indexNothing,
		Now:     newFakeClock(now),
	})
	schedEnvFail := NewSchedules(env.Ports.Logs, reviewjson.Codec{}, review.NewFSRS(), dayLoc, rcEnv, presetsFail)
	if _, err := NewSession(cards.AssignCardIDs{}, rcEnv, schedEnvFail, presetsFail, dayLoc, newFakeClock(now)).Execute(ctx, env.Vault, Scope{}); !errors.Is(err, errBoom) {
		t.Fatalf("expected assignment error in Session.Execute, got %v", err)
	}

	// Test Session.Execute with Scope{Preset: "P.md", IsNamed: true} when len(dueCards)==1 and len(newCards)==1
	// so len(dueCards)+len(newCards) != 0 while len(dueCards)-len(newCards) == 0!
	envTwo := vaulttest.New(t, vaulttest.Notes{
		"Term.md": vaulttest.NewCardModel("Term", "---\ntype: card-model\nfields:\n  - Front\n---\n\n## Card\n\n### Front\n\n{{Front}}\n\n### Back\n\n{{Front}}\n"),
		"P.md":    vaulttest.NewPreset("P", "---\ntype: preset\n---\n"),
		"decks/A.md": vaulttest.NewDeck("---\ntype: deck\nlinks:\n  - to: P\n    role: ref\n    type: preset\n---\n"+
			"\n## One ^k7m2xq9fzp\n\n[[Term]]\n\n### Front\n\none\n"+
			"\n## Two ^3f4g5h6j7k\n\n[[Term]]\n\n### Front\n\ntwo\n", vaulttest.NewPresetLink("P", "P.md")),
	})
	wTwo, err := Log{Stores: envTwo.Ports.Logs, Entropy: machineclock.Entropy{}, Format: reviewjson.Codec{}}.Open(ctx, envTwo.Vault, now.Add(-48*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewRecord(newFakeClock(now.Add(-48*time.Hour)), machineclock.Entropy{}).Answer(
		ctx, wTwo, review.CardID{Card: "k7m2xq9fzp", Template: "Card"}, review.Again, time.Second,
	); err != nil {
		t.Fatal(err)
	}
	rcTwo := NewListReviewCards(envTwo.Ports.Readers, envTwo.Queries, cards.NewRead(envTwo.Ports.Readers, envTwo.Queries))
	presetsTwo := presets.NewOpenReads(presets.Config{
		Readers: envTwo.Ports.Readers,
		Writers: envTwo.Ports.Writers,
		Links:   envTwo.Queries,
		Notes:   envTwo.Queries,
		Index:   indexNothing,
		Now:     newFakeClock(now),
		Day:     dayLoc,
	})
	schedTwo := NewSchedules(envTwo.Ports.Logs, reviewjson.Codec{}, review.NewFSRS(), dayLoc, rcTwo, presetsTwo)
	sessTwo := NewSession(cards.AssignCardIDs{}, rcTwo, schedTwo, presetsTwo, dayLoc, newFakeClock(now))
	resTwo, err := sessTwo.Execute(ctx, envTwo.Vault, Scope{Preset: "P.md", IsNamed: true})
	if err != nil || len(resTwo.Queue) != 2 {
		t.Fatalf("expected 2 cards (1 due + 1 new) for named preset session, got %+v, %v", resTwo, err)
	}
}

func indexNothing(context.Context, domain.Vault, []string) error { return nil }

func readVaultFile(t *testing.T, env vaulttest.Env, path string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(env.Vault.Path, filepath.FromSlash(path)))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func newSchedulerAt(retention float64) review.Scheduler { return review.NewFSRSAt(retention) }

func newFakeClock(start time.Time) *clocktest.Fake {
	source := new(clocktest.Fake)
	source.Set(start)
	return source
}
