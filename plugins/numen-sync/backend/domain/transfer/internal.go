package transfer

import (
	"path"
	"slices"
	"strings"
)

const serviceFolder = ".numen/"

// IsInternal reports whether the path of the vault is in its service folder.
func IsInternal(filePath string) bool { return strings.HasPrefix(filePath, serviceFolder) }

// MaskSet is the masks of the declared entries, as paths of the vault with wildcards in the last element only.
type MaskSet []string

// IsDeclared reports whether a mask names the file. A hidden name or a name with an upper case letter is named by
// no mask, as the host has it.
func (s MaskSet) IsDeclared(filePath string) bool {
	name := path.Base(filePath)
	if !IsInternal(filePath) || path.Clean(filePath) != filePath || strings.HasPrefix(name, ".") || name != strings.ToLower(name) {
		return false
	}
	for _, mask := range s {
		if path.Dir(mask) != path.Dir(filePath) {
			continue
		}
		if isMatched, err := path.Match(path.Base(mask), name); err == nil && isMatched {
			return true
		}
	}
	return false
}

// InternalChanges are the changes of the declared files of the service folder of a vault.
type InternalChanges struct {
	Changes  []Change
	Removals []FileRecord
}

// GetNoteRecords returns the records of the files outside the service folder.
func GetNoteRecords(records []FileRecord) []FileRecord {
	return slices.DeleteFunc(slices.Clone(records), func(one FileRecord) bool { return IsInternal(one.Path) })
}

// GetInternalRecords returns the records of the files in the service folder.
func GetInternalRecords(records []FileRecord) []FileRecord {
	return slices.DeleteFunc(slices.Clone(records), func(one FileRecord) bool { return !IsInternal(one.Path) })
}

// IsHeld reports whether the set holds the mask.
func (s MaskSet) IsHeld(mask string) bool { return slices.Contains(s, mask) }
