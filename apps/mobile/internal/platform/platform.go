// Package platform holds what the operating system gives the core of the phone before it starts: the vault of the
// keys of the identity and the name of the device.
package platform

import (
	"strings"

	"github.com/jiva-studio/numen/apps/mobile/internal/keyvault"
)

// Inputs are what the platform gave the core. A nil Keys means no identity, and with it no sync.
type Inputs struct {
	Keys       keyvault.Vault
	DeviceName DeviceName
}

// DeviceName is the name the phone is listed under among the devices of the identity, such as its maker and model.
// On Android the host name is "localhost".
type DeviceName string

// GetInstanceName returns the name with no surrounding space.
func (n DeviceName) GetInstanceName() string { return strings.TrimSpace(string(n)) }
