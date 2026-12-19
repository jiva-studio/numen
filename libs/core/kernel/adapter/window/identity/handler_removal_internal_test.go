package identity

import (
	"testing"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

func TestGetRemovalCode_NamesEveryStepOfARemoval(t *testing.T) {
	t.Parallel()
	cases := map[identitydomain.DeviceRemoval]v1.DeviceRemoval{
		identitydomain.RemovalNone:      v1.DeviceRemoval_DEVICE_REMOVAL_UNSPECIFIED,
		identitydomain.RemovalPending:   v1.DeviceRemoval_DEVICE_REMOVAL_PENDING,
		identitydomain.RemovalSignedOut: v1.DeviceRemoval_DEVICE_REMOVAL_SIGNED_OUT,
		identitydomain.RemovalHeld:      v1.DeviceRemoval_DEVICE_REMOVAL_HELD,
		identitydomain.RemovalFailed:    v1.DeviceRemoval_DEVICE_REMOVAL_FAILED,
	}
	for removal, want := range cases {
		if got := getRemovalCode(removal); got != want {
			t.Errorf("getRemovalCode(%v) = %v, want %v", removal, got, want)
		}
	}
}
