package netaddr_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/shared/netaddr"
)

func TestIsLoopbackHostReadsEveryWriting(t *testing.T) {
	for host, want := range map[string]bool{
		"localhost":             true,
		"LocalHost":             true,
		"localhost.":            true,
		"app.localhost":         true,
		"app.localhost.":        true,
		"127.0.0.1":             true,
		"127.1.2.3":             true,
		"::1":                   true,
		"[::1]":                 true,
		"::ffff:127.0.0.1":      true,
		"[::ffff:127.0.0.1]":    true,
		"::1%lo0":               true,
		"127.0.0.1.":            true,
		"notlocalhost":          false,
		"localhost.example.com": false,
		"example.com":           false,
		"10.0.0.1":              false,
		"8.8.8.8":               false,
		"::":                    false,
		"":                      false,
	} {
		if got := netaddr.IsLoopbackHost(host); got != want {
			t.Errorf("IsLoopbackHost(%q) = %v, want %v", host, got, want)
		}
	}
}

func TestIsPrivateIPRefusesWhatIsNotPublic(t *testing.T) {
	for host, want := range map[string]bool{
		"127.0.0.1":          true,
		"::1":                true,
		"10.1.2.3":           true,
		"172.16.0.1":         true,
		"192.168.1.1":        true,
		"fd12::1":            true,
		"169.254.169.254":    true,
		"fe80::1":            true,
		"fe80::1%eth0":       true,
		"[fe80::1%eth0]":     true,
		"100.64.0.1":         true,
		"100.127.255.254":    true,
		"0.0.0.0":            true,
		"0.0.0.1":            true,
		"0.255.255.255":      true,
		"::ffff:0.1.2.3":     true,
		"::":                 true,
		"192.0.0.0":          true,
		"192.0.0.1":          true,
		"192.0.0.255":        true,
		"::ffff:192.0.0.1":   true,
		"198.18.0.0":         true,
		"198.18.0.1":         true,
		"198.19.255.255":     true,
		"::ffff:198.18.0.1":  true,
		"224.0.0.1":          true,
		"240.0.0.0":          true,
		"240.0.0.1":          true,
		"255.255.255.254":    true,
		"::ffff:240.0.0.1":   true,
		"64:ff9b::127.0.0.1": true,
		"64:ff9b::10.0.0.1":  true,
		"64:ff9b::8.8.8.8":   true,
		"[64:ff9b::1]":       true,
		"ff02::1":            true,
		"255.255.255.255":    true,
		"::ffff:10.0.0.1":    true,
		"[::ffff:127.0.0.1]": true,
		"10.0.0.1.":          true,
		"1.0.0.1":            false,
		"8.8.8.8":            false,
		"100.128.0.1":        false,
		"192.0.1.1":          false,
		"198.20.0.1":         false,
		"64:ff9b:1::1":       false,
		"64:ff9c::1":         false,
		"2606:4700::1111":    false,
		"::ffff:8.8.8.8":     false,
		"localhost":          false,
		"example.com":        false,
		"":                   false,
	} {
		if got := netaddr.IsPrivateIP(host); got != want {
			t.Errorf("IsPrivateIP(%q) = %v, want %v", host, got, want)
		}
	}
}

func TestIsMetadataHostNamesTheEndpointsOfACloud(t *testing.T) {
	for host, want := range map[string]bool{
		"metadata":                  true,
		"Metadata.":                 true,
		"metadata.google.internal":  true,
		"metadata.google.internal.": true,
		"100.100.100.200":           true,
		"fd00:ec2::254":             true,
		"[fd00:ec2::254]":           true,
		"169.254.169.254":           true,
		"::ffff:169.254.169.254":    true,
		"fe80::1%eth0":              true,
		"0.0.0.0":                   true,
		"::":                        true,
		"224.0.0.1":                 true,
		"224.0.1.1":                 true,
		"ff02::1":                   true,
		"ff0e::1":                   true,
		"127.0.0.1":                 false,
		"10.0.0.1":                  false,
		"192.168.1.1":               false,
		"100.100.100.201":           false,
		"8.8.8.8":                   false,
		"localhost":                 false,
		"example.com":               false,
		"metadata.example.com":      false,
		"":                          false,
	} {
		if got := netaddr.IsMetadataHost(host); got != want {
			t.Errorf("IsMetadataHost(%q) = %v, want %v", host, got, want)
		}
	}
}
