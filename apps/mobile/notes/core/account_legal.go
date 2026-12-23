package core

import (
	"encoding/json"
	"net/url"

	account "github.com/jiva-studio/numen/plugins/numen-account"
)

// inAppRoot is the folder of the site with the legal pages that have no header and no footer. A store lets the app link
// only to pages that do not lead to another way to pay.
const inAppRoot = "/in-app"

// GetLegalURL returns the address of the legal page of Numen Account with the id, "terms" or "privacy", under inAppRoot
// on the host its manifest lists, so the frontend names no host. An unknown id gives "".
func (c *Core) GetLegalURL(id string) string {
	var fields struct {
		Legal []struct {
			ID  string `json:"id"`
			URL string `json:"url"`
		} `json:"legal"`
	}
	if err := json.Unmarshal(account.Manifest, &fields); err != nil {
		return ""
	}
	for _, one := range fields.Legal {
		if one.ID == id {
			page, err := url.Parse(one.URL)
			if err != nil {
				return ""
			}
			page.Path = inAppRoot + page.Path + "/"
			return page.String()
		}
	}
	return ""
}
