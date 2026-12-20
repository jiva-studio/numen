package accountprotocol

import (
	"errors"
	"net/url"
	"testing"
)

func TestNormalizeAddress_WrapsBadAddressAndParseError(t *testing.T) {
	t.Parallel()
	_, err := NormalizeAddress("://bad")
	if !errors.Is(err, errBadAddress) {
		t.Errorf("parse error = %v, want errBadAddress", err)
	}
	if urlErr, ok := errors.AsType[*url.Error](err); !ok || urlErr == nil {
		t.Errorf("parse error = %v, want wrapped *url.Error", err)
	}

	_, err = NormalizeAddress("https://account.numen.md/path")
	if !errors.Is(err, errBadAddress) {
		t.Errorf("extra path error = %v, want errBadAddress", err)
	}
}

func TestCheckPaymentAddress_WrapsPaymentAddressError(t *testing.T) {
	t.Parallel()
	for name, addr := range map[string]string{
		"not an address": "://bad",
		"not https":      "http://customer-portal.paddle.com/cpl_1",
		"disallowed":     "https://evil.example/pay/1",
	} {
		err := CheckPaymentAddress("https://account.numen.md", addr)
		if !errors.Is(err, errPaymentAddress) {
			t.Errorf("%s: error = %v, want errPaymentAddress", name, err)
		}
	}
}

func TestCheckServerAddress_RefusesAnAddressWithAUserAsNoAddress(t *testing.T) {
	t.Parallel()
	err := CheckServerAddress("https://person@account.example.org")

	if !errors.Is(err, errBadAddress) || errors.Is(err, ErrInsecureAddress) {
		t.Errorf("CheckServerAddress = %v, want errBadAddress and no ErrInsecureAddress", err)
	}
}
