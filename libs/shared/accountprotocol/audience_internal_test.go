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
