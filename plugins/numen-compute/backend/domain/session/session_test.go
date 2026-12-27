package session_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/session"
)

func TestASessionIsLiveWhileItLastsLongerThanTheMargin(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	one := session.Session{Token: "session-1", ExpiresAt: now.Add(2 * time.Minute)}

	if !one.IsLive(now, time.Minute) {
		t.Error("a session of two more minutes is not live with a margin of one")
	}
	if one.IsLive(now.Add(time.Minute), time.Minute) {
		t.Error("a session of one more minute is live with a margin of one")
	}
	if (session.Session{ExpiresAt: now.Add(time.Hour)}).IsLive(now, 0) {
		t.Error("a session without a token is live")
	}
}

func TestASessionPrintsWithoutItsToken(t *testing.T) {
	one := session.Session{Token: "secret-token"}

	for _, printed := range []string{fmt.Sprint(one), fmt.Sprintf("%#v", one), fmt.Sprintf("%+v", one)} {
		if printed != "[session]" {
			t.Errorf("printed %q", printed)
		}
	}
}

func TestAReachedLimitNamesItsEndOnlyWhereTheServerGaveOne(t *testing.T) {
	for want, one := range map[string]session.LimitReachedError{
		"the monthly limit is reached until 2027-01-13": {Until: time.Date(2027, time.January, 13, 21, 38, 47, 0, time.UTC)},
		"the monthly limit is reached":                  {},
	} {
		if got := one.Error(); got != want {
			t.Errorf("the limit reads %q, want %q", got, want)
		}
	}
}

func TestAnAccessPrintsWithoutItsToken(t *testing.T) {
	one := session.Access{Token: "secret-token", Addresses: session.Addresses{Server: "https://compute.example.org", SignInServer: "https://account.example.org"}}

	for _, printed := range []string{fmt.Sprint(one), fmt.Sprintf("%#v", one), fmt.Sprintf("%+v", one)} {
		if printed != "[session]" {
			t.Errorf("printed %q", printed)
		}
	}
}
