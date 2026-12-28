// Package enginesspeech holds the manifest of the plugin that recognizes speech on the device, for a host that links
// the plugin in.
package enginesspeech

import _ "embed"

// Manifest is the plugin's manifest.json.
//
//go:embed manifest.json
var Manifest []byte
