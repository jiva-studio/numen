package core

import "testing"

func TestTheSubscriptionsPageIsOfTheStoreOfThePhone(t *testing.T) {
	for goos, want := range map[string]string{
		"android": "https://play.google.com/store/account/subscriptions",
		"ios":     "https://apps.apple.com/account/subscriptions",
	} {
		t.Run(goos, func(t *testing.T) {
			if got := getSubscriptionsURL(goos); got != want {
				t.Errorf("getSubscriptionsURL(%q) = %q, want %q", goos, got, want)
			}
		})
	}
}
