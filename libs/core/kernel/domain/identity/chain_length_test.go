package identity_test

import (
	"errors"
	"strings"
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

func TestNormalizeDeviceName_DropsControlCharactersAndTruncatesAtACharacterBoundary(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("é", identity.MaxDeviceNameLength)
	cases := []struct{ name, want string }{
		{name: " Work\tLaptop\n", want: "WorkLaptop"},
		{name: "Phone\xff", want: "Phone"},
		{name: long, want: long[:identity.MaxDeviceNameLength]},
	}
	for _, c := range cases {
		if got := identity.NormalizeDeviceName(c.name); got != c.want {
			t.Errorf("NormalizeDeviceName(%q) = %q, want %q", c.name, got, c.want)
		}
	}
}
