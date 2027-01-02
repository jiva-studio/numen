package manifest

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/catalog/searchfunction"

	"github.com/jiva-studio/numen/libs/plugin/catalog/when"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

var (
	// ErrInvalidContribution is a contribution a manifest declares wrongly.
	ErrInvalidContribution = errors.New("invalid contribution")

	tabKindPattern      = regexp.MustCompile(`^[a-z][a-z0-9]*([.:-][a-z0-9]+)*$`)
	iconNamePattern     = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)
	categoryNamePattern = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)
)

// TabKind is a kind of tab the plugin's frontend registers. IsNoteEditor marks the kind that edits the
// text of the note its tab opens on.
type TabKind struct {
	Kind         string
	Title        string
	Icon         string
	When         string
	Rank         domain.HandlerRank
	IsNoteEditor bool
}

// Contributes is what a plugin adds to the application, known before the frontend of the plugin is loaded.
type Contributes struct {
	TabKinds         TabKinds
	Feature          string
	Category         string
	Icon             string
	Themes           Themes
	Readers          Readers
	NoteTypes        NoteTypes
	FrameOrigins     FrameOrigins
	Commands         Commands
	Slots            SlotEntries
	SlotPoints       SlotPoints
	Handlers         Handlers
	Triggers         Triggers
	TextKinds        TextKinds
	Listeners        Listeners
	Keybindings      Keybindings
	ViewCapabilities ViewCapabilities
	DropHandlers     DropHandlers
	ConnectionTypes  ConnectionTypes
	Operations       Operations
	SearchFunctions  searchfunction.Set
	Licenses         Licenses
	Editor           Editor
	Help             HelpTopics
}

// IsValidCategory reports whether the category is empty or lowercase words joined by hyphens.
func IsValidCategory(category string) bool {
	return category == "" || categoryNamePattern.MatchString(category)
}

// DropHandler lists the data types of a drag from outside the window that the plugin's frontend takes.
type DropHandler struct {
	Types []string
}

// DropHandlers are the drop handlers a plugin declares.
type DropHandlers []DropHandler

// TextKind is the readable name of one kind of text version the plugin makes.
type TextKind struct {
	Kind  string
	Title string
}

// TextKinds are the kinds of text version a plugin names.
type TextKinds []TextKind

// GetTitle returns the name the plugin declares for the kind of text version, and false where it
// declares none.
func (t TextKinds) GetTitle(kind string) (string, bool) {
	for _, declared := range t {
		if declared.Kind == kind {
			return declared.Title, true
		}
	}
	return "", false
}

// ListIssues returns every rule the text kinds break, one error each.
func (t TextKinds) ListIssues() []error {
	var issues []error
	observed := map[string]bool{}
	for _, declared := range t {
		switch {
		case strings.TrimSpace(declared.Kind) == "":
			issues = append(issues, fmt.Errorf("%w: a text kind has no kind", ErrInvalidContribution))
		case observed[declared.Kind]:
			issues = append(issues, fmt.Errorf("%w: text kind %q is declared twice", ErrInvalidContribution, declared.Kind))
		}
		observed[declared.Kind] = true
		if strings.TrimSpace(declared.Title) == "" {
			issues = append(issues, fmt.Errorf("%w: text kind %q has no title", ErrInvalidContribution, declared.Kind))
		}
	}
	return issues
}

// TabKinds are the kinds of tab a plugin's frontend registers.
type TabKinds []TabKind

// Has reports whether the plugin registers the kind of tab.
func (t TabKinds) Has(kind string) bool {
	_, ok := t.Get(kind)
	return ok
}

// Get returns the declaration of the kind of tab, and false where the plugin registers none.
func (t TabKinds) Get(kind string) (TabKind, bool) {
	for _, declared := range t {
		if declared.Kind == kind {
			return declared, true
		}
	}
	return TabKind{}, false
}

// ListKinds returns the ids of the kinds of tab the plugin registers.
func (t TabKinds) ListKinds() []string {
	kinds := make([]string, 0, len(t))
	for _, declared := range t {
		kinds = append(kinds, declared.Kind)
	}
	return kinds
}

// ListIssues returns every rule the tab kinds break, one error each.
func (t TabKinds) ListIssues() []error {
	var issues []error
	observed := map[string]bool{}
	for _, declared := range t {
		switch {
		case !tabKindPattern.MatchString(declared.Kind):
			issues = append(issues, fmt.Errorf("%w: tab kind %q is not lowercase words", ErrInvalidContribution, declared.Kind))
		case observed[declared.Kind]:
			issues = append(issues, fmt.Errorf("%w: tab kind %q is declared twice", ErrInvalidContribution, declared.Kind))
		}
		observed[declared.Kind] = true
		if strings.TrimSpace(declared.Title) == "" {
			issues = append(issues, fmt.Errorf("%w: tab kind %q has no title", ErrInvalidContribution, declared.Kind))
		}
		if declared.Icon != "" && !iconNamePattern.MatchString(declared.Icon) {
			issues = append(
				issues,
				fmt.Errorf("%w: tab kind %q has icon %q, which is not lowercase words joined by hyphens", ErrInvalidContribution, declared.Kind, declared.Icon),
			)
		}
		if !declared.Rank.IsValid() {
			issues = append(
				issues,
				fmt.Errorf(
					"%w: tab kind %q has rank %q, expected %q or %q",
					ErrInvalidContribution,
					declared.Kind,
					declared.Rank,
					domain.RankDefault,
					domain.RankAlternate,
				),
			)
		}
		if _, err := when.Parse(declared.When); err != nil {
			issues = append(issues, fmt.Errorf("%w: tab kind %q: when: %w", ErrInvalidContribution, declared.Kind, err))
		}
	}
	return issues
}

// GetApplicationViewCapabilities returns the kinds of view the application defines. A plugin draws one for
// others to mount only when its manifest lists the kind under contributes.viewCapabilities.
func GetApplicationViewCapabilities() []string {
	return []string{"note-editor", "vault-summary", "conversation"}
}

// ViewCapabilities are the kinds of view a plugin draws for others to mount.
type ViewCapabilities []string

// ListIssues returns an error for each view capability declared twice, and for each that is neither
// a kind the application defines nor the plugin id, a dot and a name.
func (v ViewCapabilities) ListIssues(pluginID string) []error {
	var issues []error
	observed := map[string]bool{}
	for _, capability := range v {
		if observed[capability] {
			issues = append(issues, fmt.Errorf("%w: view capability %q is declared twice", ErrInvalidContribution, capability))
		}
		observed[capability] = true
		if !isViewCapabilityAllowed(pluginID, capability) {
			issues = append(
				issues,
				fmt.Errorf(
					"%w: view capability %q is neither one of %s nor named %q followed by a name",
					ErrInvalidContribution,
					capability,
					strings.Join(GetApplicationViewCapabilities(), ", "),
					pluginID+".",
				),
			)
		}
	}
	return issues
}

func isViewCapabilityAllowed(pluginID, capability string) bool {
	if slices.Contains(GetApplicationViewCapabilities(), capability) {
		return true
	}
	rest, isOwn := strings.CutPrefix(capability, pluginID+".")
	return isOwn && rest != "" && tabKindPattern.MatchString(rest)
}

// ListIssues returns every rule the drop handlers break, one error each.
func (d DropHandlers) ListIssues() []error {
	var issues []error
	observed := map[string]bool{}
	for _, handler := range d {
		if len(handler.Types) == 0 {
			issues = append(issues, fmt.Errorf("%w: a drop handler lists no types", ErrInvalidContribution))
		}
		for _, dropType := range handler.Types {
			switch {
			case strings.TrimSpace(dropType) == "" || dropType != strings.TrimSpace(dropType):
				issues = append(issues, fmt.Errorf("%w: drop type %q is empty or has surrounding space", ErrInvalidContribution, dropType))
			case observed[dropType]:
				issues = append(issues, fmt.Errorf("%w: drop type %q is declared twice", ErrInvalidContribution, dropType))
			}
			observed[dropType] = true
		}
	}
	return issues
}

// NoteType declares one type of note and how the index keeps the notes of it.
type NoteType struct {
	Type            string
	Chunks          *bool
	Headings        *[]int
	IDHeadingLevels []int
	IDPattern       string
}

// NoteTypes are the types of note a plugin gives meaning to.
type NoteTypes []NoteType

// ListIssues returns every rule the note types break, one error each.
func (n NoteTypes) ListIssues() []error {
	var issues []error
	observed := map[string]bool{}
	for _, declared := range n {
		switch {
		case !manifestNoteTypePattern.MatchString(declared.Type):
			issues = append(issues, fmt.Errorf("%w: %q", ErrInvalidNoteType, declared.Type))
		case observed[declared.Type]:
			issues = append(issues, fmt.Errorf("%w: %q is declared twice", ErrInvalidNoteType, declared.Type))
		}
		observed[declared.Type] = true
		if _, err := regexp.Compile(declared.IDPattern); err != nil {
			issues = append(issues, fmt.Errorf("%w: %q has an id pattern that is no pattern: %w", ErrInvalidNoteType, declared.Type, err))
		}
		levels := declared.IDHeadingLevels
		if declared.Headings != nil {
			levels = append(slices.Clone(*declared.Headings), levels...)
		}
		for _, level := range levels {
			if level < 1 || level > 6 {
				issues = append(issues, fmt.Errorf("%w: %q names heading level %d", ErrInvalidNoteType, declared.Type, level))
			}
		}
	}
	return issues
}

// GetProfile is how the index keeps the notes of the type.
func (t NoteType) GetProfile() domain.NoteProfile {
	profile := domain.DefaultProfile()
	if t.Chunks != nil {
		profile.HasChunks = *t.Chunks
	}
	if t.Headings != nil {
		profile.HeadingLevels = slices.Clone(*t.Headings)
		if profile.HeadingLevels == nil {
			profile.HeadingLevels = []int{}
		}
	}
	profile.IDHeadingLevels = slices.Clone(t.IDHeadingLevels)
	if t.IDPattern != "" {
		// NoteTypes.ListIssues rejects a pattern that does not compile.
		if pattern, err := regexp.Compile("^(?:" + t.IDPattern + ")$"); err == nil {
			profile.IDPattern = pattern
		}
	}
	return profile
}

// Get returns the declaration of the type of note, and false where the plugin declares none.
func (n NoteTypes) Get(noteType string) (NoteType, bool) {
	for _, declared := range n {
		if declared.Type == noteType {
			return declared, true
		}
	}
	return NoteType{}, false
}
