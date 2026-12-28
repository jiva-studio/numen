// Package vaulttools holds the manifest and the locales of the vault tools plugin.
package vaulttools

import "embed"

// Manifest is the plugin's manifest.json.
//
//go:embed manifest.json
var Manifest []byte

// Files holds the locales folder, rooted at the folder of the plugin.
//
//go:embed locales
var Files embed.FS
