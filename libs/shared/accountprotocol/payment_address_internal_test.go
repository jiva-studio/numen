package accountprotocol

import (
	"errors"
	"testing"
)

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
