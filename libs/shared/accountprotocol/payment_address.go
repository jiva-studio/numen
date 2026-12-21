package accountprotocol

import (
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"strings"

	"golang.org/x/net/publicsuffix"

	"github.com/jiva-studio/numen/libs/shared/netaddr"
)

// PaymentProviderDomain is the domain of the payment provider; its customer portal is served from a subdomain of it,
// customer-portal.paddle.com or sandbox-customer-portal.paddle.com. The checkout opens on the default payment link,
// which is on the family of the account server.
const PaymentProviderDomain = "paddle.com"

var errPaymentAddress = errors.New("the account server sent a payment address that Numen does not open")

// CheckPaymentAddress returns nil for an address a browser may open to pay: https on the payment provider, or on
// the family of the account server, which is the registrable domain of its host under the public suffix list. A server
// on a loopback host is a development server: it may send any https address and an http address on a loopback host.
// No other server may send a loopback address. The error names the host and never the path or query.
func CheckPaymentAddress(serverAddress, address string) error {
	parsed, err := url.Parse(address)
	if err != nil || parsed.Hostname() == "" {
		return fmt.Errorf("%w: it is not an address", errPaymentAddress)
	}
	host := strings.TrimSuffix(strings.ToLower(parsed.Hostname()), ".")
	serverHost := getServerHost(serverAddress)
	isDevelopment := netaddr.IsLoopbackHost(serverHost)
	isLoopback := netaddr.IsLoopbackHost(host)
	if parsed.Scheme != schemeHTTPS && !(parsed.Scheme == schemeHTTP && isLoopback && isDevelopment) {
		return fmt.Errorf("%w: %q is not https", errPaymentAddress, parsed.Scheme)
	}
	if isDevelopment || (!isLoopback && isPaymentHost(serverHost, host)) {
		return nil
	}
	return fmt.Errorf("%w: the host %q", errPaymentAddress, host)
}

func getServerHost(serverAddress string) string {
	server, err := url.Parse(serverAddress)
	if err != nil {
		return ""
	}
	return strings.TrimSuffix(strings.ToLower(server.Hostname()), ".")
}

func isPaymentHost(serverHost, host string) bool {
	if isInDomain(host, PaymentProviderDomain) {
		return true
	}
	if serverHost == "" {
		return false
	}
	if _, err := netip.ParseAddr(serverHost); err == nil {
		return host == serverHost
	}
	return isInDomain(host, getDomainFamily(serverHost))
}

func getDomainFamily(host string) string {
	family, err := publicsuffix.EffectiveTLDPlusOne(host)
	if err != nil {
		return host
	}
	return family
}

func isInDomain(host, domain string) bool {
	return host == domain || strings.HasSuffix(host, "."+domain)
}
