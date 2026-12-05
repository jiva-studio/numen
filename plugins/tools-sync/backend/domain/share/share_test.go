package share_test

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
)

func newKey(b byte) [32]byte {
	var key [32]byte
	for i := range key {
		key[i] = b
	}
	return key
}

func newChain(tb testing.TB) identity.Chain {
	tb.Helper()
	words, err := identity.NewRecoveryWords(rand.Reader)
	if err != nil {
		tb.Fatal(err)
	}
	root, err := words.DeriveRecoveryKey()
	if err != nil {
		tb.Fatal(err)
	}
	keys, err := identity.NewAccountKeys(rand.Reader)
	if err != nil {
		tb.Fatal(err)
	}
	chain, err := identity.NewChain(root, keys, time.Date(2026, time.November, 23, 12, 0, 0, 0, time.UTC))
	if err != nil {
		tb.Fatal(err)
	}
	return chain
}

func TestCheckNesting_AcceptsAFolderApartFromTheSharedOnes(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		folder string
		shared []string
	}{
		"no share":                       {folder: "Food", shared: nil},
		"the vault root, nothing shared": {folder: "", shared: nil},
		"sibling":                        {folder: "Plans", shared: []string{"Food"}},
		"sibling with a common prefix":   {folder: "Foodie", shared: []string{"Food"}},
		"sibling the prefix is shared":   {folder: "Food", shared: []string{"Foodie"}},
		"nested sibling":                 {folder: "Life/Plans", shared: []string{"Life/Food"}},
	}
	for name, c := range cases {
		if err := share.CheckNesting(c.folder, c.shared); err != nil {
			t.Errorf("%s: error = %v, want none", name, err)
		}
	}
}

func TestCheckNesting_RejectsWholeVaultAndFolderNestedWithShare(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		folder string
		shared []string
		want   error
	}{
		"the vault root while a folder is shared": {folder: "", shared: []string{"Food"}, want: share.ErrHoldsShare},
		"the vault root as dot while one is":      {folder: ".", shared: []string{"Life/Food"}, want: share.ErrHoldsShare},
		"the vault root while the root is":        {folder: "", shared: []string{""}, want: share.ErrInsideShare},
		"a folder while the root is shared":       {folder: "Food", shared: []string{""}, want: share.ErrInsideShare},
		"the same folder":                         {folder: "Food", shared: []string{"Food"}, want: share.ErrInsideShare},
		"inside":                                  {folder: "Food/Dinner", shared: []string{"Food"}, want: share.ErrInsideShare},
		"deep inside":                             {folder: "Food/Dinner/Soup", shared: []string{"Food"}, want: share.ErrInsideShare},
		"inside with other case":                  {folder: "food/Dinner", shared: []string{"Food"}, want: share.ErrInsideShare},
		"holds":                                   {folder: "Life", shared: []string{"Life/Food"}, want: share.ErrHoldsShare},
		"holds with other case":                   {folder: "LIFE", shared: []string{"Life/Food"}, want: share.ErrHoldsShare},
		"inside the second":                       {folder: "Plans/Trip", shared: []string{"Food", "Plans"}, want: share.ErrInsideShare},
	}
	for name, c := range cases {
		if err := share.CheckNesting(c.folder, c.shared); !errors.Is(err, c.want) {
			t.Errorf("%s: error = %v, want %v", name, err, c.want)
		}
	}
}

func TestGetRelativePath_TrimsFolderPrefix(t *testing.T) {
	t.Parallel()
	for path, want := range map[string]string{"Food/Soup.md": "Soup.md", "Food/Dinner/Soup.md": "Dinner/Soup.md"} {
		got, ok := share.GetRelativePath("Food", path)
		if !ok || got != want {
			t.Errorf("%s: got %q (%v), want %q", path, got, ok, want)
		}
	}
}

func TestGetRelativePath_RefusesAFileOutsideTheFolder(t *testing.T) {
	t.Parallel()
	for _, path := range []string{"Soup.md", "Foodie/Soup.md", "Other/Food/Soup.md", "Food", "Food.md"} {
		if got, ok := share.GetRelativePath("Food", path); ok {
			t.Errorf("%s: got %q, want it outside the folder", path, got)
		}
	}
}

func TestGetShareName_IsTheLastSegmentOfTheFolder(t *testing.T) {
	t.Parallel()
	for folder, want := range map[string]string{"Food": "Food", "Life/Food": "Food", "Life/Food/Dinner": "Dinner"} {
		if got := share.GetShareName(folder); got != want {
			t.Errorf("%s: name = %q, want %q", folder, got, want)
		}
	}
}

func TestGetSealContext_FollowsTheFrozenLayoutAndSeparatesShareReaderAndEpoch(t *testing.T) {
	t.Parallel()
	shareID, reader := bytes.Repeat([]byte{1}, 16), bytes.Repeat([]byte{2}, 32)

	got := share.GetSealContext(shareID, reader, 5)

	want := append(append(append([]byte("numen-sync/share-seal/v1"), shareID...), reader...), 0, 0, 0, 5)
	if !bytes.Equal(got, want) {
		t.Errorf("context = %x, want %x", got, want)
	}
	for name, other := range map[string][]byte{
		"share":  share.GetSealContext(bytes.Repeat([]byte{9}, 16), reader, 5),
		"reader": share.GetSealContext(shareID, bytes.Repeat([]byte{9}, 32), 5),
		"epoch":  share.GetSealContext(shareID, reader, 6),
	} {
		if bytes.Equal(other, got) {
			t.Errorf("a change of the %s leaves the context as it was", name)
		}
	}
}

func TestGetOwnerBodyContext_FollowsTheFrozenLayout(t *testing.T) {
	t.Parallel()
	shareID := bytes.Repeat([]byte{1}, 16)

	got := share.GetOwnerBodyContext(shareID, 258)

	want := append(append([]byte("numen-sync/share-owner/v1"), shareID...), 0, 0, 0, 0, 0, 0, 1, 2)
	if !bytes.Equal(got, want) {
		t.Errorf("context = %x, want %x", got, want)
	}
}

func TestReaderCode_CarriesTheChainOfTheReaderAndNoSecret(t *testing.T) {
	t.Parallel()
	chain := newChain(t)

	code := share.NewReaderCode(chain.Bytes())
	parsed, err := share.ParseReaderCode(code)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.HasPrefix(code, "numen-reader-1.") || strings.ContainsAny(strings.TrimPrefix(code, "numen-reader-1."), "+/= ") {
		t.Errorf("code = %q, want the prefix and base64url without padding", code)
	}
	if !bytes.Equal(parsed.Bytes(), chain.Bytes()) || parsed.Root().Fingerprint() != chain.Root().Fingerprint() {
		t.Error("the parsed chain differs from the chain of the code")
	}
}

func TestParseReaderCode_RefusesWhatIsNotACodeOfAVerifiedChain(t *testing.T) {
	t.Parallel()
	chain := newChain(t)
	damaged := chain.Bytes()
	damaged[len(damaged)-1] ^= 1
	for name, text := range map[string]string{
		"empty":           "",
		"no prefix":       strings.TrimPrefix(share.NewReaderCode(chain.Bytes()), "numen-reader-1."),
		"an invitation":   "numen-share-1.AAAA",
		"not base64":      "numen-reader-1.!!!",
		"not a chain":     "numen-reader-1.AAAA",
		"a damaged chain": share.NewReaderCode(damaged),
		"spaces around":   " " + share.NewReaderCode(chain.Bytes()) + " x",
	} {
		if _, err := share.ParseReaderCode(text); !errors.Is(err, share.ErrBadCode) {
			t.Errorf("%s: error = %v, want ErrBadCode", name, err)
		}
	}
	var corrupt base64.CorruptInputError
	if _, err := share.ParseReaderCode("numen-reader-1.!!!"); !errors.As(err, &corrupt) {
		t.Errorf("not base64: error = %v, want wrapped CorruptInputError", err)
	}
	var multi interface{ Unwrap() []error }
	if _, err := share.ParseReaderCode("numen-reader-1.AAAA"); !errors.As(err, &multi) || len(multi.Unwrap()) != 2 {
		t.Errorf("not a chain: error = %v, want ErrBadCode and wrapped parse error", err)
	}
}

func TestInvitation_ContainsShareReaderFingerprintAndOwnerChain(t *testing.T) {
	t.Parallel()
	owner, reader := newChain(t), newChain(t)
	want := share.Invitation{ShareRootID: bytes.Repeat([]byte{4}, 16), ReaderFingerprint: reader.Root().Fingerprint(), OwnerChain: owner.Bytes()}

	text := share.NewInvitation(want)
	got, err := share.ParseInvitation(text)

	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(text, "numen-share-1.") || !bytes.Equal(got.ShareRootID, want.ShareRootID) ||
		got.ReaderFingerprint != want.ReaderFingerprint || !bytes.Equal(got.OwnerChain, want.OwnerChain) {
		t.Errorf("invitation = %+v from %q, want %+v", got, text, want)
	}
}

func TestParseInvitation_RefusesATextThatIsNotAnInvitationOrIsTooShort(t *testing.T) {
	t.Parallel()
	for name, text := range map[string]string{
		"empty":         "",
		"no prefix":     "AAAA",
		"a reader code": share.NewReaderCode(newChain(t).Bytes()),
		"not base64":    "numen-share-1.!!!",
		"too short":     "numen-share-1.AAAA",
		"empty chain":   "numen-share-1." + base64.RawURLEncoding.EncodeToString(make([]byte, 32)),
	} {
		if _, err := share.ParseInvitation(text); !errors.Is(err, share.ErrBadCode) {
			t.Errorf("%s: error = %v, want ErrBadCode", name, err)
		}
	}
	var corrupt base64.CorruptInputError
	if _, err := share.ParseInvitation("numen-share-1.!!!"); !errors.As(err, &corrupt) {
		t.Errorf("not base64: error = %v, want wrapped CorruptInputError", err)
	}
}

func TestGetRelativePath_ReturnsEveryFileForRoot(t *testing.T) {
	t.Parallel()
	for _, root := range []string{"", ".", "/"} {
		got, ok := share.GetRelativePath(root, "Food/Soup.md")
		if !ok || got != "Food/Soup.md" {
			t.Errorf("root %q: got %q (%v), want the whole path", root, got, ok)
		}
	}
}

func TestCheckNesting_NamesTheShareInTheWay(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		folder string
		shared []string
		want   string
	}{
		"the vault holds a folder":    {folder: "", shared: []string{"Recipes"}, want: "the vault cannot be shared while its folder «Recipes» is shared"},
		"a folder holds a folder":     {folder: "Life", shared: []string{"Life/Food"}, want: "«Life» cannot be shared while its folder «Life/Food» is shared"},
		"a folder inside a folder":    {folder: "Food/Dinner", shared: []string{"Food"}, want: "«Food/Dinner» is inside the shared folder «Food»"},
		"a folder inside the vault":   {folder: "Food", shared: []string{""}, want: "«Food» is inside the shared vault"},
		"the vault is shared already": {folder: "", shared: []string{""}, want: "the vault is shared already"},
	} {
		if err := share.CheckNesting(c.folder, c.shared); err == nil || err.Error() != c.want {
			t.Errorf("%s: error = %v, want %q", name, err, c.want)
		}
	}
}

func TestGetShareName_ReturnsEmptyForRoot(t *testing.T) {
	t.Parallel()
	for _, root := range []string{"", "/", "."} {
		if got := share.GetShareName(root); got != "" {
			t.Errorf("GetShareName(%q) = %q, want empty", root, got)
		}
	}
}

func TestCleanName_ReplacesSeparatorsAndFallbacks(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"":               "Shared",
		"   ":            "Shared",
		".":              "Shared",
		"..":             "Shared",
		" a/b\\c:d":      "a_b_c_d",
		"a*b?c\"d<e>f|g": "a_b_c_d_e_f_g",
		"a\x00b":         "a_b",
		"a\tb\u007fc":    "a_b_c",
		"Food.":          "Food",
		"Food. . ":       "Food",
		"...":            "Shared",
		"CON":            "_CON",
		"nul.txt":        "_nul.txt",
		"com1":           "_com1",
		"LPT9.log":       "_LPT9.log",
		"COM0":           "COM0",
		"CONSOLE":        "CONSOLE",
	} {
		if got := share.CleanName(in); got != want {
			t.Errorf("CleanName(%q) = %q, want %q", in, got, want)
		}
	}
}
