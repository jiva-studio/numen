package core

import (
	"encoding/json"
	"net/url"

	account "github.com/jiva-studio/numen/plugins/numen-account"
	compute "github.com/jiva-studio/numen/plugins/numen-compute"
)

// inAppRoot is the folder of the site with the legal pages that have no header and no footer. A store lets the app link
// only to pages that do not lead to another way to pay.
const inAppRoot = "/in-app"

// GetLegalURL returns the address of a legal page under inAppRoot on the host the manifest of its plugin lists, so the
// frontend names no host: "terms" and "privacy" are the pages of Numen Account, "computePrivacy" the privacy page of
// Numen Compute, which names the AI companies. An unknown id gives "".
func (c *Core) GetLegalURL(id string) string {
	if id == "computePrivacy" {
		return getInAppURL(compute.Manifest, "privacy")
	}
	return getInAppURL(account.Manifest, id)
}

func getInAppURL(manifest []byte, id string) string {
	var fields struct {
		Legal []struct {
			ID  string `json:"id"`
			URL string `json:"url"`
		} `json:"legal"`
	}
	if err := json.Unmarshal(manifest, &fields); err != nil {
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
