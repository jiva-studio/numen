package manifest

import (
	"errors"
	"fmt"
	"slices"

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

// errNotOverConfig refuses a condition over another variable: an activation event comes from no window and has
// no target.
var errNotOverConfig = errors.New("the condition reads a variable other than config")

// ListActivationEvents lists the declared activation events that match event and, where the event carries file
// types (isFiltered), whose onFilesChanged mask takes one of types; an entry without a mask takes every type.
func (m Manifest) ListActivationEvents(event string, types []domain.FileType, isFiltered bool) []ActivationEvent {
	var matching []ActivationEvent
	for _, declared := range m.ActivationEvents {
		mask, hasMask := getFilesChangedMask(declared.Event)
		if isMatchingActivationEvent(declared.Event, event) && (!isFiltered || !hasMask || isMaskTakingFileTypes(mask, types)) {
			matching = append(matching, declared)
		}
	}
	return matching
}

func (m Manifest) listActivationEventIssues() []error {
	var issues []error
	for _, declared := range m.ActivationEvents {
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
