package presets_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/markdown"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/vaulttest"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/note"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/presets"
)

func getPointingVault() vaulttest.Notes {
	return vaulttest.Notes{
		"Sanskrit.md": vaulttest.NewPreset("Sanskrit", "---\ntype: preset\ngoal: minutes_a_day\nminutes_a_day: 20\n"+
			"new_a_day: 8\nreviews_a_day: 45\nretention: 0.87\nload: {sat: 50}\n---\n\n# Sanskrit\n"),
		"Grammar.md": vaulttest.NewPage("Grammar", "---\ntype: note\n---\n\n# Grammar\n"),
		"decks/Roots.md": vaulttest.NewDeck("---\ntype: deck\nlinks:\n"+
			"  - to: Sanskrit\n    role: ref\n    type: preset\n---\n\n## Root ^k7m2xq9fzp\n", vaulttest.NewPresetLink("Sanskrit", "Sanskrit.md")),
		"decks/Mantras.md": vaulttest.NewDeck("---\ntype: deck\nlinks:\n"+
			"  - to: Grammar\n    role: ref\n    type: preset\n---\n\n## Gayatri ^zpqrstvwxy\n", vaulttest.NewPresetLink("Grammar", "Grammar.md")),
		"decks/Terms.md": vaulttest.NewDeck("---\ntype: deck\n---\n\n## Term ^3f4g5h6j7k\n"),
	}
}

func TestADeckIsScheduledByThePresetItNames(t *testing.T) {
	t.Parallel()
	s := openVault(t, getPointingVault())

	target, err := s.presets.GetForDeck.Execute(t.Context(), s.vault, "decks/Roots.md")
	if err != nil {
		t.Fatal(err)
	}
	if target.Path != "Sanskrit.md" {
		t.Errorf("read from %q", target.Path)
	}
	if len(target.Problems) != 0 {
		t.Errorf("problems = %v", target.Problems)
	}
	if target.Settings.MinutesADay != 20 || target.Settings.NewADay != 8 || target.Settings.ReviewsADay != 45 {
		t.Errorf("preset = %+v", target.Settings)
	}
}

// A deck naming no preset is scheduled by the defaults.
func TestADeckNamingNoPreset(t *testing.T) {
	t.Parallel()
	s := openVault(t, getPointingVault())

	target, err := s.presets.GetForDeck.Execute(t.Context(), s.vault, "decks/Terms.md")
	if err != nil {
		t.Fatal(err)
	}
	if target.Path != "" {
		t.Errorf("read from %q", target.Path)
	}
	if !reflect.DeepEqual(target.Settings, review.NewDefaultPreset()) {
		t.Errorf("preset = %+v", target.Settings)
	}
}

// An entry of the `links:` block with no role is ignored, so a preset named in it
// schedules nothing. The deck reports why it is on the defaults.
func TestADeckWhosePresetLinkHasNoRole(t *testing.T) {
	t.Parallel()
	notes := vaulttest.Notes{
		"Sanskrit.md": getPointingVault()["Sanskrit.md"],
	}
	roots := vaulttest.NewDeck("---\ntype: deck\nlinks:\n" +
		"  - to: Sanskrit\n    type: preset\n---\n\n## Root ^k7m2xq9fzp\n")
	roots.Problems = []string{"links: Sanskrit" + markdown.NoRole}
	notes["decks/Roots.md"] = roots
	s := openVault(t, notes)

	target, err := s.presets.GetForDeck.Execute(t.Context(), s.vault, "decks/Roots.md")
	if err != nil {
		t.Fatal(err)
	}
	if target.Path != "" {
		t.Errorf("read from %q", target.Path)
	}
	if !reflect.DeepEqual(target.Settings, review.NewDefaultPreset()) {
		t.Errorf("preset = %+v", target.Settings)
	}
	if len(target.Problems) != 1 || !strings.Contains(target.Problems[0], "no role") {
		t.Fatalf("problems = %v", target.Problems)
	}
	if !strings.Contains(target.Problems[0], "Sanskrit") {
		t.Errorf("the problem does not name the link: %q", target.Problems[0])
	}
}

// on that file.
func TestAPresetSavedWithNoIndexUpdatePassesBackItsFingerprint(t *testing.T) {
	t.Parallel()
	s := openVault(t, getPointingVault())
	busyPresets := createPresetUseCases(presets.Config{
		Readers: s.env.Ports.Readers,
		Writers: s.env.Ports.Writers,
		Links:   s.links,
		Notes:   s.notes,
		Index:   busy,
		Now:     vaulttest.NewClock(),
	})

	target, err := busyPresets.Read.Execute(t.Context(), s.vault, "Sanskrit.md")
	if err != nil {
		t.Fatal(err)
	}
	settings := target.Settings
	settings.MinutesADay = 35

	pos, err := busyPresets.Save.Execute(t.Context(), s.vault, "Sanskrit.md", settings, target.FileStat)
	if !errors.Is(err, note.ErrIndexOutdated) {
		t.Fatalf("an index update that failed came back as %v", err)
	}
	if pos.IsZero() {
		t.Fatal("the write returned no fingerprint")
	}

	settings.MinutesADay = 40
	if _, err := busyPresets.Save.Execute(t.Context(), s.vault, "Sanskrit.md", settings, pos); err != nil &&
		!errors.Is(err, note.ErrIndexOutdated) {
		t.Fatalf("the next save failed: %v", err)
	}
	if raw := read(t, s.vault, "Sanskrit.md"); !strings.Contains(raw, "minutes_a_day: 40") {
		t.Errorf("the preset on disk is now %q", raw)
	}
}

// A write that does not reach the vault does not return `note.ErrIndexOutdated`: the
// note is unchanged and the save returns an error.
func TestAPresetLeftAloneIsNotAnIndexOutdatedWrite(t *testing.T) {
	t.Parallel()
	s := openVault(t, getPointingVault())
	was := read(t, s.vault, "Sanskrit.md")

	target, err := s.presets.Read.Execute(t.Context(), s.vault, "Sanskrit.md")
	if err != nil {
		t.Fatal(err)
	}
	// A file stat no file answers to, which is the note having moved on since
	// the caller read it.
	staleFileStat := target.FileStat
	staleFileStat.Hash = domain.HashContent([]byte("moved on"))
	settings := target.Settings
	settings.MinutesADay = 35

	_, err = s.presets.Save.Execute(t.Context(), s.vault, "Sanskrit.md", settings, staleFileStat)
	if errors.Is(err, note.ErrIndexOutdated) {
		t.Errorf("a write that did not land came back as an index update: %v", err)
	}
	if err == nil {
		t.Fatal("a stale fingerprint was written over")
	}
	if now := read(t, s.vault, "Sanskrit.md"); now != was {
		t.Errorf("the preset on disk is now %q", now)
	}
}

// A deck that names no preset and has no such entry reports no problem: using the
// defaults is not an error.
func TestGetForDeck_NoPresetHasNoProblems(t *testing.T) {
	t.Parallel()
	s := openVault(t, getPointingVault())

	target, err := s.presets.GetForDeck.Execute(t.Context(), s.vault, "decks/Terms.md")
	if err != nil {
		t.Fatal(err)
	}
	if len(target.Problems) != 0 {
		t.Errorf("problems = %v", target.Problems)
	}
}

// A link to a note that is not a preset leaves the deck on the defaults and
// reports a problem on the deck.
func TestADeckNamingANoteThatIsNotAPreset(t *testing.T) {
	t.Parallel()
	s := openVault(t, getPointingVault())

	target, err := s.presets.GetForDeck.Execute(t.Context(), s.vault, "decks/Mantras.md")
	if err != nil {
		t.Fatal(err)
	}
	// The note schedules nothing, so the deck uses the defaults like the decks that
	// name no preset.
	if target.Path != "" {
		t.Errorf("read from %q", target.Path)
	}
	if !reflect.DeepEqual(target.Settings, review.NewDefaultPreset()) {
		t.Errorf("preset = %+v", target.Settings)
	}
	if len(target.Problems) != 1 || !strings.Contains(target.Problems[0], "not a preset") {
		t.Errorf("problems = %v", target.Problems)
	}
}

// A deck naming two presets is scheduled by the first and carries a problem.
func TestADeckNamingTwoPresets(t *testing.T) {
	t.Parallel()
	notes := vaulttest.Notes{
		"Sanskrit.md": vaulttest.NewPreset("Sanskrit", "---\ntype: preset\nnew_a_day: 8\n---\n\n# Sanskrit\n"),
		"Mantras.md":  vaulttest.NewPreset("Mantras", "---\ntype: preset\nnew_a_day: 3\n---\n\n# Mantras\n"),
		"decks/Roots.md": vaulttest.NewDeck("---\ntype: deck\nlinks:\n"+
			"  - to: Sanskrit\n    role: ref\n    type: preset\n"+
			"  - to: Mantras\n    role: ref\n    type: preset\n---\n\n## Root ^k7m2xq9fzp\n", vaulttest.NewPresetLink("Sanskrit", "Sanskrit.md"), vaulttest.NewPresetLink("Mantras", "Mantras.md")),
	}
	s := openVault(t, notes)

	target, err := s.presets.GetForDeck.Execute(t.Context(), s.vault, "decks/Roots.md")
	if err != nil {
		t.Fatal(err)
	}
	if target.Settings.NewADay != 8 {
		t.Errorf("new a day = %d", target.Settings.NewADay)
	}
	if len(target.Problems) != 1 || !strings.Contains(target.Problems[0], "more than one preset") {
		t.Errorf("problems = %v", target.Problems)
	}
}

func getSettledVault() vaulttest.Notes {
	return vaulttest.Notes{
		"Sanskrit.md": vaulttest.NewPreset("Sanskrit", "---\nid: 01J8F3K2M9QRSTVWXYZ012\ncolor: green\ntype: preset\n"+
			"# how long a day runs\nminutes_a_day: 20 # twenty is plenty\n"+
			"tags:\n  - study\ngoal: minutes_a_day\n---\n\n"+
			"# Sanskrit\n\nGrammar and vocabulary.\n"),
		"Grammar.md": vaulttest.NewPage("Grammar", "---\ntype: note\n---\n\n# Grammar\n"),
	}
}

func minutes() review.Preset {
	p := review.NewDefaultPreset()
	p.MinutesADay, p.NewADay, p.ReviewsADay, p.Retention = 35, 8, 45, 0.87
	return p
}

func frontmatter(t *testing.T, s vaulted, path string) map[string]any {
	t.Helper()
	raw := []byte(read(t, s.vault, path))
	if _, err := markdown.Open(raw); err != nil {
		t.Fatalf("the note cannot be opened after the write: %v\n%s", err, raw)
	}
	n := markdown.Parse(domain.FileStat{Path: path}, raw)
	if n.FrontmatterErr != "" {
		t.Fatalf("the frontmatter cannot be read after the write: %s\n%s", n.FrontmatterErr, raw)
	}
	return n.Frontmatter
}

// A write puts the settings in and leaves every other key, and the body, as
// they were.
func TestAWritePreservesWhatItDoesNotOwn(t *testing.T) {
	t.Parallel()
	s := openVault(t, getSettledVault())

	if _, err := s.presets.Save.Execute(t.Context(), s.vault, "Sanskrit.md", minutes(), domain.FileStat{}); err != nil {
		t.Fatal(err)
	}

	want := map[string]any{
		"id":    "01J8F3K2M9QRSTVWXYZ012",
		"color": "green",
		"tags":  []any{"study"},
		"type":  "preset",
		// Owned keys are written where the setting differs from what the note was read
		// as. The goal already stored is not rewritten, and a setting at the default that
		// the note never named stays unnamed.
		"goal": "minutes_a_day", "minutes_a_day": 35, "new_a_day": 8,
		"reviews_a_day": 45, "retention": 0.87,
	}
	if got := frontmatter(t, s, "Sanskrit.md"); !reflect.DeepEqual(got, want) {
		t.Errorf("frontmatter = %v,\n           want %v", got, want)
	}
	target := read(t, s.vault, "Sanskrit.md")
	if !strings.Contains(target, "# Sanskrit\n\nGrammar and vocabulary.\n") {
		t.Errorf("the body is gone from\n%s", target)
	}
	// The comments are user content and are preserved on keys the application owns
	// as on any other key.
	for _, expectedComment := range []string{
		"# how long a day runs\n", "minutes_a_day: 35 # twenty is plenty\n",
	} {
		if !strings.Contains(target, expectedComment) {
			t.Errorf("%q is gone from\n%s", expectedComment, target)
		}
	}
}

// An indented block is spliced at the position of its own keys. A key at column
// zero ends the mapping, and the user's keys below it, including the identity,
// are not read.
func TestAWriteIntoAnIndentedBlock(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Sanskrit.md": vaulttest.NewPreset("Sanskrit", "---\n  id: 01J8F3K2M9QRSTVWXYZ012\n  type: preset\n"+
			"  goal: minutes_a_day\n  minutes_a_day: 20\n  color: green\n---\n\n# Sanskrit\n"),
	})

	if _, err := s.presets.Save.Execute(t.Context(), s.vault, "Sanskrit.md", minutes(), domain.FileStat{}); err != nil {
		t.Fatal(err)
	}

	want := map[string]any{
		"id": "01J8F3K2M9QRSTVWXYZ012", "color": "green", "type": "preset",
		"goal": "minutes_a_day", "minutes_a_day": 35, "new_a_day": 8,
		"reviews_a_day": 45, "retention": 0.87,
	}
	if got := frontmatter(t, s, "Sanskrit.md"); !reflect.DeepEqual(got, want) {
		t.Errorf("frontmatter = %v,\n           want %v", got, want)
	}

	target, err := s.presets.Read.Execute(t.Context(), s.vault, "Sanskrit.md")
	if err != nil {
		t.Fatal(err)
	}
	if target.Settings.MinutesADay != 35 {
		t.Errorf("the note reads back at %d minutes a day", target.Settings.MinutesADay)
	}
}

// A note written by an editor that marks its files and ends its lines the other
// way comes out of a write written the same way.
func TestAWriteKeepsTheLineEndingsAndTheMark(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Sanskrit.md": vaulttest.NewPreset("Sanskrit", "\xef\xbb\xbf---\r\nid: 01J8F3K2M9QRSTVWXYZ012\r\ntype: preset\r\n"+
			"minutes_a_day: 20\r\n---\r\n\r\n# Sanskrit\r\n"),
	})

	if _, err := s.presets.Save.Execute(t.Context(), s.vault, "Sanskrit.md", minutes(), domain.FileStat{}); err != nil {
		t.Fatal(err)
	}

	target := read(t, s.vault, "Sanskrit.md")
	if !strings.HasPrefix(target, "\xef\xbb\xbf") {
		t.Errorf("the mark is gone from\n%q", target)
	}
	if strings.Contains(strings.ReplaceAll(target, "\r\n", ""), "\n") {
		t.Errorf("a bare newline was written into a note ending its lines the other way:\n%q", target)
	}
	if got := frontmatter(t, s, "Sanskrit.md")["minutes_a_day"]; got != 35 {
		t.Errorf("minutes_a_day = %v", got)
	}
}

// A setting outside its bounds fails and the note is left alone.
func TestASettingOutsideItsBoundsWritesNothing(t *testing.T) {
	t.Parallel()
	s := openVault(t, getSettledVault())
	was := read(t, s.vault, "Sanskrit.md")

	p := minutes()
	p.Retention = 1.5
	_, err := s.presets.Save.Execute(t.Context(), s.vault, "Sanskrit.md", p, domain.FileStat{})
	if !errors.Is(err, review.ErrOutOfBounds) {
		t.Fatalf("saving a retention of 1.5 said %v", err)
	}
	if target := read(t, s.vault, "Sanskrit.md"); target != was {
		t.Errorf("the note was written:\n%s", target)
	}
}

// A note that is not a preset fails.
func TestANoteThatIsNotAPresetIsNotSaved(t *testing.T) {
	t.Parallel()
	s := openVault(t, getSettledVault())
	was := read(t, s.vault, "Grammar.md")

	_, err := s.presets.Save.Execute(t.Context(), s.vault, "Grammar.md", minutes(), domain.FileStat{})
	if !errors.Is(err, presets.ErrNotAPreset) {
		t.Fatalf("saving into an ordinary note said %v", err)
	}
	if target := read(t, s.vault, "Grammar.md"); target != was {
		t.Errorf("the note was written:\n%s", target)
	}
}

// The load each day of the week carries goes in and is returned as it was.
func TestTheLoadReachesBackAsItWentIn(t *testing.T) {
	t.Parallel()
	s := openVault(t, getSettledVault())

	p := minutes()
	p.Load = map[time.Weekday]int{time.Saturday: 50, time.Sunday: 0}
	if _, err := s.presets.Save.Execute(t.Context(), s.vault, "Sanskrit.md", p, domain.FileStat{}); err != nil {
		t.Fatal(err)
	}

	target, err := s.presets.Read.Execute(t.Context(), s.vault, "Sanskrit.md")
	if err != nil {
		t.Fatal(err)
	}
	if len(target.Problems) != 0 {
		t.Errorf("problems = %v", target.Problems)
	}
	if !reflect.DeepEqual(target.Settings.Load, p.Load) {
		t.Errorf("load = %v", target.Settings.Load)
	}
}

// A `load` entry that the read cannot parse stays as written. The file is never
// repaired, and a save that wrote only the days it parsed would delete the rest of
// the week.
func TestASavePreservesTheLoadItCouldNotRead(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Sanskrit.md": vaulttest.NewPreset("Sanskrit", "---\nid: 01J8F3K2M9QRSTVWXYZ012\ntype: preset\ngoal: minutes_a_day\n"+
			"load:\n  sat: 50\n  fri: half\n  caturdasi: 20\n---\n\n# Sanskrit\n"),
	})

	p := minutes()
	p.Load = map[time.Weekday]int{time.Sunday: 0}
	if _, err := s.presets.Save.Execute(t.Context(), s.vault, "Sanskrit.md", p, domain.FileStat{}); err != nil {
		t.Fatal(err)
	}

	want := map[string]any{
		"fri": "half", "caturdasi": 20, "sun": 0,
	}
	if got := frontmatter(t, s, "Sanskrit.md")["load"]; !reflect.DeepEqual(got, want) {
		t.Errorf("load = %v, want %v\n%s", got, want, read(t, s.vault, "Sanskrit.md"))
	}
	if got := read(t, s.vault, "Sanskrit.md"); !strings.Contains(
		got, "load:\n  fri: half\n  caturdasi: 20\n  sun: 0\n") {
		t.Errorf("the entries moved:\n%s", got)
	}
	// The two entries that the read cannot parse are still unreadable, and they are
	// still reported as problems on the note.
	target, err := s.presets.Read.Execute(t.Context(), s.vault, "Sanskrit.md")
	if err != nil {
		t.Fatal(err)
	}
	if len(target.Problems) != 2 {
		t.Errorf("problems = %v", target.Problems)
	}
}

// A save into a note whose every `load` entry is one the read could not make
// out leaves the key at its current position.
func TestASavePreservesALoadItCouldReadNoneOf(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Sanskrit.md": vaulttest.NewPreset("Sanskrit", "---\nid: 01J8F3K2M9QRSTVWXYZ012\ntype: preset\ngoal: minutes_a_day\n"+
			"load:\n  fri: half\n---\n\n# Sanskrit\n"),
	})

	p := minutes()
	p.Load = map[time.Weekday]int{time.Sunday: 0}
	if _, err := s.presets.Save.Execute(t.Context(), s.vault, "Sanskrit.md", p, domain.FileStat{}); err != nil {
		t.Fatal(err)
	}

	want := map[string]any{"fri": "half", "sun": 0}
	if got := frontmatter(t, s, "Sanskrit.md")["load"]; !reflect.DeepEqual(got, want) {
		t.Errorf("load = %v, want %v\n%s", got, want, read(t, s.vault, "Sanskrit.md"))
	}
}

// A `load` that is not a week of days is user content, and a save leaves it
// unchanged.
func TestASavePreservesALoadThatIsNotAWeek(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Sanskrit.md": vaulttest.NewPreset("Sanskrit", "---\nid: 01J8F3K2M9QRSTVWXYZ012\ntype: preset\ngoal: minutes_a_day\n"+
			"load: every other day\n---\n\n# Sanskrit\n"),
	})

	p := minutes()
	p.Load = map[time.Weekday]int{time.Saturday: 50}
	if _, err := s.presets.Save.Execute(t.Context(), s.vault, "Sanskrit.md", p, domain.FileStat{}); err != nil {
		t.Fatal(err)
	}

	if got := frontmatter(t, s, "Sanskrit.md")["load"]; got != "every other day" {
		t.Errorf("load = %v\n%s", got, read(t, s.vault, "Sanskrit.md"))
	}
}

// A goal of a day writes the day, and it is read back as the day it was.
func TestAGoalOfADateWritesTheDay(t *testing.T) {
	t.Parallel()
	s := openVault(t, getSettledVault())

	p := minutes()
	p.Goal, p.By = review.GoalDate, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	if _, err := s.presets.Save.Execute(t.Context(), s.vault, "Sanskrit.md", p, domain.FileStat{}); err != nil {
		t.Fatal(err)
	}

	if target := read(t, s.vault, "Sanskrit.md"); !strings.Contains(target, "by_date: 2026-12-01") {
		t.Errorf("the day was not written to\n%s", target)
	}
	targetVal, err := s.presets.Read.Execute(t.Context(), s.vault, "Sanskrit.md")
	if err != nil {
		t.Fatal(err)
	}
	if targetVal.Settings.Goal != review.GoalDate || !targetVal.Settings.By.Equal(p.By) {
		t.Errorf("preset = %+v", targetVal.Settings)
	}

	// Clearing the target date writes an empty by_date scalar so the date does not linger.
	cleared := minutes()
	if _, err := s.presets.Save.Execute(t.Context(), s.vault, "Sanskrit.md", cleared, domain.FileStat{}); err != nil {
		t.Fatal(err)
	}
	afterClear, err := s.presets.Read.Execute(t.Context(), s.vault, "Sanskrit.md")
	if err != nil {
		t.Fatal(err)
	}
	if !afterClear.Settings.By.IsZero() {
		t.Errorf("cleared preset still has By = %v", afterClear.Settings.By)
	}
}

// The rule a preset does not name keeps its value through a write, so an interval
// that was set under one rule is still there after a period under the other rule.
func TestTheRuleNotNamedKeepsItsValue(t *testing.T) {
	t.Parallel()
	s := openVault(t, getSettledVault())

	p := minutes()
	p.Rule, p.Interval, p.Retention = review.RuleRetention, 45, 0.87
	if _, err := s.presets.Save.Execute(t.Context(), s.vault, "Sanskrit.md", p, domain.FileStat{}); err != nil {
		t.Fatal(err)
	}

	target := read(t, s.vault, "Sanskrit.md")
	for _, content := range []string{"learned: retention", "interval: 45", "retention: 0.87"} {
		if !strings.Contains(target, content) {
			t.Errorf("%q was not written to\n%s", content, target)
		}
	}

	back, err := s.presets.Read.Execute(t.Context(), s.vault, "Sanskrit.md")
	if err != nil {
		t.Fatal(err)
	}
	if len(back.Problems) != 0 {
		t.Errorf("problems = %v", back.Problems)
	}
	if back.Settings.Rule != review.RuleRetention || back.Settings.Interval != 45 {
		t.Errorf("preset = %+v", back.Settings)
	}
}
