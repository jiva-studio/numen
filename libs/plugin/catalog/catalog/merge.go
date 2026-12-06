package catalog

import (
	"slices"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/catalog/semver"
)

func mergeEntries(lists [][]Entry) []Entry {
	byID := map[string]Entry{}
	for _, list := range lists {
		for _, entry := range list {
			current, exists := byID[entry.ID]
			candidate := preference{isOnDisk: entry.State.IsOnDisk(), version: entry.Version}
			stored := preference{isOnDisk: current.State.IsOnDisk(), version: current.Version}
			if !exists || candidate.isAbove(stored) {
				byID[entry.ID] = entry
			}
		}
	}
	merged := make([]Entry, 0, len(byID))
	for _, entry := range byID {
		merged = append(merged, entry)
	}
	slices.SortFunc(merged, func(a, b Entry) int { return strings.Compare(a.ID, b.ID) })
	return merged
}

// preference orders two entries of one plugin: an entry on disk comes first, then the newer version.
type preference struct {
	isOnDisk bool
	version  string
}

func (p preference) isAbove(other preference) bool {
	if p.isOnDisk != other.isOnDisk {
		return p.isOnDisk
	}
	order, err := semver.Compare(p.version, other.version)
	return err == nil && order > 0
}
