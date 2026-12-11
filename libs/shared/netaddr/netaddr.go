package netaddr

import (
	"net/netip"
	"slices"
	"strings"
)

func getReservedPrefixes() []netip.Prefix {
	return []netip.Prefix{
		netip.MustParsePrefix("0.0.0.0/8"),
		netip.MustParsePrefix("100.64.0.0/10"),
		netip.MustParsePrefix("192.0.0.0/24"),
		netip.MustParsePrefix("198.18.0.0/15"),
		netip.MustParsePrefix("240.0.0.0/4"),
		netip.MustParsePrefix("64:ff9b::/96"),
	}
}

func getMetadataAddresses() []netip.Addr {
	return []netip.Addr{netip.MustParseAddr("100.100.100.200"), netip.MustParseAddr("fd00:ec2::254")}
}

func readHost(host string) (name string, ip netip.Addr, ok bool) {
	name = strings.TrimSuffix(strings.ToLower(strings.Trim(host, "[]")), ".")
	ip, err := netip.ParseAddr(name)
	if err != nil {
		return name, netip.Addr{}, false
	}
	return name, ip.Unmap().WithZone(""), true
}

// IsLoopbackHost reports whether host is localhost, a name under .localhost, or a loopback address.
func IsLoopbackHost(host string) bool {
	name, ip, ok := readHost(host)
	if ok {
		return ip.IsLoopback()
	}
	return name == "localhost" || strings.HasSuffix(name, ".localhost")
}

// IsPrivateIP reports whether host is an address that is not on the public internet: loopback, private,
// link-local, carrier-grade NAT, NAT64, reserved, unspecified, multicast or broadcast. A name is not an
// address and is false.
func IsPrivateIP(host string) bool {
	_, ip, ok := readHost(host)
	return ok && (!ip.IsGlobalUnicast() || ip.IsPrivate() || isReservedPrefix(ip))
}

func isReservedPrefix(ip netip.Addr) bool {
	return slices.ContainsFunc(getReservedPrefixes(), func(prefix netip.Prefix) bool {
		return prefix.Contains(ip)
	})
}

// IsMetadataHost reports whether host is one that no request on behalf of a person may reach: a cloud metadata
// name, a metadata address, or a link-local, unspecified or multicast address.
func IsMetadataHost(host string) bool {
	name, ip, ok := readHost(host)
	if !ok {
		return name == "metadata" || name == "metadata.google.internal"
	}
	return ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() ||
		isMetadataAddress(ip)
}

func isMetadataAddress(ip netip.Addr) bool {
	return slices.Contains(getMetadataAddresses(), ip)
}
