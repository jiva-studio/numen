package settings

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/plugin/catalog/when"
)

type shortcut struct {
	Owner   string            `json:"owner"`
	Command string            `json:"command"`
	Key     *string           `json:"key"`
	When    string            `json:"when"`
	Values  map[string]string `json:"values"`
}

func checkKeybindings(value any) error {
	items, isList := value.([]any)
	if !isList {
		return fmt.Errorf("%w: expected a list of shortcuts", ErrWrongType)
	}
	for index, item := range items {
		if err := checkKeybinding(item); err != nil {
			return fmt.Errorf("shortcut %d: %w", index+1, err)
		}
	}
	return nil
}

func checkKeybinding(item any) error {
	raw, err := json.Marshal(item)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrWrongType, err)
	}
	var choice shortcut
	if err := json.Unmarshal(raw, &choice); err != nil {
		return fmt.Errorf("%w: %w", ErrWrongType, err)
	}
	if choice.Key == nil || !isShortcutOwner(choice.Owner) {
		return fmt.Errorf("%w: a shortcut expects an owner and a key", ErrInvalidListItem)
	}
	owner, name, found := strings.Cut(choice.Command, ":")
	if !found || !isShortcutOwner(owner) || strings.TrimSpace(name) == "" {
		return fmt.Errorf("%w: a shortcut expects a full command id", ErrInvalidListItem)
	}
	if err := checkShortcutKey(*choice.Key, choice.When); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidListItem, err)
	}
	if owner == AppOwner {
		if issues := manifest.ListAppValueIssues(choice.Command, choice.Values); len(issues) > 0 {
			return fmt.Errorf("%w: %w", ErrInvalidListItem, issues[0])
		}
	}
	return nil
}

func checkShortcutKey(key, condition string) error {
	if key == "" {
		_, err := when.Parse(condition)
		return err
	}
	issues := (manifest.Keybindings{{Key: key, When: condition}}).ListIssues()
	if len(issues) > 0 {
		return issues[0]
	}
	return nil
}

func isShortcutOwner(owner string) bool {
	return owner == AppOwner || manifest.IsValidID(owner)
}
