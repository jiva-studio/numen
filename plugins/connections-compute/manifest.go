// Package connectionscompute holds the manifest of the plugin that connects Numen to Numen Compute, for a host
// that links the plugin in.
package connectionscompute

import _ "embed"

// Manifest is the plugin's manifest.json.
//
//go:embed manifest.json
var Manifest []byte
