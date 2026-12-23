package core_test

import (
	"testing"

	"github.com/jiva-studio/numen/apps/mobile/notes/core"
)

func TestGetSubscriptionsURLReturnsThePageOfGooglePlay(t *testing.T) {
	const want = "https://play.google.com/store/account/subscriptions"
	if got := core.NewCore().GetSubscriptionsURL(); got != want {
		t.Errorf("GetSubscriptionsURL() = %q, want %q", got, want)
	}
}
