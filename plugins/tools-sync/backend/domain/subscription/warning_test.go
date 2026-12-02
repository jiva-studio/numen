package subscription_test

import (
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/subscription"
)

func TestGetRestrictedDetail(t *testing.T) {
	for code, want := range map[string]string{
		"":             "Write to support@jiva.studio.",
		"abuse_review": "Reason: abuse_review. Write to support@jiva.studio and give this reason.",
	} {
		if got := subscription.GetRestrictedDetail(code); got != want {
			t.Errorf("GetRestrictedDetail(%q) = %q, want %q", code, got, want)
		}
	}
}
