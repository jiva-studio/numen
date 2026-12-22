// Package platform holds what the host gives the core of the phone before it starts: the vault of the keys of the
// identity, the name of the device, the build of the app and, on a computer, the settings file and the origin of the
// page.
package platform

import (
	"strings"

	"github.com/jiva-studio/numen/apps/mobile/notes/internal/keyvault"
)

// Inputs are what the platform gave the core. A nil Keys means no identity, and with it no sync. An empty
// SettingsFile keeps the settings in numen.json of the folder of the core, an empty PageOrigin allows only the page
// of the app, and Build names the installed build of the app, empty where the platform names none.
type Inputs struct {
	Keys         keyvault.Vault
	DeviceName   DeviceName
	SettingsFile string
	PageOrigin   string
	Build        string
}

// DeviceName is the name the phone is listed under among the devices of the identity, such as its maker and model.
// On Android the host name is "localhost".
type DeviceName string

// GetPageOrigin returns the origin the core allows: PageOrigin, or page where the platform names none.
func (in Inputs) GetPageOrigin(page string) string {
	if in.PageOrigin == "" {
		return page
	}
	return in.PageOrigin
}

// GetInstanceName returns the name with no surrounding space.
func (n DeviceName) GetInstanceName() string { return strings.TrimSpace(string(n)) }
