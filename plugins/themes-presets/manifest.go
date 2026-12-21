// Package themespresets holds the manifest and the themes of the Preset Themes plugin, for a host that links the
// plugin in.
package themespresets

import (
	"embed"
	_ "embed"
)

// Manifest is the plugin's manifest.json.
//
//go:embed manifest.json
var Manifest []byte

// Files holds the themes folder, rooted at the folder of the plugin as the manifest names its files.
//
//go:embed themes
var Files embed.FS
