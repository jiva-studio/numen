package share

import (
	"strings"
	"time"

	"github.com/jiva-studio/numen/libs/shared/identity"
)

const maxNameBytes = 120

// LinkInvitation is what the link a folder is shared by tells the person who pastes it: the one-time handshake key of
// the sharer with the address of the relay, the name of the folder, the fingerprint of the account of the sharer and
// the moment the link stops working.
type LinkInvitation struct {
	Payload     identity.LinkPayload
	Folder      string
	Fingerprint string
	ExpiresAt   time.Time
}

// CleanDeviceName returns the name a device announces, shortened to what a request shows and never empty.
func CleanDeviceName(name string) string {
	cleaned := strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < ' ' {
			return -1
		}
		return r
	}, name))
	if len(cleaned) > maxNameBytes {
		cleaned = strings.ToValidUTF8(cleaned[:maxNameBytes], "")
	}
	if cleaned == "" {
		return "Unknown device"
	}
	return cleaned
}
