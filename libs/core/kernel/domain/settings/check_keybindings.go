package settings

import (
	"fmt"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/plugin/catalog/when"
)

func checkKeybindings(key string, value any) error {
	if key != "shortcuts.bindings" {
		return ErrUndeclared
	}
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
	choice, isObject := item.(map[string]any)
	if !isObject {
		return fmt.Errorf("%w: a shortcut expects an object", ErrWrongType)
	}
	owner, isOwner := choice["owner"].(string)
	key, isText := choice["key"].(string)
	if !isOwner || !isText || !isShortcutOwner(owner) {
		return fmt.Errorf("%w: a shortcut expects an owner and a key", ErrInvalidListItem)
	}
	command, isCommand := choice["command"].(string)
	provider, name, found := strings.Cut(command, ":")
	if !isCommand || !found || !isShortcutOwner(provider) || strings.TrimSpace(name) == "" {
		return fmt.Errorf("%w: a shortcut expects a full command id", ErrInvalidListItem)
	}
	condition, isText := choice["when"].(string)
	if !isText && choice["when"] != nil {
		return ErrExpectedString
	}
	if err := checkShortcutKey(key, condition); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidListItem, err)
	}
	return checkShortcutValues(command, choice["values"])
}

func checkShortcutValues(command string, value any) error {
	if value == nil {
		return nil
	}
	fields, isObject := value.(map[string]any)
	if !isObject {
		return fmt.Errorf("%w: shortcut values expect an object", ErrWrongType)
	}
	values := make(map[string]string, len(fields))
	for name, field := range fields {
		text, isText := field.(string)
		if !isText {
			return ErrExpectedString
		}
		values[name] = text
	}
	if strings.HasPrefix(command, AppOwner+":") {
		issues := manifest.ListAppValueIssues(command, values)
		if len(issues) > 0 {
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
