// Package history holds the chat history manifest for a host that links the plugin in.
package history

import _ "embed"

// Manifest is the plugin's manifest.json.
//
//go:embed manifest.json
var Manifest []byte
