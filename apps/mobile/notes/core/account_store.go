package core

import "runtime"

// GetSubscriptionsURL returns the address of the page where a person manages their subscriptions in the store of the
// phone, so the frontend names no host.
func (c *Core) GetSubscriptionsURL() string {
	return getSubscriptionsURL(runtime.GOOS)
}

func getSubscriptionsURL(goos string) string {
	if goos == "ios" {
		return "https://apps.apple.com/account/subscriptions"
	}
	return "https://play.google.com/store/account/subscriptions"
}
