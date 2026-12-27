// Package notes holds the manifest of the Notes plugin, for a host that links the plugin in.
package notes

import _ "embed"

// Manifest is the plugin's manifest.json.
//
//go:embed manifest.json
var Manifest []byte
