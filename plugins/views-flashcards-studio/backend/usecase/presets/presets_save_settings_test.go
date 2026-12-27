package presets_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/projection"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/vaulttest"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/flashcards"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/note"
)

// A preset written before the rule existed names no rule and no interval, so it is read with
// the default rule and its cards are counted against the default threshold. A review card
// postponed by less than the default interval is not learned.
func TestAPresetSavedBeforeTheRuleCountsByTheDefault(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Old.md": vaulttest.NewPreset("Old", "---\ntype: preset\ngoal: retention\nminutes_a_day: 10\n"+
			"new_a_day: 12\nreviews_a_day: 5\nretention: 0.8\nbacklog: 68\n"+
			"even_load: true\n---\n\n# Steady\n"),
	})

	read, err := s.presets.Read.Execute(t.Context(), s.vault, "Old.md")
	if err != nil {
		t.Fatal(err)
	}
	if len(read.Problems) != 0 {
		t.Fatalf("problems = %v", read.Problems)
	}
	p := read.Settings
	if p.Rule != review.RuleInterval || p.Interval != review.NewDefaultPreset().Interval {
		t.Errorf("a file naming no rule was read as %q at %d days", p.Rule, p.Interval)
	}

	// Two review cards first seen yesterday, one put off by sixteen days and one
	// by twenty-one.
	now := time.Date(2026, 8, 31, 9, 0, 0, 0, time.Local)
	last := now.AddDate(0, 0, -1)
	pos := map[review.CardID]review.Schedule{
		{Card: "near", Template: "Recognize"}: {
			Last: last, Due: last.AddDate(0, 0, 16), Reps: 1, Stability: 16,
		},
		{Card: "far", Template: "Recognize"}: {
			Last: last, Due: last.AddDate(0, 0, 21), Reps: 1, Stability: 21,
		},
	}
	if p.IsLearned(pos[review.CardID{Card: "near", Template: "Recognize"}], now) {
		t.Error("a review card sixteen days off is learned at an interval of twenty-one")
	}

	// And the counts the window draws off the projection say the same.
	by := flashcards.NewProjectionScheduler(review.NewFSRSAt(p.Retention), getToday())
	run := projection.Simulation{
		By: by, Rules: by, Day: getToday(),
		Cost: flashcards.ConvertCostToProjection(review.GetDefaultCost()), Days: 1,
	}
	ran, err := run.Run(t.Context(), now, flashcards.ConvertPresetToSettings(p), flashcards.ConvertSchedulesToCards(pos), 0)
	if err != nil {
		t.Fatal(err)
	}
	if ran.Learned != 1 {
		t.Errorf("%d of the two review cards stand learned, want the one sent away for 21 days",
			ran.Learned)
	}
	if ran.Through[0] >= 1 {
		t.Errorf("the day leaves the material %v learned, and one of the two is not", ran.Through[0])
	}
}

// A note over the size bound that a read rejects is rejected by a save too, and
// nothing is written.
func TestPresetsSave_ErrorsOnNoteOverBound(t *testing.T) {
	t.Parallel()
	body := "# Sanskrit\n\n" + strings.Repeat("Grammar and vocabulary. ", note.MaxBytes/20)
	s := openVault(t, vaulttest.Notes{
		"Sanskrit.md": vaulttest.NewPreset("Sanskrit", "---\nid: 01J8F3K2M9QRSTVWXYZ012\ntype: preset\n"+
			"goal: minutes_a_day\nminutes_a_day: 20\n---\n\n"+body),
	})
	was := read(t, s.vault, "Sanskrit.md")

	_, err := s.presets.Save.Execute(t.Context(), s.vault, "Sanskrit.md", minutes(), domain.FileStat{})
	if !errors.Is(err, note.ErrTooLarge) {
		t.Fatalf("saving into a note of %d bytes said %v", len(was), err)
	}
	if target := read(t, s.vault, "Sanskrit.md"); target != was {
		t.Error("the note was written")
	}
}

// A save keeps a setting that the read could not parse as written. The read
// reports it as a problem and uses the default in its place; the file is never
// repaired, and a save that wrote the default would store a value the user never
// chose.
func TestASavePreservesTheSettingsItCouldNotRead(t *testing.T) {
	t.Parallel()
	for _, wrong := range []string{
		"even_load: no",
		"retention: ninety per cent",
		"retention: 90",
		"new_a_day: 12.5",
		"new_a_day: -5",
		"interval: 0",
		"interval: \"21\"",
		"backlog: 50%",
		"goal: Minutes a day",
		"learned: by days",
		"counts: every showing",
		"by_date: sometime",
		"reviews_a_day: many",
	} {
		t.Run(wrong, func(t *testing.T) {
			s := openVault(t, vaulttest.Notes{
				"Sanskrit.md": vaulttest.NewPreset("Sanskrit", "---\nid: 01J8F3K2M9QRSTVWXYZ012\ntype: preset\n"+
					"minutes_a_day: 20\n"+wrong+"\n---\n\n# Sanskrit\n"),
			})

			// Only the minutes control was changed.
			target, err := s.presets.Read.Execute(t.Context(), s.vault, "Sanskrit.md")
			if err != nil {
				t.Fatal(err)
			}
			settings := target.Settings
			settings.MinutesADay = 35
			if _, err := s.presets.Save.Execute(
				t.Context(), s.vault, "Sanskrit.md", settings, domain.FileStat{}); err != nil {
				t.Fatal(err)
			}

			got := read(t, s.vault, "Sanskrit.md")
			if !strings.Contains(got, wrong+"\n") {
				t.Errorf("%q was written over in\n%s", wrong, got)
			}
			if !strings.Contains(got, "minutes_a_day: 35\n") {
				t.Errorf("the minutes the person moved were not written to\n%s", got)
			}
		})
	}
}

// A setting that the read could not parse and the user has since changed is
// written.
func TestASaveWritesTheSettingThePersonMoved(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Sanskrit.md": vaulttest.NewPreset("Sanskrit", "---\nid: 01J8F3K2M9QRSTVWXYZ012\ntype: preset\n"+
			"even_load: no\n---\n\n# Sanskrit\n"),
	})

	target, err := s.presets.Read.Execute(t.Context(), s.vault, "Sanskrit.md")
	if err != nil {
		t.Fatal(err)
	}
	settings := target.Settings
	settings.IsEvenLoad = false
	if _, err := s.presets.Save.Execute(
		t.Context(), s.vault, "Sanskrit.md", settings, domain.FileStat{}); err != nil {
		t.Fatal(err)
	}

	if got := read(t, s.vault, "Sanskrit.md"); !strings.Contains(got, "even_load: false\n") {
		t.Errorf("the setting the person moved was not written to\n%s", got)
	}
}

// A save that changes nothing leaves the file currently, comments and all.
func TestASaveOfWhatTheNoteAlreadyReturnsWritesNothing(t *testing.T) {
	t.Parallel()
	notes := getSettledVault()
	notes["Sanskrit.md"] = vaulttest.NewPreset("Sanskrit", strings.Replace(
		notes["Sanskrit.md"].Text,
		"goal: minutes_a_day\n",
		"goal: minutes_a_day\nload:\n  sat: 50 # weekend\n",
		1,
	))
	s := openVault(t, notes)
	was := read(t, s.vault, "Sanskrit.md")

	target, err := s.presets.Read.Execute(t.Context(), s.vault, "Sanskrit.md")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.presets.Save.Execute(
		t.Context(), s.vault, "Sanskrit.md", target.Settings, domain.FileStat{}); err != nil {
		t.Fatal(err)
	}

	if got := read(t, s.vault, "Sanskrit.md"); got != was {
		t.Errorf("the note was rewritten\n was %q\n got %q", was, got)
	}
}

// A day the block already names carries its new share in the place it was
// written in, and is written once.
func TestADayTheBlockNamesIsRewrittenWhereItExists(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Sanskrit.md": vaulttest.NewPreset("Sanskrit", "---\nid: 01J8F3K2M9QRSTVWXYZ012\ntype: preset\ngoal: minutes_a_day\n"+
			"load:\n  wed: 50\n  mon: 80\n---\n\n# Sanskrit\n"),
	})

	p := minutes()
	p.Load = map[time.Weekday]int{time.Wednesday: 30, time.Monday: 80}
	if _, err := s.presets.Save.Execute(t.Context(), s.vault, "Sanskrit.md", p, domain.FileStat{}); err != nil {
		t.Fatal(err)
	}

	if got := read(t, s.vault, "Sanskrit.md"); !strings.Contains(
		got, "load:\n  wed: 30\n  mon: 80\n") {
		t.Errorf("the load was rewritten as:\n%s", got)
	}

	target, err := s.presets.Read.Execute(t.Context(), s.vault, "Sanskrit.md")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(target.Settings.Load, p.Load) {
		t.Errorf("load = %v, want %v", target.Settings.Load, p.Load)
	}
}

// A day named twice, under names that differ only in how they are written, is
// one day to the read. The share goes into the entry the read takes, and the
// save does not report a value the next read will not find.
func TestADayNamedTwiceIsSavedWhereTheReadConsumesIt(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Sanskrit.md": vaulttest.NewPreset("Sanskrit", "---\nid: 01J8F3K2M9QRSTVWXYZ012\ntype: preset\ngoal: minutes_a_day\n"+
			"load:\n  Mon: 100\n  mon: 50\n---\n\n# Sanskrit\n"),
	})

	p := minutes()
	p.Load = map[time.Weekday]int{time.Monday: 80}
	if _, err := s.presets.Save.Execute(t.Context(), s.vault, "Sanskrit.md", p, domain.FileStat{}); err != nil {
		t.Fatal(err)
	}

	target, err := s.presets.Read.Execute(t.Context(), s.vault, "Sanskrit.md")
	if err != nil {
		t.Fatal(err)
	}
	if got := target.Settings.Load[time.Monday]; got != 80 {
		t.Errorf("monday came back at %d, and the save put it at 80\n%s",
			got, read(t, s.vault, "Sanskrit.md"))
	}
}

// A save with settings that a preset cannot hold returns an error and leaves the note as
// written. The refused values are one that is not allowed for goal, learned or counts, and a
// goal day that does not exist.
func TestSettingsAPresetMayNotHoldAreRefused(t *testing.T) {
	t.Parallel()
	for _, one := range []struct {
		what   string
		of     func(review.Preset) review.Preset
		reason string
	}{{
		what:   "a goal the application does not know",
		of:     func(p review.Preset) review.Preset { p.Goal = ""; return p },
		reason: "goal",
	}, {
		what:   "a rule the application does not know",
		of:     func(p review.Preset) review.Preset { p.Rule = ""; return p },
		reason: "learned",
	}, {
		what:   "a goal of a date naming no day",
		of:     func(p review.Preset) review.Preset { p.Goal, p.By = review.GoalDate, time.Time{}; return p },
		reason: "day",
	}, {
		what: "a share of a day outside its bounds",
		of: func(p review.Preset) review.Preset {
			p.Load = map[time.Weekday]int{time.Saturday: 140}
			return p
		},
		reason: "the load of sat",
	}} {
		t.Run(one.what, func(t *testing.T) {
			s := openVault(t, getSettledVault())
			was := read(t, s.vault, "Sanskrit.md")

			_, err := s.presets.Save.Execute(t.Context(), s.vault, "Sanskrit.md", one.of(minutes()), domain.FileStat{})
			if !errors.Is(err, review.ErrOutOfBounds) {
				t.Fatalf("saving %s said %v", one.what, err)
			}
			if !strings.Contains(err.Error(), one.reason) {
				t.Errorf("the rejection of %s says %q, and names nothing of %q", one.what, err, one.reason)
			}
			if target := read(t, s.vault, "Sanskrit.md"); target != was {
				t.Errorf("the note was written:\n%s", target)
			}
		})
	}
}
