package manifest

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// ErrInvalidSettingGroup is a setting group declared wrongly, or a setting that names a group the
// manifest does not declare.
var ErrInvalidSettingGroup = errors.New("invalid setting group")

// SettingGroup is an island of the settings page: the settings that name its id are drawn under its
// title. A setting that names no group is drawn in a card without a heading above the islands.
type SettingGroup struct {
	ID    string
	Title string
}

// SettingGroups are the islands of the settings page a plugin declares.
type SettingGroups []SettingGroup

// Has reports whether a group of the id is declared.
func (s SettingGroups) Has(id string) bool {
	return slices.ContainsFunc(s, func(group SettingGroup) bool { return group.ID == id })
}

// ListIssues returns every rule the groups break, one error each.
func (s SettingGroups) ListIssues() []error {
	var issues []error
	declared := map[string]bool{}
	for _, group := range s {
		switch {
		case strings.TrimSpace(group.ID) == "":
			issues = append(issues, fmt.Errorf("%w: a group has no id", ErrInvalidSettingGroup))
		case group.ID != strings.TrimSpace(group.ID):
			issues = append(issues, fmt.Errorf("%w: id %q has surrounding space", ErrInvalidSettingGroup, group.ID))
		case declared[group.ID]:
			issues = append(issues, fmt.Errorf("%w: %q is declared twice", ErrInvalidSettingGroup, group.ID))
		}
		declared[group.ID] = true
		if strings.TrimSpace(group.Title) == "" {
			issues = append(issues, fmt.Errorf("%w: %q has no title", ErrInvalidSettingGroup, group.ID))
		}
	}
	return issues
}
