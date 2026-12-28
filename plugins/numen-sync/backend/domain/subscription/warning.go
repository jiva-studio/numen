package subscription

import (
	"errors"
	"strconv"
)

// WarningKey is the key of the health item that tells the subscription does not allow changes, or will not for long.
const WarningKey = "subscription-needed"

// EnableAccountTitle is the key of what the action of the warning reads. The action turns on Numen Account, which sells
// the subscription, and the window offers it only while the plugin is off.
const EnableAccountTitle = "action.enableAccount"

// RefusedKey is the key of the health item that tells the sync server refuses the writes of the account.
const RefusedKey = "writes-refused"

// ErrWritesRefused means the sync server refused the writes of the account: the changes stay on this device.
var ErrWritesRefused = errors.New("the sync server refuses the writes of the account")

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

// GetSupportText returns the key of where the person writes about an account the operator restricted to reading, and its
// params. An empty reason code is left out.
func GetSupportText(reasonCode string) (text string, params map[string]string) {
	if reasonCode == "" {
		return "health.writeToSupport", nil
	}
	return "health.writeToSupportReason", map[string]string{"reason": reasonCode}
}

// GetWarningText returns the key of what the health item says in the phase of the state, and its params. An active
// subscription has none.
func GetWarningText(state State) (text string, params map[string]string) {
	switch state.Phase {
	case PhaseActive:
		return "", nil
	case PhaseGrace:
		return "health.subscriptionGrace", map[string]string{"until": strconv.FormatInt(state.WritesEnd.UnixMilli(), 10)}
	case PhaseReadOnly, PhaseDeleted:
		return "health.subscriptionEnded", nil
	case PhaseNone:
	}
	return "health.subscriptionNeeded", nil
}
