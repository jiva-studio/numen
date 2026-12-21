package accountprotocol_test

import (
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	accountv1 "github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1"
)

func TestIsSameAddress_ComparesSchemeHostAndPortAfterNormalizing(t *testing.T) {
	t.Parallel()
	for _, one := range []struct {
		a, b string
		same bool
	}{
		{"https://account.numen.md", "https://account.numen.md", true},
		{"https://Account.Numen.MD", "https://account.numen.md", true},
		{"https://account.numen.md:443", "https://account.numen.md", true},
		{"https://account.numen.md/", "https://account.numen.md", true},
		{"http://127.0.0.1:8080", "http://127.0.0.1:8080/", true},
		{"http://account.numen.md", "https://account.numen.md", false},
		{"https://account.numen.md:8443", "https://account.numen.md", false},
		{"https://account.numen.md.evil.example", "https://account.numen.md", false},
		{"https://evil.example", "https://account.numen.md", false},
		{"http://127.0.0.1:8080", "http://localhost:8080", false},
		{"http://127.0.0.1:8080", "http://127.0.0.1:8081", false},
	} {
		if got := accountprotocol.IsSameAddress(one.a, one.b); got != one.same {
			t.Errorf("IsSameAddress(%q, %q) = %v, want %v", one.a, one.b, got, one.same)
		}
	}
}

func TestIsSameAddress_NeverMatchesAnAddressThatIsNotOne(t *testing.T) {
	t.Parallel()
	for _, bad := range []string{
		"",
		"account.numen.md",
		"ftp://account.numen.md",
		"https://",
		"https://user@account.numen.md",
		"://x",
		"https://account.numen.md/path",
		"https://account.numen.md?query=1",
		"https://account.numen.md#frag",
		"https:opaque",
	} {
		if accountprotocol.IsSameAddress(bad, bad) {
			t.Errorf("IsSameAddress(%q, %q) = true, want false", bad, bad)
		}
		if _, err := accountprotocol.NormalizeAddress(bad); err == nil {
			t.Errorf("NormalizeAddress(%q) accepted it", bad)
		}
	}
}

func TestNormalizeAddress_ReturnsSchemeHostAndPortInLowerCaseWithoutTheDefaultPort(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"https://Account.Numen.MD/":     "https://account.numen.md",
		"https://account.numen.md:443":  "https://account.numen.md",
		"http://127.0.0.1:8080/":        "http://127.0.0.1:8080",
		"http://account.numen.md:80":    "http://account.numen.md",
		"https://account.numen.md:8443": "https://account.numen.md:8443",
		"https://account.numen.md:80":   "https://account.numen.md:80",
		"http://account.numen.md:443":   "http://account.numen.md:443",
		"https://[fe80::1%25eth0]/":     "https://[fe80::1%25eth0]",
		"https://[fe80::1%25eth0]:8443": "https://[fe80::1%25eth0]:8443",
	} {
		got, err := accountprotocol.NormalizeAddress(in)
		if err != nil || got != want {
			t.Errorf("NormalizeAddress(%q) = %q, %v, want %q", in, got, err, want)
		}
	}
}

func clockNow() time.Time {
	return time.Date(2026, time.November, 22, 12, 0, 0, 0, time.UTC)
}

func challengeExpiringIn(audience string, in time.Duration) *accountv1.GetChallengeResponse {
	challenge := newChallenge()
	challenge.Audience = audience
	challenge.ExpiresAt = clockNow().Add(in).Unix()
	return challenge
}

func TestCheckChallenge_AcceptsTheAddressItDialedAndAnExpiryNearItsClock(t *testing.T) {
	t.Parallel()
	for _, in := range []time.Duration{60 * time.Second, 0, -120 * time.Second, 120 * time.Second} {
		if err := accountprotocol.CheckChallenge(challengeExpiringIn("https://account.numen.md", in), "https://account.numen.md:443", clockNow()); err != nil {
			t.Errorf("expiry %v from now: %v", in, err)
		}
	}
}

func TestCheckChallenge_RefusesAnAudienceThatIsNotTheAddressItDialed(t *testing.T) {
	t.Parallel()
	for _, audience := range []string{"https://evil.example", "http://account.numen.md", "https://account.numen.md:8443", ""} {
		err := accountprotocol.CheckChallenge(challengeExpiringIn(audience, 60*time.Second), "https://account.numen.md", clockNow())
		if !errors.Is(err, accountprotocol.ErrAudienceMismatch) {
			t.Errorf("audience %q: error = %v, want ErrAudienceMismatch", audience, err)
		}
	}
}

func TestCheckChallenge_RefusesAnExpiryMoreThan120SecondsFromItsClock(t *testing.T) {
	t.Parallel()
	for _, in := range []time.Duration{121 * time.Second, -121 * time.Second, 24 * time.Hour, -24 * time.Hour} {
		err := accountprotocol.CheckChallenge(challengeExpiringIn("https://account.numen.md", in), "https://account.numen.md", clockNow())
		if !errors.Is(err, accountprotocol.ErrChallengeOutOfRange) {
			t.Errorf("expiry %v from now: error = %v, want ErrChallengeOutOfRange", in, err)
		}
	}
}

func TestCheckChallenge_RefusesANonceOrIDOfTheWrongLength(t *testing.T) {
	t.Parallel()
	short := challengeExpiringIn("https://account.numen.md", 60*time.Second)
	short.Nonce = short.GetNonce()[:31]
	noID := challengeExpiringIn("https://account.numen.md", 60*time.Second)
	noID.ChallengeId = nil

	for name, challenge := range map[string]*accountv1.GetChallengeResponse{"short nonce": short, "no id": noID} {
		if err := accountprotocol.CheckChallenge(challenge, "https://account.numen.md", clockNow()); !errors.Is(err, accountprotocol.ErrMalformedChallenge) {
			t.Errorf("%s: error = %v, want ErrMalformedChallenge", name, err)
		}
	}
}
