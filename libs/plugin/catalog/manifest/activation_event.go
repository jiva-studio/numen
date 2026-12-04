package manifest

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/catalog/when"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// ActivationEvent is an event that starts the plugin's backend, while its condition holds. Event is
// onIndexChanged, onFilesChanged or onFilesChanged:<mask>; When is a when condition over config, and an empty one
// always holds.
type ActivationEvent struct {
	Event string
	When  string
}

// ActivationEvents are the activation events a plugin declares.
type ActivationEvents []ActivationEvent

// errNotOverConfig refuses a condition over another variable: an activation event comes from no window and has
// no target.
var errNotOverConfig = errors.New("the condition reads a variable other than config")

// ListMatching lists the activation events that match event and, where the event carries file types
// (isFiltered), whose onFilesChanged mask takes one of types; an entry without a mask takes every type.
func (a ActivationEvents) ListMatching(event string, types []domain.FileType, isFiltered bool) []ActivationEvent {
	var matching []ActivationEvent
	for _, declared := range a {
		mask, hasMask := getFilesChangedMask(declared.Event)
		if isMatchingActivationEvent(declared.Event, event) && (!isFiltered || !hasMask || isMaskTakingFileTypes(mask, types)) {
			matching = append(matching, declared)
		}
	}
	return matching
}

// IsActivatedBy reports whether an activation event of the list matches event.
func (a ActivationEvents) IsActivatedBy(event string) bool {
	for _, declared := range a {
		if isMatchingActivationEvent(declared.Event, event) {
			return true
		}
	}
	return false
}

// IsTakingFileTypes reports whether the plugin takes a file of one of the types: it declares onFilesChanged
// without a mask, or with a mask one of the types matches, or declares no onFilesChanged event and so
// filters nothing.
func (a ActivationEvents) IsTakingFileTypes(types []domain.FileType) bool {
	if len(a.ListMatching(ActivationEventFilesChanged, types, true)) > 0 {
		return true
	}
	return !slices.ContainsFunc(a, func(declared ActivationEvent) bool {
		_, hasMask := getFilesChangedMask(declared.Event)
		return hasMask
	})
}

// ListIssues returns every rule the activation events break, one error each.
func (a ActivationEvents) ListIssues() []error {
	var issues []error
	for _, declared := range a {
		if !isValidActivationEvent(declared.Event) {
			issues = append(issues, fmt.Errorf("%w: %s", ErrInvalidActivationEvent, declared.Event))
		}
		if err := checkActivationCondition(declared.When); err != nil {
			issues = append(issues, fmt.Errorf("%w: %s: when: %w", ErrInvalidActivationEvent, declared.Event, err))
		}
	}
	return issues
}

func checkActivationCondition(text string) error {
	condition, err := when.Parse(text)
	if err != nil {
		return err
	}
	if names := condition.ListNames(); slices.ContainsFunc(names, func(name string) bool { return name != "config" }) {
		return fmt.Errorf("%w: %v", errNotOverConfig, names)
	}
	return nil
}

func isValidActivationEvent(event string) bool {
	if slices.Contains(ListPluginActivationEvents(), event) {
		return true
	}
	_, isMasked := getFilesChangedMask(event)
	return isMasked
}

func getFilesChangedMask(event string) (domain.FileType, bool) {
	text, hasPrefix := strings.CutPrefix(event, ActivationEventFilesChanged+":")
	if !hasPrefix {
		return domain.FileType{}, false
	}
	if note, ok := strings.CutPrefix(text, "note:"); ok {
		return domain.FileType{Note: domain.NoteType(note)}, manifestNoteTypePattern.MatchString(note)
	}
	mask, err := domain.ParseContentType(text)
	return domain.FileType{Content: mask}, err == nil
}

func isMaskTakingFileTypes(mask domain.FileType, types []domain.FileType) bool {
	return slices.ContainsFunc(types, func(file domain.FileType) bool {
		if mask.Note != "" {
			return mask.Note == file.Note
		}
		return mask.Content.IsMatch(file.Content)
	})
}

func isMatchingActivationEvent(declared, event string) bool {
	if !isValidActivationEvent(declared) {
		return false
	}
	if _, isMasked := getFilesChangedMask(declared); isMasked {
		declared = ActivationEventFilesChanged
	}
	vaultID, isScoped := strings.CutPrefix(event, declared+":")
	return event == declared || (isScoped && vaultID != "")
}
