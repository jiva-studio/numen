package core

import (
	"encoding/json"

	account "github.com/jiva-studio/numen/plugins/numen-account"
)

// GetLegalURL returns the address of the legal page of Numen Account with the id, "terms" or "privacy", as its manifest
// lists it, so the frontend names no host. An unknown id gives "".
func (c *Core) GetLegalURL(id string) string {
	var fields struct {
		Legal []struct {
			ID  string `json:"id"`
			URL string `json:"url"`
		} `json:"legal"`
	}
	// The manifest is linked into the binary and read by the plugin host at every start, which refuses one that is
	// not JSON.
	_ = json.Unmarshal(account.Manifest, &fields)
	for _, one := range fields.Legal {
		if one.ID == id {
			return one.URL
		}
	}
	return ""
}
