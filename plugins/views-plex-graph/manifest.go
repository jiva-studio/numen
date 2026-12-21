// Package plexgraph holds the manifest of the Plex graph plugin, for a host that links the plugin in.
package plexgraph

import _ "embed"

// Manifest is the plugin's manifest.json.
//
//go:embed manifest.json
var Manifest []byte
