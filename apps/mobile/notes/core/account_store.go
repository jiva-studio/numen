package core

// GetSubscriptionsURL returns the address of the page of Google Play where a person manages their subscriptions, so the
// frontend names no host.
func (c *Core) GetSubscriptionsURL() string {
	return "https://play.google.com/store/account/subscriptions"
}
