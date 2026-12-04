package reranking

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/jiva-studio/numen/plugins/engines-reranking/backend/domain/profile"
)

func getKey(p profile.Profile) string {
	// A profile whose files or limits change loads its model anew.
	return strings.Join([]string{p.ID, p.OnnxFile, p.Revision, joinFiles(p.SHA256), joinFiles(p.Dependencies), fmt.Sprint(p.MaxTokens)}, "\x00")
}

func joinFiles(files map[string]string) string {
	entries := make([]string, 0, len(files))
	for _, name := range slices.Sorted(maps.Keys(files)) {
		entries = append(entries, name+"="+files[name])
	}
	return strings.Join(entries, ",")
}
