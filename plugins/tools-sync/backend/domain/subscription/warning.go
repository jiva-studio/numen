package subscription

// WarningKey is the key of the health item that tells the subscription does not allow changes, or will not for long.
const WarningKey = "subscription-needed"

// GetRestrictedText is what the person reads when the operator restricted the account to reading: the reason code and where to write. An empty code is left out.
func GetRestrictedText(reasonCode string) string {
	const head = "Sync is read-only for this account: writing is limited."
	if reasonCode == "" {
		return head + " Write to support@jiva.studio."
	}
	return head + " Reason: " + reasonCode + ". Write to support@jiva.studio and give this reason."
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
