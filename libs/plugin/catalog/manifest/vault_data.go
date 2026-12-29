package manifest

import (
	"errors"
	"fmt"
	"path"
	"strings"
)

// ErrInvalidVaultData is an entry of vault data declared wrongly.
var ErrInvalidVaultData = errors.New("invalid vault data")

// VaultData names files that are a part of a vault. Files is a mask over the names in the folder of the owner,
// with wildcards in the last element only. Title and Description are keys of the locales of the owner.
type VaultData struct {
	ID          string
	Files       string
	Title       string
	Description string
}

// VaultDataList are the entries of vault data of one owner.
type VaultDataList []VaultData

// ListIssues returns every rule the entries break, one error each.
func (l VaultDataList) ListIssues() []error {
	var issues []error
	observed := map[string]bool{}
	for _, one := range l {
		switch {
		case strings.TrimSpace(one.ID) == "" || one.ID != strings.TrimSpace(one.ID):
			issues = append(issues, newVaultDataIssue("id %q is empty or has surrounding space", one.ID))
		case observed[one.ID]:
			issues = append(issues, newVaultDataIssue("%q is declared twice", one.ID))
		}
		observed[one.ID] = true
		if strings.TrimSpace(one.Title) == "" || one.Title != strings.TrimSpace(one.Title) {
			issues = append(issues, newVaultDataIssue("%q: title %q is empty or has surrounding space", one.ID, one.Title))
		}
		if strings.TrimSpace(one.Description) == "" || one.Description != strings.TrimSpace(one.Description) {
			issues = append(issues, newVaultDataIssue("%q: description %q is empty or has surrounding space", one.ID, one.Description))
		}
		if !isVaultDataMask(one.Files) {
			issues = append(issues, newVaultDataIssue(
				"%q: files %q is not a lowercase relative mask with wildcards in the last element only", one.ID, one.Files))
		}
	}
	return issues
}

func isVaultDataMask(mask string) bool {
	if mask == "" || path.Clean(mask) != mask || path.IsAbs(mask) || mask != strings.ToLower(mask) || strings.ContainsAny(mask, `\:"<>|`) {
		return false
	}
	if _, err := path.Match(mask, ""); err != nil {
		return false
	}
	folder, _ := path.Split(mask)
	if strings.ContainsAny(folder, "*?[") {
		return false
	}
	for element := range strings.SplitSeq(mask, "/") {
		if strings.HasPrefix(element, ".") {
			return false
		}
	}
	return true
}

func newVaultDataIssue(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidVaultData, fmt.Sprintf(format, args...))
}
