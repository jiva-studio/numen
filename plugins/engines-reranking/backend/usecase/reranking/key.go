package reranking

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/jiva-studio/numen/plugins/engines-reranking/backend/domain/profile"
)

// getKey returns what names the loaded model of a profile: a profile whose files or limits change loads anew.
func getKey(p profile.Profile) string {
	return strings.Join([]string{p.ID, p.OnnxFile, p.Revision, joinFiles(p.SHA256), joinFiles(p.Dependencies), fmt.Sprint(p.MaxTokens)}, "\x00")
}

func joinFiles(files map[string]string) string {
	entries := make([]string, 0, len(files))
	for _, name := range slices.Sorted(maps.Keys(files)) {
		entries = append(entries, name+"="+files[name])
	}
	return strings.Join(entries, ",")
}
