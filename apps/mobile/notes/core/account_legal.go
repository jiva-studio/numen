package core

import (
	"encoding/json"

	account "github.com/jiva-studio/numen/plugins/numen-account"
)

// TermsURL returns the address of the terms of Numen Account, as its manifest lists them, so the frontend names no
// host.
func (c *Core) TermsURL() string {
	return readAccountLegalURL("terms")
}

// PrivacyURL returns the address of the privacy policy of Numen Account, as its manifest lists it, so the frontend
// names no host.
func (c *Core) PrivacyURL() string {
	return readAccountLegalURL("privacy")
}

func readAccountLegalURL(id string) string {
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
