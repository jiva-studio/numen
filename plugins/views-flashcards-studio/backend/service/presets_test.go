package service_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/markdown"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/api"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/vaulttest"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/service"
)

// scheduling is a vault with the notes given in it, and a client asking about
// its presets the way the window does.
type scheduling struct {
	reads  api.PresetReadAPI
	writes api.PresetWriteAPI
	root   string
}

func newScheduling(t *testing.T, notes vaulttest.Notes) *scheduling {
	t.Helper()

	env := vaulttest.New(t, notes)
	backend := service.New(service.Config{GetVault: vaulttest.NewVaults(env.Host), Store: vaulttest.NewFolders(env.Host), Now: vaulttest.NewClock()})

	return &scheduling{
		reads:  backend.Handlers().PresetReads,
		writes: backend.Handlers().PresetWrites,
		root:   env.Vault.Path,
	}
}

func getPresetVault() vaulttest.Notes {
	return vaulttest.Notes{
		"Sanskrit.md": vaulttest.NewPreset("Sanskrit", "---\ntype: preset\ngoal: minutes_a_day\nminutes_a_day: 20\n"+
			"new_a_day: 8\nreviews_a_day: 45\nretention: 0.87\ncounts: shows\nload:\n  sat: 50\n  sun: 0\n"+
			"even_load: true\n---\n\n# Sanskrit\n\nGrammar and vocabulary.\n"),
		"presets/Slow.md": vaulttest.NewPreset("Slow going", "---\ntype: preset\ntitle: Slow going\n---\n\n# Slow going\n"),
		"decks/Roots.md": vaulttest.NewDeck("---\ntype: deck\nlinks:\n  - to: Sanskrit\n    role: ref\n    type: preset\n---\n\n"+
			"## Root ^k7m2xq9fzp\n", vaulttest.NewPresetLink("Sanskrit", "Sanskrit.md")),
		"decks/Terms.md": vaulttest.NewDeck("---\ntype: deck\n---\n\n## Term ^3f4g5h6j7k\n"),
	}
}

func readPreset(t *testing.T, f *scheduling, path string) *api.ReadPresetResponse {
	t.Helper()
	answer, err := f.reads.ReadPreset(t.Context(), &api.ReadPresetRequest{Path: path})
	if err != nil || answer.Error != api.ErrorCodeUnspecified {
		t.Fatalf("reading the preset answered %+v, %v", answer, err)
	}
	return answer
}

func TestListPresets_ReturnsThePathAndTheTitleOfEachPreset(t *testing.T) {
	f := newScheduling(t, getPresetVault())

	answer, err := f.reads.ListPresets(t.Context(), &api.ListPresetsRequest{})

	if err != nil || len(answer.Presets) != 2 {
		t.Fatalf("listing the presets answered %+v, %v", answer, err)
	}
	if one := answer.Presets[0]; one.Path != "Sanskrit.md" || one.Title != "Sanskrit" {
		t.Errorf("the first preset is %+v", one)
	}
	if one := answer.Presets[1]; one.Path != "presets/Slow.md" || one.Title != "Slow going" {
		t.Errorf("the second preset is %+v", one)
	}
}

func TestCreatePreset_CreatesAPresetWithTheDefaultSettings(t *testing.T) {
	f := newScheduling(t, nil)

	answer, err := f.writes.CreatePreset(t.Context(), &api.CreatePresetRequest{Title: "Prosody", Path: "presets"})

	if err != nil || answer.Error != api.ErrorCodeUnspecified || answer.Path != "presets/Prosody.md" {
		t.Fatalf("creating the preset answered %+v, %v", answer, err)
	}
	preset := readPreset(t, f, answer.Path).Preset
	if len(preset.Problems) != 0 || preset.Stops != api.StopReasonNothing {
		t.Errorf("the created preset has the problems %v and stops on %q", preset.Problems, preset.Stops)
	}
	if got := preset.Settings; got.Goal != api.GoalMinutesADay || got.MinutesADay != 20 || got.NewADay != 10 || got.ReviewsADay != 200 {
		t.Errorf("the created preset has the settings %+v", got)
	}
}

func TestWritePreset_WritesTheSettingsIntoTheFile(t *testing.T) {
	f := newScheduling(t, getPresetVault())
	read := readPreset(t, f, "Sanskrit.md")
	settings := read.Preset.Settings
	settings.Retention = 0.8

	answer, err := f.writes.WritePreset(t.Context(), &api.WritePresetRequest{
		Path: "Sanskrit.md", Settings: settings, Baseline: read.At,
	})

	if err != nil || answer.Error != api.ErrorCodeUnspecified {
		t.Fatalf("writing the preset answered %+v, %v", answer, err)
	}
	content := onDisk(t, f.root, "Sanskrit.md")
	for _, line := range []string{"retention: 0.8\n", "minutes_a_day: 20\n", "counts: shows\n"} {
		if !strings.Contains(content, line) {
			t.Errorf("the preset contains %q, want the line %q", content, line)
		}
	}
}

func TestScheduleDeck_SetsAndRemovesThePresetOfTheDeck(t *testing.T) {
	f := newScheduling(t, getPresetVault())

	placed, err := f.writes.ScheduleDeck(t.Context(), &api.ScheduleDeckRequest{Deck: "decks/Terms.md", Preset: "Sanskrit.md"})

	if err != nil || placed.Error != api.ErrorCodeUnspecified || placed.At == nil {
		t.Fatalf("scheduling the deck answered %+v, %v", placed, err)
	}
	if content := onDisk(t, f.root, "decks/Terms.md"); !strings.Contains(content, "- to: Sanskrit\n    role: ref\n    type: preset") {
		t.Errorf("the deck contains %q, want a link to the preset", content)
	}

	off, err := f.writes.ScheduleDeck(t.Context(), &api.ScheduleDeckRequest{Deck: "decks/Terms.md", Baseline: placed.At})

	if err != nil || off.Error != api.ErrorCodeUnspecified {
		t.Fatalf("taking the deck off the preset answered %+v, %v", off, err)
	}
	if content := onDisk(t, f.root, "decks/Terms.md"); strings.Contains(content, "preset") {
		t.Errorf("the deck contains %q, want no preset", content)
	}
}

func TestGetDeckPreset_ReturnsThePresetOfTheDeck(t *testing.T) {
	f := newScheduling(t, getPresetVault())

	answer, err := f.reads.GetDeckPreset(t.Context(), &api.GetDeckPresetRequest{Deck: "decks/Roots.md"})

	if err != nil || answer.Error != api.ErrorCodeUnspecified {
		t.Fatalf("reading the preset of the deck answered %+v, %v", answer, err)
	}
	if got := answer.Preset; got.Path != "Sanskrit.md" || got.Title != "Sanskrit" || got.Settings.ReviewsADay != 45 {
		t.Errorf("the deck is scheduled by %+v", got)
	}
}

func TestGetDeckPreset_ReturnsTheProblemOfALinkWithoutARole(t *testing.T) {
	notes := getPresetVault()
	roots := vaulttest.NewDeck("---\ntype: deck\nlinks:\n  - to: Sanskrit\n    type: preset\n---\n\n## Root ^k7m2xq9fzp\n")
	roots.Problems = []string{"links: Sanskrit" + markdown.NoRole}
	notes["decks/Roots.md"] = roots
	f := newScheduling(t, notes)

	answer, err := f.reads.GetDeckPreset(t.Context(), &api.GetDeckPresetRequest{Deck: "decks/Roots.md"})

	if err != nil || answer.Preset == nil || answer.Preset.Path != "" {
		t.Fatalf("reading the preset of the deck answered %+v, %v", answer, err)
	}
	if got := answer.Preset.Problems; len(got) != 1 || !strings.Contains(got[0], "no role") {
		t.Errorf("the problems are %v, want the link without a role", got)
	}
}

func TestComputeCurve_ReturnsAPointForEachValueOfTheGrid(t *testing.T) {
	f := newScheduling(t, getPresetVault())

	answer, err := f.reads.ComputeCurve(t.Context(), &api.ComputeCurveRequest{
		Path: "Sanskrit.md", Settings: readPreset(t, f, "Sanskrit.md").Preset.Settings,
	})

	if err != nil {
		t.Fatal(err)
	}
	curve := answer.Curve
	if curve.Goal != api.GoalMinutesADay || len(curve.Grid) == 0 || len(curve.At) != len(curve.Grid) {
		t.Fatalf("the curve of %q has %d values and %d points", curve.Goal, len(curve.Grid), len(curve.At))
	}
	if curve.Now.Value != 20 {
		t.Errorf("the curve starts at %v minutes, want the 20 of the preset", curve.Now.Value)
	}
	for _, point := range []*api.CurvePoint{curve.Now, curve.Suggested} {
		if point.At < 0 || int(point.At) >= len(curve.Grid) {
			t.Errorf("the point %+v is outside a grid of %d values", point, len(curve.Grid))
		}
	}
}

func TestPresetMethodsReturnTheErrorOfTheCall(t *testing.T) {
	stale := &api.FileStat{Size: 1, Mtime: 1, Hash: strings.Repeat("0", 64)}
	for _, c := range []struct {
		name string
		call func(context.Context, *scheduling, *api.Settings) (api.ErrorCode, error)
		want api.ErrorCode
		code server.ErrorCode
		text string
	}{
		{name: "writing a preset that changed since the read", want: api.ErrorCodeConflict, call: func(ctx context.Context, f *scheduling, settings *api.Settings) (api.ErrorCode, error) {
			settings.MinutesADay = 35
			answer, err := f.writes.WritePreset(ctx, &api.WritePresetRequest{Path: "Sanskrit.md", Settings: settings, Baseline: stale})
			return answer.Error, err
		}},
		{name: "scheduling a deck that changed since the read", want: api.ErrorCodeConflict, call: func(ctx context.Context, f *scheduling, _ *api.Settings) (api.ErrorCode, error) {
			answer, err := f.writes.ScheduleDeck(ctx, &api.ScheduleDeckRequest{Deck: "decks/Terms.md", Preset: "Sanskrit.md", Baseline: stale})
			return answer.Error, err
		}},
		{name: "scheduling a deck by a note that is not a preset", want: api.ErrorCodeNotAPreset, call: func(ctx context.Context, f *scheduling, _ *api.Settings) (api.ErrorCode, error) {
			answer, err := f.writes.ScheduleDeck(ctx, &api.ScheduleDeckRequest{Deck: "decks/Terms.md", Preset: "decks/Roots.md"})
			return answer.Error, err
		}},
		{name: "scheduling a deck by a path without a note", want: api.ErrorCodeNotFound, call: func(ctx context.Context, f *scheduling, _ *api.Settings) (api.ErrorCode, error) {
			answer, err := f.writes.ScheduleDeck(ctx, &api.ScheduleDeckRequest{Deck: "decks/Terms.md", Preset: "Pali.md"})
			return answer.Error, err
		}},
		{name: "writing a retention outside its bounds", code: server.CodeInvalidArgument, call: func(ctx context.Context, f *scheduling, settings *api.Settings) (api.ErrorCode, error) {
			settings.Retention = 1.5
			_, err := f.writes.WritePreset(ctx, &api.WritePresetRequest{Path: "Sanskrit.md", Settings: settings})
			return api.ErrorCodeUnspecified, err
		}},
		{name: "writing a date that is not a date", code: server.CodeInvalidArgument, text: "30 September", call: func(ctx context.Context, f *scheduling, settings *api.Settings) (api.ErrorCode, error) {
			settings.ByDate = "30 September"
			_, err := f.writes.WritePreset(ctx, &api.WritePresetRequest{Path: "Sanskrit.md", Settings: settings})
			return api.ErrorCodeUnspecified, err
		}},
		{name: "writing no unit of the budget", code: server.CodeInvalidArgument, call: func(ctx context.Context, f *scheduling, settings *api.Settings) (api.ErrorCode, error) {
			settings.Counts = api.BudgetUnitUnspecified
			_, err := f.writes.WritePreset(ctx, &api.WritePresetRequest{Path: "Sanskrit.md", Settings: settings})
			return api.ErrorCodeUnspecified, err
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			notes := getPresetVault()
			f := newScheduling(t, notes)

			got, err := c.call(t.Context(), f, readPreset(t, f, "Sanskrit.md").Preset.Settings)

			if got != c.want || codeOf(err) != c.code || !strings.Contains(fmt.Sprint(err), c.text) {
				t.Errorf("the call returned %q and %v, want %q and the code %q with the text %q", got, err, c.want, c.code, c.text)
			}
			for path, content := range notes {
				if onDisk(t, f.root, path) != content.Text {
					t.Errorf("the call changed %s", path)
				}
			}
		})
	}
}
