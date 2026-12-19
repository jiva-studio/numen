package accountprotocol_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
)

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
	} {
		got, err := accountprotocol.NormalizeAddress(in)
		if err != nil || got != want {
			t.Errorf("NormalizeAddress(%q) = %q, %v, want %q", in, got, err, want)
		}
	}
}
