// Package embeddings holds the manifest and the locales of the embeddings plugin, for a host that links the plugin in.
package embeddings

import "embed"

// Manifest is the plugin's manifest.json.
//
//go:embed manifest.json
var Manifest []byte

// Files holds the locales and help folders, rooted at the folder of the plugin.
//
//go:embed locales help
var Files embed.FS
