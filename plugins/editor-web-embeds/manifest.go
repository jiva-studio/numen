// Package editorwebembeds holds the manifest and locales of the Web Embeds plugin.
package editorwebembeds

import "embed"

// Manifest is the plugin's manifest.json.
//
//go:embed manifest.json
var Manifest []byte

// Files holds the locales folder, rooted at the folder of the plugin.
//
//go:embed locales
var Files embed.FS
