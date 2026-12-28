// Package account holds the manifest and the locales of Numen Account, for a host that links the plugin in.
package account

import "embed"

// Manifest is the plugin's manifest.json.
//
//go:embed manifest.json
var Manifest []byte

// Files holds the locales folder, rooted at the folder of the plugin.
//
//go:embed locales
var Files embed.FS
