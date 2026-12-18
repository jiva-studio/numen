// Package screencontext reads screen metadata from an ACP request.
package screencontext

import (
	"encoding/json"
	"io/fs"
	"strings"
	"unicode"
)

const screenContextKey = "app/screen"

type screenContext struct {
	Kind     string `json:"kind"`
	NotePath string `json:"notePath"`
}

// ReadScreenContext returns the supported fields of the current screen as JSON.
func ReadScreenContext(toolContext map[string]string) string {
	var screen screenContext
	if json.Unmarshal([]byte(toolContext[screenContextKey]), &screen) != nil ||
		screen.Kind != "plex" || !isScreenNotePath(screen.NotePath) {
		return ""
	}
	data, err := json.Marshal(screen)
	if err != nil {
		return ""
	}
	return string(data)
}

func isScreenNotePath(p string) bool {
	return p != "." && fs.ValidPath(p) && !strings.Contains(p, "\\") && !strings.ContainsFunc(p, unicode.IsControl)
}
