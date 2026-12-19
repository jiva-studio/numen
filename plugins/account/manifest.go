// Package account holds the manifest of Numen Account, for a host that links the plugin in.
package account

import _ "embed"

// Manifest is the plugin's manifest.json.
//
//go:embed manifest.json
var Manifest []byte
