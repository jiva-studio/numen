package manifest

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/catalog/when"
)

// ErrInvalidKeybinding is an entry of contributes.keybindings a manifest declares wrongly.
var ErrInvalidKeybinding = errors.New("invalid keybinding")

// keyPattern is a chord: modifiers joined by plus signs, then one key name, such as mod+shift+p or n.
var keyPattern = regexp.MustCompile(
	`^((mod|ctrl|alt|shift|meta)\+)*([a-z0-9]|f([1-9]|1[0-2])|enter|escape|tab|space|backspace|delete|home|end|pageup|pagedown|up|down|left|right|comma|period|slash|backslash|semicolon|quote|minus|equal|backquote|bracketleft|bracketright)$`,
)

// Keybinding binds a key to a command, with values for its arguments, under a condition.
type Keybinding struct {
	Key     string
	Command string
	Values  map[string]string
	When    string
}

// Keybindings are the keys a plugin binds.
type Keybindings []Keybinding

// ListIssues returns every rule the keybindings break, one error each, besides whether the command a
// key runs exists and takes the values.
func (k Keybindings) ListIssues() []error {
	var issues []error
	type binding struct{ key, when string }
	observed := map[binding]bool{}
	for _, entry := range k {
		if !keyPattern.MatchString(entry.Key) {
			issues = append(
				issues,
				fmt.Errorf("%w: key %q is not modifiers (mod, ctrl, alt, shift, meta) and one key name joined by plus signs", ErrInvalidKeybinding, entry.Key),
			)
		}
		if _, err := when.Parse(entry.When); err != nil {
			issues = append(issues, fmt.Errorf("%w: key %q: when: %w", ErrInvalidKeybinding, entry.Key, err))
		}
		key := binding{entry.Key, strings.TrimSpace(entry.When)}
		if observed[key] {
			issues = append(issues, fmt.Errorf("%w: key %q is bound twice under the same condition", ErrInvalidKeybinding, entry.Key))
		}
		observed[key] = true
	}
	return issues
}
