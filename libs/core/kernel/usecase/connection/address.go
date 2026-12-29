package connection

import (
	"net/url"
	"strings"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/connection"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/netaddr"
)

const (
	messageAddressNotURL      = "connection.addressNotUrl"
	messageAddressScheme      = "connection.addressScheme"
	messageAddressNoHost      = "connection.addressNoHost"
	messageAddressCredentials = "connection.addressCredentials"
	messageAddressInsecure    = "connection.addressInsecure"
	messageAddressForbidden   = "connection.addressForbidden"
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
		return &connection.InvalidFieldError{Message: messageAddressNotURL}
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return &connection.InvalidFieldError{Message: messageAddressScheme}
	}
	host := strings.TrimSuffix(strings.ToLower(parsed.Hostname()), ".")
	if host == "" {
		return &connection.InvalidFieldError{Message: messageAddressNoHost}
	}
	if parsed.User != nil {
		return &connection.InvalidFieldError{Message: messageAddressCredentials}
	}
	class := classifyHost(host)
	switch {
	case class == hostForbidden:
		return &connection.InvalidFieldError{Message: messageAddressForbidden, Params: map[string]string{"host": host}}
	case parsed.Scheme == "http" && auth == addressWithKey && class != hostLoopback:
		return &connection.InvalidFieldError{Message: messageAddressInsecure}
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
