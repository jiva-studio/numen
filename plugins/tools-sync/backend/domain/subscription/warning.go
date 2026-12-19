package subscription

import "errors"

// WarningKey is the key of the health item that tells the subscription does not allow changes, or will not for long.
const WarningKey = "subscription-needed"

// AccountPluginID is the plugin that sells the subscription, Numen Account. The warning offers to turn it on, and the
// window offers that only while it is off.
const AccountPluginID = "md.numen.account"

// EnableAccountTitle is what the action of the warning reads.
const EnableAccountTitle = "Enable Numen Account"

// RefusedKey is the key of the health item that tells the sync server refuses the writes of the account.
const RefusedKey = "writes-refused"

// ErrWritesRefused means the sync server refused the writes of the account: the changes stay on this device.
var ErrWritesRefused = errors.New("the sync server refuses the writes of the account")

// GetRefusedText is what the person reads when the sync server refuses the writes of the account for the reason.
func GetRefusedText(reason string) string {
	return "Your changes cannot be sent: " + reason + ". They stay on this device."
}

// GetRestrictedText is what the person reads when the operator restricted the account to reading: the reason code and where to write. An empty code is left out.
func GetRestrictedText(reasonCode string) string {
	return "Sync is read-only for this account: writing is limited. " + GetRestrictedDetail(reasonCode)
}

// GetRestrictedDetail is where the person writes about an account the operator restricted to reading, with the reason code. An empty code is left out.
func GetRestrictedDetail(reasonCode string) string {
	if reasonCode == "" {
		return "Write to support@numen.md."
	}
	return "Reason: " + reasonCode + ". Write to support@numen.md and give this reason."
}

const (
	needsText  = "Sync needs a subscription"
	stayText   = "Subscription ended: changes stay on this device"
	graceHead  = "Subscription ended: changes are sent until "
	dateLayout = "2 Jan 2006"
)

// GetWarningText is what the health item says in the phase of the state. An active subscription has none.
func GetWarningText(state State) string {
	switch state.Phase {
	case PhaseActive:
		return ""
	case PhaseGrace:
		return graceHead + state.WritesEnd.Format(dateLayout)
	case PhaseReadOnly, PhaseDeleted:
		return stayText
	case PhaseNone:
	}
	return needsText
}
