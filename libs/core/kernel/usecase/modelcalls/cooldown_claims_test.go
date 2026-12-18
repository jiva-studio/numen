package modelcalls_test

import (
	"testing"
	"time"

	connectiondomain "github.com/jiva-studio/numen/libs/core/kernel/domain/connection"

	"github.com/jiva-studio/numen/libs/core/kernel/usecase/modelcalls"
)

func TestANoticeIsClaimedOnceUntilTheNextCooldown(t *testing.T) {
	cooldowns := modelcalls.NewCooldowns()
	now := time.Date(2026, time.March, 2, 12, 0, 0, 0, time.UTC)
	cooldowns.Start("c1", 1, connectiondomain.FailureReasonRateLimited, 0, now)

	first := cooldowns.Claim("c1", 1, connectiondomain.FailureReasonRateLimited)
	second := cooldowns.Claim("c1", 1, connectiondomain.FailureReasonRateLimited)
	cooldowns.Start("c1", 1, connectiondomain.FailureReasonRateLimited, 0, now)
	third := cooldowns.Claim("c1", 1, connectiondomain.FailureReasonRateLimited)

	if !first || second || !third {
		t.Errorf("claims = %v, %v, %v, want true, false, true", first, second, third)
	}
}

func TestACooldownOfANewRevisionEndsTheCooldownOfTheOldOne(t *testing.T) {
	cooldowns := modelcalls.NewCooldowns()
	now := time.Date(2026, time.March, 2, 12, 0, 0, 0, time.UTC)
	cooldowns.Start("c1", 1, connectiondomain.FailureReasonRejectedKey, 0, now)
	cooldowns.Start("c2", 1, connectiondomain.FailureReasonRejectedKey, 0, now)

	cooldowns.Start("c1", 2, connectiondomain.FailureReasonRateLimited, 0, now)

	if _, isCooling := cooldowns.Get("c1", 1, now); isCooling {
		t.Error("revision 1 of c1 is still set aside after a cooldown of revision 2")
	}
	if reason, isCooling := cooldowns.Get("c1", 2, now); !isCooling || reason != connectiondomain.FailureReasonRateLimited {
		t.Errorf("revision 2 of c1 = %v, %v, want rate limited", reason, isCooling)
	}
	if _, isCooling := cooldowns.Get("c2", 1, now); !isCooling {
		t.Error("a cooldown of c1 ended the cooldown of c2")
	}
}

func TestTheWaitOfACooldownIsWhatIsLeftOfTheWaitTheServiceAskedFor(t *testing.T) {
	cooldowns := modelcalls.NewCooldowns()
	now := time.Date(2026, time.March, 2, 12, 0, 0, 0, time.UTC)
	cooldowns.Start("c1", 1, connectiondomain.FailureReasonRateLimited, 36*time.Hour, now)
	cooldowns.Start("c2", 1, connectiondomain.FailureReasonRateLimited, 0, now)

	if got := cooldowns.GetWait("c1", 1, now.Add(time.Hour)); got != 35*time.Hour {
		t.Errorf("wait of c1 = %v, want 35h", got)
	}
	if got := cooldowns.GetWait("c2", 1, now); got != 0 {
		t.Errorf("wait of c2 = %v, want none", got)
	}
	if got := cooldowns.GetWait("c3", 1, now); got != 0 {
		t.Errorf("wait of a connection never set aside = %v", got)
	}
}
