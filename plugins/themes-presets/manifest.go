// Package themespresets holds the files of the Preset Themes plugin, for a host that carries the plugin in its binary.
package themespresets

import "embed"

// Files holds manifest.json and the themes folder.
//
//go:embed manifest.json themes
var Files embed.FS
