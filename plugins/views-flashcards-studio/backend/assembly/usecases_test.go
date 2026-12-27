package assembly_test

import (
	"context"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/assembly"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
	machineclock "github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/adapter/clock"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/adapter/reviewjson"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/vaulttest"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/ports"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/cards"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/flashcards"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/presets"
)

func getWordsVault() vaulttest.Notes {
	return vaulttest.Notes{
		"Term.md": vaulttest.NewCardModel("Term", "---\ntype: card-model\nfields:\n  - Word\n  - Meaning\n---\n"+
			"\n## Say it\n\n### Front\n\n{{Word}}\n\n### Back\n\n{{Meaning}}\n"),
		"decks/Words.md": vaulttest.NewDeck("---\ntype: deck\n---\n" +
			"\n## Leaf mold ^3f4g5h6j7k\n\n[[Term]]\n\n### Word\n\nLeaf mold\n" +
			"\n### Meaning\n\nCompost made of fallen leaves alone\n"),
	}
}

// assignedAlready is the card id assigner of a vault whose cards all carry a card id.
type assignedAlready struct{}

func (assignedAlready) Execute(context.Context, domain.Vault) (ports.AssignedCardIDs, error) {
	return ports.AssignedCardIDs{Unwritten: nil}, nil
}

// keptStore wraps a store of schedules or counts so that a test compares it by address.
type keptStore struct {
	inner ports.ScheduleStore
}

func (s *keptStore) Read(ctx context.Context, id domain.VaultID) ([]byte, error) {
	return s.inner.Read(ctx, id)
}

func (s *keptStore) Write(ctx context.Context, id domain.VaultID, content []byte) error {
	return s.inner.Write(ctx, id, content)
}

// recordingAlgorithm is a scheduling algorithm that keeps the retention targets it was asked for.
type recordingAlgorithm struct {
	retentions []float64
}

func (a *recordingAlgorithm) GetName() string { return "recording" }

func (a *recordingAlgorithm) CreateScheduler(retention float64) review.Scheduler {
	a.retentions = append(a.retentions, retention)
	return review.NewFSRSAt(retention)
}

func newConfig(env vaulttest.Env, now ports.Clock, day review.Day) assembly.Config {
	return assembly.Config{
		Readers:           env.Ports.Readers,
		Notes:             env.Queries,
		Cards:             cards.NewRead(env.Ports.Readers, env.Queries),
		NewCardIDAssigner: func(assembly.IndexUpdate) ports.CardIDAssigner { return assignedAlready{} },
		Index:             nil,
		Logs:              env.Ports.Logs,
		Schedules:         &keptStore{inner: env.Ports.GetScheduleStore("schedules")},
		DayCounts:         &keptStore{inner: env.Ports.GetScheduleStore("days")},
		Report:            nil,
		Day:               day,
		Now:               now,
		Entropy:           machineclock.Entropy{},
		Runs:              flashcards.NewRunRegistry(),
		Cores:             4,
		Scheduler:         nil,
	}
}

func newPresetReads(env vaulttest.Env, now ports.Clock) assembly.NewPresets[struct{}] {
	return func(index assembly.IndexUpdate, day review.Day) (struct{}, flashcards.OpenPresetReads) {
		return struct{}{}, presets.NewOpenReads(presets.Config{
			Readers: env.Ports.Readers, Writers: env.Ports.Writers, Links: env.Queries, Notes: env.Queries,
			Problems: env.Queries, Index: index, Now: now, Day: day,
		})
	}
}

// The use cases are built over what the config names: the workers, the stores the schedules and the
// counts are kept in, and the scheduling algorithm each card is placed by.
func TestTheUseCasesAreBuiltOverTheConfig(t *testing.T) {
	env := vaulttest.New(t, getWordsVault())
	now := vaulttest.NewClock()
	cfg := newConfig(env, now, review.Day{Starts: 3 * time.Hour, In: time.UTC})
	algorithm := &recordingAlgorithm{retentions: nil}
	cfg.Scheduler = algorithm

	reviews, schedules, counts := assembly.NewUseCases(cfg, reviewjson.Codec{}, reviewjson.Codec{}, newPresetReads(env, now))

	if reviews.ReviewCards.Cores != 4 || schedules.Curves.Cores != 4 {
		t.Errorf("the review cards and the curves run on %d and %d workers, want 4", reviews.ReviewCards.Cores, schedules.Curves.Cores)
	}
	if schedules.Schedules.Cache != cfg.Schedules || counts.Counted.Cache != cfg.DayCounts {
		t.Error("the schedules or the counts are not kept in the stores the config names")
	}
	if schedules.Schedules.GetScheduler == nil || schedules.Curves.GetScheduler == nil {
		t.Error("the schedules or the curves do not place a card by the algorithm the config names")
	}
	if len(algorithm.retentions) == 0 {
		t.Error("the algorithm the config names was never asked for a scheduler")
	}
}

// The cards due are counted in the review day the config names: an answer given an hour before
// midnight is part of today when a day of review begins at three, and of yesterday when it begins at
// midnight.
func TestTheCardsDueStandInTheReviewDayTheConfigNames(t *testing.T) {
	for name, c := range map[string]struct {
		starts   time.Duration
		answered int
	}{
		"a day that begins at three":    {starts: 3 * time.Hour, answered: 1},
		"a day that begins at midnight": {starts: 0, answered: 0},
	} {
		t.Run(name, func(t *testing.T) {
			env := vaulttest.New(t, getWordsVault())
			now := vaulttest.NewClock()
			now.Set(time.Date(2026, time.March, 1, 23, 0, 0, 0, time.UTC))
			cfg := newConfig(env, now, review.Day{Starts: c.starts, In: time.UTC})
			reviews, _, counts := assembly.NewUseCases(cfg, reviewjson.Codec{}, reviewjson.Codec{}, newPresetReads(env, now))

			started, err := reviews.Start.Execute(t.Context(), env.Vault, flashcards.Scope{Deck: "", Preset: "", IsNamed: false})
			if err != nil || len(started.Session.Queue) != 1 {
				t.Fatalf("the session holds %d cards and %v", len(started.Session.Queue), err)
			}
			if _, err := cfg.Runs.RecordAnswer(t.Context(), reviews.Record, flashcards.AnswerRequest{
				Vault: env.Vault.ID, Run: started.Run, Card: started.Session.Queue[0].ID, Rating: review.Good, Duration: 5 * time.Second,
			}); err != nil {
				t.Fatal(err)
			}

			now.Set(time.Date(2026, time.March, 2, 2, 0, 0, 0, time.UTC))
			due, err := counts.CardsDue.Execute(t.Context(), env.Vault)
			if err != nil || len(due.Decks) != 1 {
				t.Fatalf("the count holds %d decks and %v", len(due.Decks), err)
			}
			if due.Decks[0].Answered != c.answered {
				t.Errorf("%d answers count today, want %d", due.Decks[0].Answered, c.answered)
			}
		})
	}
}

// A new day start builds the use cases again for that day, and the use cases already handed out keep
// the day they were built for.
func TestANewDayStartBuildsTheUseCasesAgain(t *testing.T) {
	env := vaulttest.New(t, getWordsVault())
	now := vaulttest.NewClock()
	current := assembly.NewCurrent(newConfig(env, now, review.Day{Starts: 0, In: time.Local}), reviewjson.Codec{}, reviewjson.Codec{}, newPresetReads(env, now))
	before := current.Get()

	current.SetDayStart(4 * time.Hour)

	if got := current.Get().Day.Starts; got != 4*time.Hour {
		t.Errorf("the use cases in force begin a day %v past midnight, want 4h", got)
	}
	if before.Day.Starts != 0 {
		t.Errorf("the use cases handed out before begin a day %v past midnight, want 0", before.Day.Starts)
	}
}
