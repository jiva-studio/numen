package accountprotocol

import (
	"errors"
	"testing"
)

func TestCheckServerAddress_RejectsAnAddressWithAUser(t *testing.T) {
	t.Parallel()
	err := CheckServerAddress("https://person@account.example.org")

	if !errors.Is(err, errBadAddress) || errors.Is(err, ErrInsecureAddress) {
		t.Errorf("CheckServerAddress = %v, want errBadAddress and no ErrInsecureAddress", err)
	}
}
