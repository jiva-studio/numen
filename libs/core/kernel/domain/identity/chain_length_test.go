package identity_test

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
)

func TestCheckChainLength_RefusesOnlyAChainShorterThanTheLongestHeld(t *testing.T) {
	t.Parallel()
	cases := []struct {
		length, highest int
		isOutdated      bool
	}{
		{length: 2, highest: 3, isOutdated: true},
		{length: 3, highest: 3, isOutdated: false},
		{length: 4, highest: 3, isOutdated: false},
	}
	for _, c := range cases {
		err := identity.CheckChainLength(c.length, c.highest)
		if errors.Is(err, identity.ErrChainOutdated) != c.isOutdated || (err != nil) != c.isOutdated {
			t.Errorf("CheckChainLength(%d, %d) = %v, want outdated %v", c.length, c.highest, err, c.isOutdated)
		}
	}
}

func TestNormalizeDeviceName_DropsControlCharactersAndCutsAtACharacterBoundary(t *testing.T) {
	t.Parallel()
	long := ""
	for range identity.MaxDeviceNameLength {
		long += "é"
	}
	cases := map[string]string{
		"  Work\tLaptop\n ": "WorkLaptop",
		"Phone\xff":         "Phone",
		long:                long[:identity.MaxDeviceNameLength],
	}
	for name, want := range cases {
		if got := identity.NormalizeDeviceName(name); got != want {
			t.Errorf("NormalizeDeviceName(%q) = %q, want %q", name, got, want)
		}
	}
}
