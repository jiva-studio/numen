package syncprotocol

import (
	"errors"
	"net/url"

	"github.com/jiva-studio/numen/libs/shared/netaddr"
)

// ErrInsecureAddress is the refusal of a server address that is neither https nor http on a loopback host.
var ErrInsecureAddress = errors.New("the sync server address must be https, or http on this computer")

// CheckServerAddress returns nil for an https address and for an http address on a loopback host. A bearer, a
// signature and a blob never go over plain http to any other host.
func CheckServerAddress(address string) error {
	normal, err := NormalizeAddress(address)
	if err != nil {
		return err
	}
	parsed, err := url.Parse(normal)
	if err != nil {
		return err
	}
	if parsed.Scheme == schemeHTTPS || netaddr.IsLoopbackHost(parsed.Hostname()) {
		return nil
	}
	return ErrInsecureAddress
}
