package licensing_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/licensing"
)

func TestNormalizeKeyStripsSpacesAndInvisibleCharacters(t *testing.T) {
	t.Parallel()
	got := licensing.NormalizeKey(" \t\n\u200bCREEM-1234-ABCD\u200b \r\n")
	if got != "CREEM-1234-ABCD" {
		t.Fatalf("NormalizeKey() = %q, want %q", got, "CREEM-1234-ABCD")
	}
}

func TestGetKeyHintMasksAllButLastFourRunes(t *testing.T) {
	t.Parallel()
	if got := licensing.GetKeyHint(""); got != "" {
		t.Fatalf("GetKeyHint(\"\") = %q, want empty", got)
	}
	if got := licensing.GetKeyHint("ABC"); got != "••••" {
		t.Fatalf("GetKeyHint(\"ABC\") = %q, want \"••••\"", got)
	}
	if got := licensing.GetKeyHint("ABCD"); got != "••••" {
		t.Fatalf("GetKeyHint(\"ABCD\") = %q, want \"••••\"", got)
	}
	if got := licensing.GetKeyHint("ABCDE"); got != "••••-BCDE" {
		t.Fatalf("GetKeyHint(\"ABCDE\") = %q, want \"••••-BCDE\"", got)
	}
	if got := licensing.GetKeyHint("  CREEM-1234-814A\n"); got != "••••-814A" {
		t.Fatalf("GetKeyHint() = %q, want \"••••-814A\"", got)
	}
}

func TestSelectErrorPicksMostSpecificFailure(t *testing.T) {
	t.Parallel()
	unknown := errors.New("unexpected failure")
	invalidArg := fmt.Errorf("creem: %w", licensing.ErrInvalidArgument)
	notFound := fmt.Errorf("creem: %w", licensing.ErrLicenseNotFound)
	unavailable := fmt.Errorf("creem: %w", licensing.ErrProviderUnavailable)
	mismatch := fmt.Errorf("dodo: %w", licensing.ErrProductMismatch)
	disabled := fmt.Errorf("dodo: %w", licensing.ErrLicenseDisabled)
	expired := fmt.Errorf("creem: %w", licensing.ErrLicenseExpired)
	limitReached := fmt.Errorf("dodo: %w", licensing.ErrActivationLimitReached)

	ordered := []error{
		unknown,
		invalidArg,
		notFound,
		unavailable,
		mismatch,
		disabled,
		expired,
		limitReached,
	}
	for i := range len(ordered) - 1 {
		low, high := ordered[i], ordered[i+1]
		if got := licensing.SelectError([]error{low, high}); !errors.Is(got, high) {
			t.Fatalf("SelectError([%v, %v]) = %v, want %v", low, high, got, high)
		}
		if got := licensing.SelectError([]error{high, low}); !errors.Is(got, high) {
			t.Fatalf("SelectError([%v, %v]) = %v, want %v", high, low, got, high)
		}
	}

	if got := licensing.SelectError([]error{unknown}); !errors.Is(got, unknown) {
		t.Fatalf("SelectError([unknown]) = %v, want %v", got, unknown)
	}
	if got := licensing.SelectError([]error{nil, unknown}); !errors.Is(got, unknown) {
		t.Fatalf("SelectError([nil, unknown]) = %v, want %v", got, unknown)
	}
	firstNotFound := fmt.Errorf("first: %w", licensing.ErrLicenseNotFound)
	secondNotFound := fmt.Errorf("second: %w", licensing.ErrLicenseNotFound)
	if got := licensing.SelectError([]error{firstNotFound, secondNotFound}); !errors.Is(got, firstNotFound) {
		t.Fatalf("SelectError([first, second]) = %v, want first error %v", got, firstNotFound)
	}
	if got := licensing.SelectError(nil); got != nil {
		t.Fatalf("SelectError(nil) = %v, want nil", got)
	}
}

func TestBuildCheckoutURLRejectsInvalidURLsAndProductIDs(t *testing.T) {
	t.Parallel()
	p := licensing.NewCreemProvider()

	for _, rawURL := range []string{
		"https://[::1",
		"https:///missing-host",
		"http://insecure.example.com/pay",
	} {
		if _, err := p.BuildCheckoutURL("prod_ok", rawURL); !errors.Is(err, licensing.ErrInvalidArgument) {
			t.Fatalf("BuildCheckoutURL(rawURL=%q) error = %v, want ErrInvalidArgument", rawURL, err)
		}
	}

	for _, productID := range []string{
		"prod/123",
		"prod?a=1",
		"prod#frag",
		`prod\123`,
		"prod 123",
	} {
		if _, err := p.BuildCheckoutURL(productID, ""); !errors.Is(err, licensing.ErrInvalidArgument) {
			t.Fatalf("BuildCheckoutURL(productID=%q) error = %v, want ErrInvalidArgument", productID, err)
		}
	}
}

func TestGetProviderInfoReportsKnownProviders(t *testing.T) {
	t.Parallel()
	if !licensing.IsKnownProvider(licensing.ProviderIDCreem) {
		t.Fatal("expected creem to be a known provider")
	}
	if !licensing.IsKnownProvider(licensing.ProviderIDDodo) {
		t.Fatal("expected dodo to be a known provider")
	}
	if licensing.IsKnownProvider("unknown") {
		t.Fatal("expected unknown to not be a known provider")
	}
	if !licensing.StatusActive.IsActive() {
		t.Fatal("expected StatusActive.IsActive() to be true")
	}
	if licensing.StatusExpired.IsActive() {
		t.Fatal("expected StatusExpired.IsActive() to be false")
	}
}
