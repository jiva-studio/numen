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
	normal, err := normalizeURL(address)
	if err != nil {
		return "", err
	}
	return normal.String(), nil
}

func normalizeURL(address string) (*url.URL, error) {
	parsed, err := url.Parse(address)
	if err != nil {
		return nil, fmt.Errorf("%w: %q: %w", errBadAddress, address, err)
	}
	scheme := strings.ToLower(parsed.Scheme)
	host := strings.ToLower(parsed.Hostname())
	if (scheme != schemeHTTP && scheme != schemeHTTPS) || host == "" || hasExtraAddressParts(parsed) {
		return nil, fmt.Errorf("%w: %q", errBadAddress, address)
	}
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	port := parsed.Port()
	if !isDefaultPort(scheme, port) {
		host += ":" + port
	}
	return &url.URL{Scheme: scheme, Host: host}, nil
}

func hasExtraAddressParts(parsed *url.URL) bool {
	return parsed.User != nil || (parsed.Path != "" && parsed.Path != "/") || parsed.RawQuery != "" || parsed.Fragment != ""
}

func isDefaultPort(scheme, port string) bool {
	return port == "" || (scheme == schemeHTTP && port == "80") || (scheme == schemeHTTPS && port == "443")
}

// IsSameAddress reports whether both are addresses of a server and name the same scheme, host and port.
func IsSameAddress(a, b string) bool {
	left, err := NormalizeAddress(a)
	// gomutants:disable-next-line BRANCH_IF reason="an empty left address equals no address that NormalizeAddress returns"
	if err != nil {
		return false
	}
	right, err := NormalizeAddress(b)
	return err == nil && left == right
}
