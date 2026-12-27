package healthkey_test

import (
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/healthkey"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/healthkeytest"
)

func TestCreate_ReturnsDistinctValidKeys(t *testing.T) {
	prefix := "restore-epoch-untrusted"
	one := healthkey.Create(prefix, "01M7WEFFR86SKR8EG3SV5HF4XS")
	other := healthkey.Create(prefix, "01M7WEFFR86SKR8EG3SV5HF4XT")
	if !healthkeytest.IsValid(one) {
		t.Fatalf("key %q is not valid", one)
	}
	if one == other {
		t.Fatalf("two ids gave the key %q", one)
	}
	if one != healthkey.Create(prefix, "01M7WEFFR86SKR8EG3SV5HF4XS") {
		t.Fatal("the key of one id changed")
	}
}

func TestIsValid_RefusesWhatTheHostRefuses(t *testing.T) {
	for _, key := range []string{"restore.wentBack/01M7WEFFR86SKR8EG3SV5HF4XS", "numen-sync/epoch-root", "share.requestWaiting", "1a", "", "a-very-long-key-of-more-than-32-chars"} {
		if healthkeytest.IsValid(key) {
			t.Errorf("key %q taken", key)
		}
	}
}

func TestIsOf_MatchesTheKeysOfOneID(t *testing.T) {
	id := "01M7WEFFR86SKR8EG3SV5HF4XS"
	if !healthkey.IsOf(healthkey.Create("storage-full", id), id) {
		t.Fatal("the key of the id did not match it")
	}
	if healthkey.IsOf(healthkey.Create("storage-full", "01M7WEFFR86SKR8EG3SV5HF4XT"), id) {
		t.Fatal("the key of another id matched")
	}
	if healthkey.IsOf("account-refused", id) {
		t.Fatal("a key of no id matched")
	}
}

func TestTruncateText_ReturnsAtMostTheLimitOfCharacters(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ text, want string }{
		"shorter than the limit":          {text: "short", want: "short"},
		"of the limit":                    {text: "Привет", want: "Привет"},
		"longer than the limit":           {text: "Приветмир", want: "Привет"},
		"of the limit with invalid bytes": {text: "\xff\xff\xff\xff\xff\xff", want: "\xff\xff\xff\xff\xff\xff"},
	} {
		if got := healthkey.TruncateText(tc.text, 6); got != tc.want {
			t.Errorf("a text %s: TruncateText = %q, want %q", name, got, tc.want)
		}
	}
}

func TestShortenName_KeepsTheStartAndEndsWithAnEllipsis(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]string{"Сад": "Сад", "Огород": "Огород", "Огороды": "Огоро…"} {
		if got := healthkey.ShortenName(name, 6); got != want {
			t.Errorf("ShortenName(%q) = %q, want %q", name, got, want)
		}
	}
	if got := healthkey.ShortenName("Сад", 0); got != "…" {
		t.Errorf("a name without room = %q, want the ellipsis alone", got)
	}
}
