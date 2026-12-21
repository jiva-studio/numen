package accountprotocol_test

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
)

func TestCheckServerAddress_AcceptsHTTPSAndLoopbackHTTPOnly(t *testing.T) {
	t.Parallel()
	for address, isAccepted := range map[string]bool{
		"https://account.example.org":      true,
		"https://account.example.org:8443": true,
		"http://localhost:8080":            true,
		"http://127.0.0.1:8080":            true,
		"http://[::1]:8080":                true,
		"http://localhost.:8080":           true,
		"http://[::ffff:127.0.0.1]:8080":   true,
		"https://[fe80::1%25eth0]":         true,
		"https://[fe80::1%25eth0]:8443":    true,
		"http://account.example.org":       false,
		"http://192.168.1.20:8080":         false,
		"http://localhost.example.org":     false,
		"ftp://account.example.org":        false,
		"":                                 false,
	} {
		if err := accountprotocol.CheckServerAddress(address); (err == nil) != isAccepted {
			t.Errorf("CheckServerAddress(%q) = %v, accepted should be %v", address, err, isAccepted)
		}
	}
}

func TestCheckServerAddress_NamesTheInsecureAddress(t *testing.T) {
	t.Parallel()
	if err := accountprotocol.CheckServerAddress("http://account.example.org"); !errors.Is(err, accountprotocol.ErrInsecureAddress) {
		t.Fatalf("got %v, want ErrInsecureAddress", err)
	}
}
