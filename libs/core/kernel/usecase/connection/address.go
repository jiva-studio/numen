package connection

import (
	"net/url"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/netaddr"
)

var (
	// ErrAddressNotURL is an address url.Parse refuses.
	ErrAddressNotURL = newInvalidError("the address is not a URL")
	// ErrAddressScheme is an address of a scheme other than http and https.
	ErrAddressScheme = newInvalidError("the address must start with http:// or https://")
	// ErrAddressNoHost is an address such as http:// that names no server.
	ErrAddressNoHost = newInvalidError("the address has no host")
	// ErrAddressCredentials is an address that holds a user name or a password.
	ErrAddressCredentials = newInvalidError("the address must not hold a user name or a password")
	// ErrAddressInsecure is an http address of another computer for a connection with a key.
	ErrAddressInsecure = newInvalidError("a key is sent over http only to this computer; use https")
)

type addressAuth int

const (
	addressWithoutKey addressAuth = iota
	addressWithKey
)

// CheckAddress accepts an http or https address with a host and no credentials. Link-local, unspecified
// and cloud metadata addresses are refused. A private network is accepted. A host name other than
// localhost is not resolved here, so the provider checks the address it resolves to.
func CheckAddress(address string) error {
	return checkAddressURL(address, addressWithoutKey)
}

// CheckAddressWithKey applies CheckAddress and additionally refuses plain http on non-loopback hosts,
// so a key goes over http only to this computer.
func CheckAddressWithKey(address string) error {
	return checkAddressURL(address, addressWithKey)
}

func checkAddressURL(address string, auth addressAuth) error {
	parsed, err := url.Parse(address)
	if err != nil {
		return ErrAddressNotURL
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return ErrAddressScheme
	}
	host := strings.TrimSuffix(strings.ToLower(parsed.Hostname()), ".")
	if host == "" {
		return ErrAddressNoHost
	}
	if parsed.User != nil {
		return ErrAddressCredentials
	}
	class := classifyHost(host)
	switch {
	case class == hostForbidden:
		return newInvalidError("the address names a host that is not allowed: %s", host)
	case parsed.Scheme == "http" && auth == addressWithKey && class != hostLoopback:
		return ErrAddressInsecure
	}
	return nil
}

type hostClass int

const (
	hostPublic hostClass = iota
	hostLoopback
	hostForbidden
)

func classifyHost(host string) hostClass {
	switch {
	case netaddr.IsLoopbackHost(host):
		return hostLoopback
	case netaddr.IsMetadataHost(host):
		return hostForbidden
	}
	return hostPublic
}

func checkAddress(declared manifest.ConnectionType, fields map[string]any, hasKey bool) error {
	for _, field := range declared.Fields {
		if !field.IsAddress || field.FixedValue != nil {
			continue
		}
		address, isText := fields[field.Key].(string)
		if !isText || address == "" {
			return nil
		}
		if hasKey {
			return CheckAddressWithKey(address)
		}
		return CheckAddress(address)
	}
	return nil
}
