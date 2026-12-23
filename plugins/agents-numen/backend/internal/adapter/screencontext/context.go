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
	Kind       string `json:"kind"`
	NotePath   string `json:"notePath,omitempty"`
	FilePath   string `json:"filePath,omitempty"`
	IsPrevious bool   `json:"isPrevious,omitempty"`
}

// ReadScreenContext returns the fields of the screen its kind has as JSON, and an empty string for another kind or a
// path outside the vault.
func ReadScreenContext(toolContext map[string]string) string {
	var screen screenContext
	if json.Unmarshal([]byte(toolContext[screenContextKey]), &screen) != nil {
		return ""
	}
	path := ""
	switch screen.Kind {
	case "plex", "note":
		path, screen.FilePath = screen.NotePath, ""
	case "recording":
		path, screen.NotePath = screen.FilePath, ""
	}
	if !isScreenPath(path) {
		return ""
	}
	data, err := json.Marshal(screen)
	if err != nil {
		return ""
	}
	return string(data)
}

func isScreenPath(p string) bool {
	return p != "." && fs.ValidPath(p) && !strings.Contains(p, "\\") && !strings.ContainsFunc(p, unicode.IsControl)
}
