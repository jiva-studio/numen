package semver_test

import (
	"errors"
	"strconv"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/catalog/semver"
)

func TestVersionsAreOrderedByPrecedence(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.0.0", "1.0.0", 0},
		{"1.0.0", "1.0.1", -1},
		{"2026.10.2", "2026.9.30", 1},
		{"v1.2.3", "1.2.3", 0},
		{"1.0.0+build1", "1.0.0+build2", 0},
		{"1.0.0-alpha", "1.0.0", -1},
		{"1.0.0-alpha", "1.0.0-alpha.1", -1},
		{"1.0.0-alpha.1", "1.0.0-alpha.1", 0},
		{"1.0.0-alpha.1", "1.0.0-alpha.beta", -1},
		{"1.0.0-9", "1.0.0-1a", -1},
		{"1.0.0-a", "1.0.0-20", 1},
		{"1.0.0-beta.2", "1.0.0-beta.11", -1},
		{"1.0.0-rc.1", "1.0.0-beta.11", 1},
		{"1.10.0", "1.9.0", 1},
		{"18446744073709551615.0.0", "1.0.0", 1},
		{"1.0.0-18446744073709551615", "1.0.0-9", 1},
		{"1.0.0-18446744073709551615", "1.0.0-0a", -1},
	}
	for _, one := range cases {
		got, err := semver.Compare(one.a, one.b)
		if err != nil {
			t.Errorf("Compare(%q, %q): %v", one.a, one.b, err)
			continue
		}
		if got != one.want {
			t.Errorf("Compare(%q, %q) = %d, want %d", one.a, one.b, got, one.want)
		}
		reverse, err := semver.Compare(one.b, one.a)
		if err != nil || reverse != -one.want {
			t.Errorf("Compare(%q, %q) = %d, %v; want %d", one.b, one.a, reverse, err, -one.want)
		}
	}
}

func TestAVersionThatIsNoVersionCannotBeCompared(t *testing.T) {
	for _, text := range []string{"", "1.0", "one", "1.0.0.0", "01.0.0", "18446744073709551616.0.0"} {
		got, err := semver.Compare(text, "1.0.0")
		if !errors.Is(err, semver.ErrInvalid) || got != 0 {
			t.Errorf("Compare(%q, 1.0.0) = %d, %v; want 0, invalid version", text, got, err)
		}
		if got, err := semver.Compare("1.0.0", text); !errors.Is(err, semver.ErrInvalid) || got != 0 {
			t.Errorf("Compare(1.0.0, %q) = %d, %v; want 0, invalid version", text, got, err)
		}
	}
}

func TestANumberTooLargeToCompareNamesItsCause(t *testing.T) {
	_, err := semver.Compare("18446744073709551616.0.0", "1.0.0")
	if !errors.Is(err, semver.ErrInvalid) || !errors.Is(err, strconv.ErrRange) {
		t.Errorf("err = %v, want an invalid version caused by a number out of range", err)
	}
}

func TestAVersionHasThreeNumbersAndMayHaveAPrereleaseAndBuildMetadata(t *testing.T) {
	for _, text := range []string{"0.0.0", "1.2.3", "v1.2.3", "1.0.0-alpha.1", "1.0.0-x-y", "1.0.0-0a", "1.0.0+001", "1.0.0-rc.1+build.5"} {
		if !semver.IsValid(text) {
			t.Errorf("IsValid(%q) = false, want true", text)
		}
	}
	for _, text := range []string{
		"", "1.0", "1.0.0.0", "01.0.0", "1.00.0", "1.0.0-", "1.0.0-01", "1.0.0-a..b", "1.0.0+", "1.0.0+a_b", "V1.0.0", " 1.0.0", "1.0.0\n",
	} {
		if semver.IsValid(text) {
			t.Errorf("IsValid(%q) = true, want false", text)
		}
	}
}
