package accountprotocol_test

import (
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
)

func TestCheckPaymentAddress_AcceptsOnlyThePaymentProviderAndTheFamilyOfTheServer(t *testing.T) {
	t.Parallel()
	for _, one := range []struct {
		name, server, address string
		isAccepted            bool
	}{
		{"the provider root", "https://account.numen.md", "https://paddle.com/portal/1", true},
		{"the customer portal", "https://account.numen.md", "https://customer-portal.paddle.com/cpl_1?action=overview", true},
		{"the sandbox customer portal", "https://account.numen.md", "https://sandbox-customer-portal.paddle.com/cpl_1", true},
		{"the default payment link on the server family", "https://account.numen.md", "https://numen.md/pay?_ptxn=txn_1", true},
		{"another payment provider", "https://account.numen.md", "https://checkout.creem.io/pay/1", false},
		{"the server itself", "https://account.numen.md", "https://account.numen.md/portal/1", true},
		{"a sibling of the server", "https://account.numen.md", "https://pay.numen.md/portal/1", true},
		{"a look-alike of the provider", "https://account.numen.md", "https://paddle.com.evil.example/portal/1", false},
		{"a provider suffix without a dot", "https://account.numen.md", "https://evilpaddle.com/portal/1", false},
		{"another site", "https://account.numen.md", "https://numen-pay.attacker.example/pay/1", false},
		{"plain http on the provider", "https://account.numen.md", "http://customer-portal.paddle.com/cpl_1", false},
		{"plain http on a remote host", "https://account.numen.md", "http://account.numen.md/pay/1", false},
		{"a development server sends its own page", "http://127.0.0.1:8080", "http://127.0.0.1:8080/checkout/1", true},
		{"a development server sends any https page", "http://127.0.0.1:8080", "https://pay.example/checkout/1", true},
		{"a development server sends plain http on a remote host", "http://127.0.0.1:8080", "http://pay.example/checkout/1", false},
		{"a development server sends ftp on loopback", "http://127.0.0.1:8080", "ftp://127.0.0.1:8080/checkout/1", false},
		{"a development server sends a custom scheme", "http://127.0.0.1:8080", "numen://open", false},
		{"a development server sends a script", "http://127.0.0.1:8080", "javascript:alert(1)", false},
		{"a loopback page from a remote server", "https://account.numen.md", "http://127.0.0.1:8080/checkout/1", false},
		{"a localhost https page from a remote server", "https://account.numen.md", "https://localhost/checkout/1", false},
		{"a loopback ip matching a remote server suffix", "https://sub.127.0.0.1", "https://127.0.0.1/checkout/1", false},
		{"a sibling under a two-part suffix", "https://account.example.co.uk", "https://pay.example.co.uk/portal/1", true},
		{"another site under the same two-part suffix", "https://account.example.co.uk", "https://evil.co.uk/portal/1", false},
		{"another tenant of a private suffix", "https://account.alice.github.io", "https://bob.github.io/portal/1", false},
		{"a public ip server sends its own page", "https://198.51.100.10", "https://198.51.100.10/portal/1", true},
		{"a public ip server sends another ip", "https://198.51.100.10", "https://198.51.100.11/portal/1", false},
		{"a public ip server sends a subdomain of its ip", "https://198.51.100.10", "https://sub.198.51.100.10/portal/1", false},
		{"a single-label server sends its own page", "https://intranet", "https://intranet/portal/1", true},
		{"a single-label server sends another host", "https://intranet", "https://other/portal/1", false},
		{"unparseable server address allows provider", "://bad", "https://customer-portal.paddle.com/cpl_1", true},
		{"empty server address rejects trailing-dot host", "", "https://evil.example./pay/1", false},
		{"empty server address rejects a host that keeps a terminal dot", "", "https://evil.example../pay/1", false},
		{"the server family of a server host with a terminal dot", "https://account.numen.md.", "https://numen.md/pay?_ptxn=txn_1", true},
		{"a page host with a terminal dot on the server family", "https://account.numen.md", "https://numen.md./pay?_ptxn=txn_1", true},
		{"another site from a server host with a terminal dot", "https://account.numen.md.", "https://evil.example/pay/1", false},
		{"a file", "https://account.numen.md", "file:///etc/passwd", false},
		{"no host", "https://account.numen.md", "https:///checkout", false},
		{"unparseable address", "https://account.numen.md", "://bad", false},
		{"empty", "https://account.numen.md", "", false},
	} {
		if err := accountprotocol.CheckPaymentAddress(one.server, one.address); (err == nil) != one.isAccepted {
			t.Errorf("%s: CheckPaymentAddress(%q, %q) = %v, accepted should be %v", one.name, one.server, one.address, err, one.isAccepted)
		}
	}
}

func TestCheckPaymentAddress_NamesTheHostAndNeverThePathOrQuery(t *testing.T) {
	t.Parallel()
	err := accountprotocol.CheckPaymentAddress("https://account.numen.md", "https://evil.example/pay/1?token=secret")

	if err == nil || !strings.Contains(err.Error(), "evil.example") || strings.Contains(err.Error(), "secret") {
		t.Errorf("error = %v, want the host and no query", err)
	}
}

func TestCheckPaymentAddress_ReportsReasonForMalformedAndPlainHTTP(t *testing.T) {
	t.Parallel()
	if err := accountprotocol.CheckPaymentAddress("https://account.numen.md", "https:///checkout"); err == nil || !strings.Contains(err.Error(), "not an address") {
		t.Errorf("empty host error = %v, want 'not an address'", err)
	}
	if err := accountprotocol.CheckPaymentAddress("https://account.numen.md", "http://127.0.0.1:8080/checkout/1"); err == nil || !strings.Contains(err.Error(), "not https") {
		t.Errorf("remote loopback http error = %v, want 'not https'", err)
	}
}
