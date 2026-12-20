package accountprotocol

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

const (
	schemeHTTP  = "http"
	schemeHTTPS = "https"
)

var errBadAddress = errors.New("not an address of a server")

// NormalizeAddress returns the scheme, host and port of an http or https address in lower case, without
// the port the scheme implies and without a trailing slash. An address with a user, a path, a query or a
// fragment is not one.
func NormalizeAddress(address string) (string, error) {
	parsed, err := url.Parse(address)
	if err != nil {
		return "", fmt.Errorf("%w: %q: %w", errBadAddress, address, err)
	}
	scheme := strings.ToLower(parsed.Scheme)
	host := strings.ToLower(parsed.Hostname())
	if (scheme != schemeHTTP && scheme != schemeHTTPS) || host == "" || hasExtraAddressParts(parsed) {
		return "", fmt.Errorf("%w: %q", errBadAddress, address)
	}
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	port := parsed.Port()
	if isDefaultPort(scheme, port) {
		return scheme + "://" + host, nil
	}
	return scheme + "://" + host + ":" + port, nil
}

func hasExtraAddressParts(parsed *url.URL) bool {
	return parsed.User != nil || (parsed.Path != "" && parsed.Path != "/") || parsed.RawQuery != "" || parsed.Fragment != "" || parsed.Opaque != ""
}

func isDefaultPort(scheme, port string) bool {
	return port == "" || (scheme == schemeHTTP && port == "80") || (scheme == schemeHTTPS && port == "443")
}

// IsSameAddress reports whether both are addresses of a server and name the same scheme, host and port.
func IsSameAddress(a, b string) bool {
	left, err := NormalizeAddress(a)
	// gomutants:disable-next-line BRANCH_IF reason="a refused a leaves left empty, which equals no normalized address, so the call returns false below"
	if err != nil {
		return false
	}
	right, err := NormalizeAddress(b)
	// gomutants:disable-next-line EXPRESSION_REMOVE reason="left is a normalized address, never empty, so a refused b, which leaves right empty, never equals it"
	return err == nil && left == right
}
