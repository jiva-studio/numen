// Package enginesspeech holds the manifest and the locales of the plugin that recognizes speech on the device, for a
// host that links the plugin in.
package enginesspeech

import "embed"

// Manifest is the plugin's manifest.json.
//
//go:embed manifest.json
var Manifest []byte

// Files holds the locales and help folders, rooted at the folder of the plugin.
//
//go:embed locales help
var Files embed.FS
