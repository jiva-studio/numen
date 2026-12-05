package presets_test

import (
	"context"
	"errors"
	"io/fs"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/markdown"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/format"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/vaulttest"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/ports"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/note"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/presets"
)

func getChoosingVault() map[string]string {
	return map[string]string{
		"Sanskrit.md": "---\ntype: preset\ngoal: minutes_a_day\nminutes_a_day: 20\n---\n\n# Sanskrit\n",
		"presets/Slow.md": "---\ntype: preset\ntitle: Slow going\ngoal: retention\n" +
			"retention: 0.8\n---\n\n# Slow going\n",
		"Grammar.md": "---\ntype: note\n---\n\n# Grammar\n",
		"decks/Roots.md": "---\ntype: deck\nlinks:\n" +
			"  - to: Sanskrit\n    role: ref\n    type: preset\n---\n\n## Root ^k7m2xq9fzp\n",
		"decks/Terms.md": "---\ntype: deck\n---\n\n## Term ^3f4g5h6j7k\n",
		"decks/Verses.md": "---\ntype: deck\nlinks:\n" +
			"  - to: Grammar\n    role: ref\n    type: preset\n---\n\n## Verse ^zpqrstvwxy\n",
	}
}

// Every preset the vault holds is listed, by path and by what it is called.
func TestThePresetsOfAVaultAreListed(t *testing.T) {
	t.Parallel()
	s := openVault(t, getChoosingVault())

	target, err := s.presets.List.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if len(target) != 2 {
		t.Fatalf("listed %+v", target)
	}
	if target[0].Path != "Sanskrit.md" || target[0].Title != "Sanskrit" {
		t.Errorf("the first is %+v", target[0])
	}
	if target[1].Path != "presets/Slow.md" || target[1].Title != "Slow going" {
		t.Errorf("the second is %+v", target[1])
	}
}

// A vault holding no preset lists none. Every deck in it is scheduled by the
// defaults, which are no note.
func TestAVaultOfNoPresetsListsNone(t *testing.T) {
	t.Parallel()
	s := openVault(t, getVault())

	target, err := s.presets.List.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if len(target) != 0 {
		t.Errorf("listed %+v", target)
	}
}

// A build that cannot query which notes are presets reports that. A vault with no
// presets returns an empty list, and only that result is a fact about the vault.
func TestPresetsList_ErrorsWithoutPresetIndex(t *testing.T) {
	t.Parallel()
	s := openVault(t, getChoosingVault())

	blind := createPresetUseCases(presets.Config{
		Readers: s.env.Ports.Readers,
		Writers: s.env.Ports.Writers,
		Links:   s.links,
		Index:   s.scan,
		Now:     vaulttest.NewClock(),
	})

	if _, err := blind.List.Execute(t.Context(), s.vault); !errors.Is(err, presets.ErrNoPresets) {
		t.Errorf("listing the presets of a vault it cannot reach answered %v", err)
	}
}

// A deck that named no preset names one, and is scheduled by it afterwards.
func TestADeckIsInsertOnAPreset(t *testing.T) {
	t.Parallel()
	s := openVault(t, getChoosingVault())

	if _, err := s.presets.Point.Execute(
		t.Context(), s.vault, "decks/Terms.md", "Sanskrit.md", domain.FileStat{}); err != nil {
		t.Fatal(err)
	}

	got := read(t, s.vault, "decks/Terms.md")
	if !strings.Contains(got, "to: Sanskrit\n") || !strings.Contains(got, "type: preset\n") {
		t.Errorf("the deck does not name the preset:\n%s", got)
	}
	if !strings.Contains(got, "## Term ^3f4g5h6j7k\n") {
		t.Errorf("the card was not left alone:\n%s", got)
	}

	target, err := s.presets.GetForDeck.Execute(t.Context(), s.vault, "decks/Terms.md")
	if err != nil {
		t.Fatal(err)
	}
	if target.Path != "Sanskrit.md" || target.Settings.MinutesADay != 20 {
		t.Errorf("the deck is scheduled by %q at %+v", target.Path, target.Settings)
	}
}

// A deck already on a preset is put on another, and names one preset
// afterwards.
func TestADeckIsMovedFromOnePresetToAnother(t *testing.T) {
	t.Parallel()
	s := openVault(t, getChoosingVault())

	if _, err := s.presets.Point.Execute(
		t.Context(), s.vault, "decks/Roots.md", "presets/Slow.md", domain.FileStat{}); err != nil {
		t.Fatal(err)
	}

	got := read(t, s.vault, "decks/Roots.md")
	if strings.Contains(got, "to: Sanskrit") {
		t.Errorf("the deck still names the preset it was moved off:\n%s", got)
	}
	if strings.Count(got, "type: preset") != 1 {
		t.Errorf("the deck names more than one preset:\n%s", got)
	}

	target, err := s.presets.GetForDeck.Execute(t.Context(), s.vault, "decks/Roots.md")
	if err != nil {
		t.Fatal(err)
	}
	if target.Path != "presets/Slow.md" {
		t.Errorf("the deck is scheduled by %q", target.Path)
	}
	if len(target.Problems) != 0 {
		t.Errorf("problems = %v", target.Problems)
	}
}

// A deck is taken off its preset, and is scheduled by the defaults again. The
// `links:` block goes with the entry it held.
func TestADeckIsTakenOffItsPreset(t *testing.T) {
	t.Parallel()
	s := openVault(t, getChoosingVault())

	if _, err := s.presets.Point.Execute(
		t.Context(), s.vault, "decks/Roots.md", "", domain.FileStat{}); err != nil {
		t.Fatal(err)
	}

	got := read(t, s.vault, "decks/Roots.md")
	if strings.Contains(got, "links:") || strings.Contains(got, "preset") {
		t.Errorf("the deck still names a preset:\n%s", got)
	}

	target, err := s.presets.GetForDeck.Execute(t.Context(), s.vault, "decks/Roots.md")
	if err != nil {
		t.Fatal(err)
	}
	if target.Path != "" {
		t.Errorf("the deck is scheduled by %q", target.Path)
	}
}

// Everything the deck's frontmatter holds beside the one entry comes out of the
// write as the bytes it went in as.
func TestPointingADeckPreservesTheRestOfTheFrontmatter(t *testing.T) {
	t.Parallel()
	s := openVault(t, map[string]string{
		"Sanskrit.md": getChoosingVault()["Sanskrit.md"],
		"decks/Roots.md": "---\nid: 01J8F3K2M9QRSTVWXYZ012\ntype: deck\n" +
			"tags: [grammar, roots]\n# the ones I keep coming back to\n" +
			"links:\n  - to: Grammar\n    role: parent\n    note: where these come from\n" +
			"---\n\n## Root ^k7m2xq9fzp\n",
	})

	if _, err := s.presets.Point.Execute(
		t.Context(), s.vault, "decks/Roots.md", "Sanskrit.md", domain.FileStat{}); err != nil {
		t.Fatal(err)
	}

	got := read(t, s.vault, "decks/Roots.md")
	for _, fragment := range []string{
		"id: 01J8F3K2M9QRSTVWXYZ012\n", "tags: [grammar, roots]\n",
		"# the ones I keep coming back to\n",
		"  - to: Grammar\n    role: parent\n    note: where these come from\n",
	} {
		if !strings.Contains(got, fragment) {
			t.Errorf("%q was written over in\n%s", fragment, got)
		}
	}
	if !strings.Contains(got, "type: preset\n") {
		t.Errorf("the preset was not written to\n%s", got)
	}
}

// The content of the entry is kept on it when the deck is moved to another
// preset.
func TestMovingADeckKeepsWhatThePersonWroteOnTheEntry(t *testing.T) {
	t.Parallel()
	s := openVault(t, map[string]string{
		"Sanskrit.md":     getChoosingVault()["Sanskrit.md"],
		"presets/Slow.md": getChoosingVault()["presets/Slow.md"],
		"decks/Roots.md": "---\ntype: deck\nlinks:\n  - to: Sanskrit\n    role: ref\n" +
			"    type: preset\n    note: twenty minutes is as much as I have\n---\n\n## Root ^k7m2xq9fzp\n",
	})

	if _, err := s.presets.Point.Execute(
		t.Context(), s.vault, "decks/Roots.md", "presets/Slow.md", domain.FileStat{}); err != nil {
		t.Fatal(err)
	}

	got := read(t, s.vault, "decks/Roots.md")
	if !strings.Contains(got, "note: twenty minutes is as much as I have") {
		t.Errorf("the person's words are gone from\n%s", got)
	}
	if !strings.Contains(got, "to: Slow") {
		t.Errorf("the deck does not name the preset it was moved to:\n%s", got)
	}
}

// A note that is not a preset schedules nothing, so a deck is not pointed at
// one and the file is left currently.
func TestADeckIsNotPointedAtANoteThatIsNotAPreset(t *testing.T) {
	t.Parallel()
	s := openVault(t, getChoosingVault())
	was := read(t, s.vault, "decks/Terms.md")

	_, err := s.presets.Point.Execute(t.Context(), s.vault, "decks/Terms.md", "Grammar.md", domain.FileStat{})
	if !errors.Is(err, presets.ErrNotAPreset) {
		t.Fatalf("err = %v", err)
	}
	if got := read(t, s.vault, "decks/Terms.md"); got != was {
		t.Errorf("the deck was written\n was %q\n got %q", was, got)
	}
}

func TestADeckIsNotPointedAtANoteThatIsNotThere(t *testing.T) {
	t.Parallel()
	s := openVault(t, getChoosingVault())
	was := read(t, s.vault, "decks/Terms.md")

	_, err := s.presets.Point.Execute(t.Context(), s.vault, "decks/Terms.md", "Pali.md", domain.FileStat{})
	if !errors.Is(err, note.ErrNoNote) {
		t.Fatalf("err = %v", err)
	}
	if got := read(t, s.vault, "decks/Terms.md"); got != was {
		t.Errorf("the deck was written\n was %q\n got %q", was, got)
	}
}

// A deck that was edited after the caller read it is not changed.
func TestADeckThatChangedSinceItWasReadIsNotPointed(t *testing.T) {
	t.Parallel()
	s := openVault(t, getChoosingVault())

	pos, err := s.presets.Point.Execute(
		t.Context(), s.vault, "decks/Terms.md", "Sanskrit.md", domain.FileStat{})
	if err != nil {
		t.Fatal(err)
	}
	was := read(t, s.vault, "decks/Terms.md")

	staleFileStat := pos
	staleFileStat.Hash = domain.HashContent([]byte("moved on"))
	_, err = s.presets.Point.Execute(t.Context(), s.vault, "decks/Terms.md", "presets/Slow.md", staleFileStat)
	if !errors.Is(err, ports.ErrStale) {
		t.Fatalf("err = %v", err)
	}
	if got := read(t, s.vault, "decks/Terms.md"); got != was {
		t.Errorf("the deck was written\n was %q\n got %q", was, got)
	}
}

func TestTheFingerprintAPointAnswersWithIsPresentedAgain(t *testing.T) {
	t.Parallel()
	s := openVault(t, getChoosingVault())

	pos, err := s.presets.Point.Execute(
		t.Context(), s.vault, "decks/Terms.md", "Sanskrit.md", domain.FileStat{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.presets.Point.Execute(
		t.Context(), s.vault, "decks/Terms.md", "presets/Slow.md", pos); err != nil {
		t.Fatal(err)
	}

	target, err := s.presets.GetForDeck.Execute(t.Context(), s.vault, "decks/Terms.md")
	if err != nil {
		t.Fatal(err)
	}
	if target.Path != "presets/Slow.md" {
		t.Errorf("the deck is scheduled by %q", target.Path)
	}
}

// The whole frontmatter is returned as it went in but for the one entry: the
// identity, the keys the application does not own, the comments beside them,
// the block's own indentation and the order of the entries.
func TestPointingADeckWritesOneEntryAndNothingElse(t *testing.T) {
	t.Parallel()
	deck := "---\n" +
		"id: 01J8F3K2M9QRSTVWXYZ012\n" +
		"type: deck\n" +
		"# the ones I keep coming back to\n" +
		"tags: [grammar, roots]   # mine\n" +
		"links:\n" +
		"    - to: Grammar\n" +
		"      role: parent\n" +
		"    - to: Sanskrit\n" +
		"      role: ref\n" +
		"      type: preset\n" +
		"    - to: Verses\n" +
		"      role: jump\n" +
		"---\n\n## Root ^k7m2xq9fzp\n"
	for name, one := range map[string]struct{ preset, want string }{
		"moved to another preset": {"presets/Slow.md", "    - to: Slow\n      role: ref\n      type: preset\n"},
		"taken off its preset":    {"", ""},
	} {
		t.Run(name, func(t *testing.T) {
			s := openVault(t, map[string]string{
				"Sanskrit.md":     getChoosingVault()["Sanskrit.md"],
				"presets/Slow.md": getChoosingVault()["presets/Slow.md"],
				"decks/Roots.md":  deck,
			})

			if _, err := s.presets.Point.Execute(
				t.Context(), s.vault, "decks/Roots.md", one.preset, domain.FileStat{}); err != nil {
				t.Fatal(err)
			}

			want := strings.Replace(deck,
				"    - to: Sanskrit\n      role: ref\n      type: preset\n", one.want, 1)
			if got := read(t, s.vault, "decks/Roots.md"); got != want {
				t.Errorf("the deck was written\n want %q\n  got %q", want, got)
			}
		})
	}
}

// A `links:` block left with nothing in it is taken out with the entry, and the
// note is read back as the deck it is.
func TestABlockLeftEmptyIsTakenOutWithTheEntry(t *testing.T) {
	t.Parallel()
	s := openVault(t, getChoosingVault())

	if _, err := s.presets.Point.Execute(
		t.Context(), s.vault, "decks/Roots.md", "", domain.FileStat{}); err != nil {
		t.Fatal(err)
	}

	got := read(t, s.vault, "decks/Roots.md")
	if strings.Contains(got, "links:") {
		t.Errorf("the block was left standing with nothing in it:\n%s", got)
	}
	if _, err := markdown.Open([]byte(got)); err != nil {
		t.Fatalf("the note cannot be read back: %v\n%s", err, got)
	}
	n := markdown.Parse(domain.FileStat{Path: "decks/Roots.md"}, []byte(got))
	if n.Type != format.TypeDeck {
		t.Errorf("the note reads as a %s", n.Type)
	}
}

// A block holding other entries keeps them when the preset entry is removed.
func TestTakingADeckOffItsPresetKeepsItsOtherLinks(t *testing.T) {
	t.Parallel()
	s := openVault(t, map[string]string{
		"Sanskrit.md": getChoosingVault()["Sanskrit.md"],
		"Grammar.md":  getChoosingVault()["Grammar.md"],
		"decks/Roots.md": "---\ntype: deck\nlinks:\n  - to: Grammar\n    role: parent\n" +
			"  - to: Sanskrit\n    role: ref\n    type: preset\n---\n\n## Root ^k7m2xq9fzp\n",
	})

	if _, err := s.presets.Point.Execute(
		t.Context(), s.vault, "decks/Roots.md", "", domain.FileStat{}); err != nil {
		t.Fatal(err)
	}

	got := read(t, s.vault, "decks/Roots.md")
	if !strings.Contains(got, "  - to: Grammar\n    role: parent\n") {
		t.Errorf("the other link went with it:\n%s", got)
	}
	if strings.Contains(got, "type: preset") {
		t.Errorf("the deck still names a preset:\n%s", got)
	}
}

// A deck that already names two presets is a problem against it. Choosing one
// leaves it naming one, which is what settles the problem.
func TestADeckNamingTwoPresetsIsLeftNamingOne(t *testing.T) {
	t.Parallel()
	s := openVault(t, map[string]string{
		"Sanskrit.md":     getChoosingVault()["Sanskrit.md"],
		"presets/Slow.md": getChoosingVault()["presets/Slow.md"],
		"decks/Roots.md": "---\ntype: deck\nlinks:\n  - to: Sanskrit\n    role: ref\n    type: preset\n" +
			"  - to: Slow\n    role: ref\n    type: preset\n---\n\n## Root ^k7m2xq9fzp\n",
	})

	if _, err := s.presets.Point.Execute(
		t.Context(), s.vault, "decks/Roots.md", "presets/Slow.md", domain.FileStat{}); err != nil {
		t.Fatal(err)
	}

	if got := read(t, s.vault, "decks/Roots.md"); strings.Count(got, "type: preset") != 1 {
		t.Errorf("the deck still names more than one preset:\n%s", got)
	}
	target, err := s.presets.GetForDeck.Execute(t.Context(), s.vault, "decks/Roots.md")
	if err != nil {
		t.Fatal(err)
	}
	if target.Path != "presets/Slow.md" || len(target.Problems) != 0 {
		t.Errorf("the deck is scheduled by %q with %v", target.Path, target.Problems)
	}
}

// The entry a choice writes is a link the index resolves, so what points at a
// preset is answered by asking for its backlinks. A deck that named its preset
// by identifier is answered the same way after it is moved.
func TestPresetsPoint_BacklinksResolveAfterChoice(t *testing.T) {
	t.Parallel()
	s := openVault(t, map[string]string{
		"Sanskrit.md":     "---\nid: 01M02ACGM0FYMSXNDP29C90JNR\ntype: preset\ngoal: minutes_a_day\n---\n\n# Sanskrit\n",
		"presets/Slow.md": getChoosingVault()["presets/Slow.md"],
		"decks/Terms.md":  getChoosingVault()["decks/Terms.md"],
		"decks/Roots.md": "---\ntype: deck\nlinks:\n  - to: \"note://01M02ACGM0FYMSXNDP29C90JNR\"\n" +
			"    role: ref\n    type: preset\n---\n\n## Root ^k7m2xq9fzp\n",
	})

	if _, err := s.presets.Point.Execute(
		t.Context(), s.vault, "decks/Terms.md", "Sanskrit.md", domain.FileStat{}); err != nil {
		t.Fatal(err)
	}
	if got := getPointingDecks(t, s, "Sanskrit.md"); !slices.Equal(got, []string{"decks/Roots.md", "decks/Terms.md"}) {
		t.Errorf("what points at the preset is %v", got)
	}

	// The deck that named it by identifier is moved, and the entry is written
	// in the form a link is written in.
	if _, err := s.presets.Point.Execute(
		t.Context(), s.vault, "decks/Roots.md", "presets/Slow.md", domain.FileStat{}); err != nil {
		t.Fatal(err)
	}
	if got := getPointingDecks(t, s, "Sanskrit.md"); !slices.Equal(got, []string{"decks/Terms.md"}) {
		t.Errorf("what points at the preset is %v", got)
	}
	if got := getPointingDecks(t, s, "presets/Slow.md"); !slices.Equal(got, []string{"decks/Roots.md"}) {
		t.Errorf("what points at the other preset is %v", got)
	}
}

func getPointingDecks(t *testing.T, s vaulted, path string) []string {
	t.Helper()
	found, err := s.links.ListBacklinks(t.Context(), s.vault.ID, path)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, one := range found {
		if one.Type == review.PresetLinkType {
			out = append(out, one.From)
		}
	}
	slices.Sort(out)
	return out
}

type statNotExistReadErr struct{ ports.VaultReader }

func (statNotExistReadErr) StatFile(_ context.Context, _ string) (domain.FileStat, error) {
	return domain.FileStat{}, fs.ErrNotExist
}

func (statNotExistReadErr) Read(_ context.Context, _ string) ([]byte, error) {
	return nil, errors.New("read failed")
}

type statNotExistReaders struct{}

func (statNotExistReaders) Open(domain.Vault) (ports.VaultReader, error) {
	return statNotExistReadErr{}, nil
}

func TestPresetsReadsCachingNilDependenciesAndMissingSave(t *testing.T) {
	t.Parallel()
	s := openVault(t, getPointingVault())

	// Reads.GetForDeck and Reads.GetPreset cache results across calls within a run.
	reads := presets.NewOpenReads(presets.Config{
		Readers:  s.env.Ports.Readers,
		Links:    s.links,
		Problems: s.notes,
		Now:      vaulttest.NewClock(),
	}).Execute()
	firstDeck, err := reads.GetForDeck(t.Context(), s.vault, "decks/Roots.md")
	if err != nil || firstDeck.Path != "Sanskrit.md" {
		t.Fatalf("first GetForDeck = %+v, %v", firstDeck, err)
	}
	firstPreset, err := reads.GetPreset(t.Context(), s.vault, "Sanskrit.md")
	if err != nil || firstPreset.Settings.MinutesADay != 20 {
		t.Fatalf("first GetPreset = %+v, %v", firstPreset, err)
	}
	if _, err := s.presets.Save.Execute(t.Context(), s.vault, "Sanskrit.md", minutes(), domain.FileStat{}); err != nil {
		t.Fatal(err)
	}
	cachedDeck, err := reads.GetForDeck(t.Context(), s.vault, "decks/Roots.md")
	if err != nil || cachedDeck.Settings.MinutesADay != 20 {
		t.Fatalf("second GetForDeck = %+v, %v, want cached 20", cachedDeck, err)
	}
	cachedPreset, err := reads.GetPreset(t.Context(), s.vault, "Sanskrit.md")
	if err != nil || cachedPreset.Settings.MinutesADay != 20 {
		t.Fatalf("second GetPreset = %+v, %v, want cached 20", cachedPreset, err)
	}

	// Nil Links returns default preset; nil Problems returns no roleless problems.
	noLinks := presets.NewGetForDeck(presets.Config{
		Readers: s.env.Ports.Readers,
		Now:     vaulttest.NewClock(),
	})
	def, err := noLinks.Execute(t.Context(), s.vault, "decks/Roots.md")
	if err != nil || def.Path != "" || !reflect.DeepEqual(def.Settings, review.NewDefaultPreset()) {
		t.Fatalf("noLinks GetForDeck = %+v, %v", def, err)
	}
	noProblems := presets.NewGetForDeck(presets.Config{
		Readers: s.env.Ports.Readers,
		Links:   s.links,
		Now:     vaulttest.NewClock(),
	})
	terms, err := noProblems.Execute(t.Context(), s.vault, "decks/Terms.md")
	if err != nil || len(terms.Problems) != 0 {
		t.Fatalf("noProblems GetForDeck = %+v, %v", terms, err)
	}

	// Read.Execute propagates a Read error when StatFile reported ErrNotExist.
	brokenRead := presets.NewRead(presets.Config{
		Readers: statNotExistReaders{},
		Now:     vaulttest.NewClock(),
	})
	if _, err := brokenRead.Execute(t.Context(), s.vault, "Ghost.md"); err == nil {
		t.Fatal("expected error when StatFile returns ErrNotExist and Read fails")
	}

	// Save on a missing preset fails at StatFile ("look at ...").
	_, err = s.presets.Save.Execute(t.Context(), s.vault, "Missing.md", minutes(), domain.FileStat{})
	if !errors.Is(err, note.ErrNoNote) || !strings.Contains(err.Error(), "look at Missing.md") {
		t.Fatalf("Save missing = %v, want 'look at Missing.md' wrapping ErrNoNote", err)
	}
}
