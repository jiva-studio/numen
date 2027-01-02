package identity_test

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/iotest"

	"pgregory.net/rapid"

	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/libs/shared/identity/slip39"
)

var kitIDFormat = regexp.MustCompile(`^[0-9A-F]{4}$`)

func streamOf(seed byte) *bytes.Reader {
	return bytes.NewReader(bytes.Repeat([]byte{seed}, 4096))
}

type kitStream struct{ t *rapid.T }

func (s kitStream) Read(p []byte) (int, error) {
	return copy(p, rapid.SliceOfN(rapid.Byte(), len(p), len(p)).Draw(s.t, "stream")), nil
}

func newKit(tb testing.TB, seed byte, words identity.RecoveryWords) identity.Kit {
	tb.Helper()
	kit, err := identity.NewKit(streamOf(seed), words.DeriveRecoverySecret())
	if err != nil {
		tb.Fatalf("NewKit error = %v", err)
	}
	return kit
}

func restoreKey(tb testing.TB, sheets ...identity.Sheet) identity.RecoveryPublicKey {
	tb.Helper()
	secret, err := identity.RestoreSecret(sheets)
	if err != nil {
		tb.Fatalf("RestoreSecret error = %v", err)
	}
	key, err := secret.DeriveRecoveryKey()
	if err != nil {
		tb.Fatal(err)
	}
	return key.Public()
}

func TestNewKit_MakesThreeSheetsOf33WordsInOrder(t *testing.T) {
	t.Parallel()
	kit := newKit(t, 0x21, abandonWords(t))
	if len(kit.Sheets) != identity.SheetCount || identity.SheetCount != 3 {
		t.Fatalf("a kit has %d sheets, want 3", len(kit.Sheets))
	}
	for i, sheet := range kit.Sheets {
		if got := sheet.Number(); got != i+1 {
			t.Errorf("sheet %d has number %d", i, got)
		}
		words := sheet.Words()
		if len(words) != identity.SheetWordCount || identity.SheetWordCount != 33 {
			t.Errorf("sheet %d has %d words, want 33", i+1, len(words))
		}
		parsed, err := identity.ParseSheet(words)
		if err != nil {
			t.Fatalf("sheet %d does not parse: %v", i+1, err)
		}
		if parsed.Number() != sheet.Number() || !slices.Equal(parsed.Words(), words) {
			t.Errorf("sheet %d changes when it is parsed", i+1)
		}
	}
}

func TestNewKit_NamesTheKitByFourUpperCaseHexDigits(t *testing.T) {
	t.Parallel()
	kit := newKit(t, 0x21, abandonWords(t))
	if kit.ID != "2121" {
		t.Errorf("kit id = %q, want 2121 for the first two bytes of the stream", kit.ID)
	}
	if !kitIDFormat.MatchString(kit.ID) {
		t.Errorf("kit id = %q, want 4 upper-case hex digits", kit.ID)
	}
	other := newKit(t, 0x93, abandonWords(t))
	if other.ID == kit.ID && slices.Equal(other.Sheets[0].Words(), kit.Sheets[0].Words()) {
		t.Error("two kits from two random streams are the same")
	}
}

func TestNewKit_FailsWhenTheRandomSourceFails(t *testing.T) {
	t.Parallel()
	secret := abandonWords(t).DeriveRecoverySecret()
	failure := errors.New("no entropy")
	if _, err := identity.NewKit(iotest.ErrReader(failure), secret); !errors.Is(err, failure) {
		t.Errorf("NewKit error = %v, want the random source error", err)
	}
}

func TestRestoreSecret_UsesTheFirstTwoOfThreeSheets(t *testing.T) {
	t.Parallel()
	words := abandonWords(t)
	kit := newKit(t, 0x21, words)
	got := restoreKey(t, kit.Sheets[0], kit.Sheets[1], kit.Sheets[2])
	if got.Fingerprint() != deriveRecovery(t, words).Public().Fingerprint() {
		t.Error("three sheets restore another account")
	}
}

func TestRestoreSecret_RefusesFewerThanTwoSheets(t *testing.T) {
	t.Parallel()
	kit := newKit(t, 0x21, abandonWords(t))
	for _, sheets := range [][]identity.Sheet{nil, {}, kit.Sheets[:1]} {
		if _, err := identity.RestoreSecret(sheets); !errors.Is(err, identity.ErrNotEnoughSheets) {
			t.Errorf("%d sheets: error = %v, want ErrNotEnoughSheets", len(sheets), err)
		}
	}
}

func TestRestoreSecretRejectsShortShares(t *testing.T) {
	t.Parallel()
	shares, err := slip39.Split(streamOf(0x21), make([]byte, 16), 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	sheets := make([]identity.Sheet, len(shares))
	for i, share := range shares {
		sheet, err := identity.ParseSheet(share.Words())
		if err != nil {
			t.Fatal(err)
		}
		sheets[i] = sheet
	}
	secret, err := identity.RestoreSecret(sheets)
	if !errors.Is(err, identity.ErrSheetInvalid) || secret != (identity.RecoverySecret{}) {
		t.Errorf("short shares: error = %v, want ErrSheetInvalid and an empty secret", err)
	}
	var sheetErr *identity.SheetError
	if !errors.As(err, &sheetErr) || sheetErr.Position != 2 {
		t.Errorf("short shares: error = %v, want the position of the second sheet", err)
	}
}

func TestRestoreSecret_RefusesTheSameSheetTwice(t *testing.T) {
	t.Parallel()
	kit := newKit(t, 0x21, abandonWords(t))
	_, err := identity.RestoreSecret([]identity.Sheet{kit.Sheets[1], kit.Sheets[1]})
	if !errors.Is(err, identity.ErrSheetInvalid) {
		t.Errorf("error = %v, want ErrSheetInvalid", err)
	}
}

func TestRestoreSecret_RefusesSheetsOfTwoKits(t *testing.T) {
	t.Parallel()
	words := abandonWords(t)
	first := newKit(t, 0x21, words)
	second := newKit(t, 0x93, words)
	for _, sheets := range [][]identity.Sheet{
		{first.Sheets[0], second.Sheets[1]},
		{first.Sheets[0], first.Sheets[1], second.Sheets[2]},
	} {
		secret, err := identity.RestoreSecret(sheets)
		if !errors.Is(err, identity.ErrSheetInvalid) || !errors.Is(err, slip39.ErrMixedSets) {
			t.Fatalf("error = %v, want ErrSheetInvalid with ErrMixedSets", err)
		}
		var sheetErr *identity.SheetError
		if !errors.As(err, &sheetErr) || sheetErr.Position != len(sheets) {
			t.Errorf("error = %v, want the sheet at position %d", err, len(sheets))
		}
		if secret != (identity.RecoverySecret{}) {
			t.Error("a failed restore returned a secret")
		}
	}
}

func TestParseSheet_RefusesAChangedWordWithTheSLIP39Cause(t *testing.T) {
	t.Parallel()
	words := slices.Clone(newKit(t, 0x21, abandonWords(t)).Sheets[1].Words())
	words[4] = changedWord(words[4])
	_, err := identity.ParseSheet(words)
	if !errors.Is(err, identity.ErrSheetInvalid) {
		t.Fatalf("error = %v, want ErrSheetInvalid", err)
	}
	if !errors.Is(err, slip39.ErrChecksum) {
		t.Errorf("error %v does not keep the cause ErrChecksum", err)
	}
	if strings.Contains(err.Error(), words[4]) {
		t.Errorf("error %q echoes a word", err)
	}
}

func changedWord(word string) string {
	if word == "academic" {
		return "acid"
	}
	return "academic"
}

func TestParseSheet_RefusesWordsOfTheRecoveryList(t *testing.T) {
	t.Parallel()
	_, err := identity.ParseSheet(strings.Fields("abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about"))
	if !errors.Is(err, identity.ErrSheetInvalid) {
		t.Errorf("error = %v, want ErrSheetInvalid", err)
	}
}

func TestSheetAndSecret_PrintPlaceholdersWithoutWords(t *testing.T) {
	t.Parallel()
	words := abandonWords(t)
	kit := newKit(t, 0x21, words)
	secret := words.DeriveRecoverySecret()
	if secret.String() != "[recovery secret]" || secret.GoString() != secret.String() {
		t.Error("expected the recovery secret placeholder for both formats")
	}
	if kit.Sheets[0].String() != "[recovery sheet]" || kit.Sheets[0].GoString() != kit.Sheets[0].String() {
		t.Error("expected the recovery sheet placeholder for both formats")
	}
	for _, text := range []string{
		fmt.Sprintf("%v", kit.Sheets[0]), fmt.Sprintf("%+v", kit.Sheets[0]), fmt.Sprintf("%#v", kit.Sheets[0]),
		fmt.Sprintf("%v", secret), fmt.Sprintf("%+v", secret), fmt.Sprintf("%#v", secret),
	} {
		for _, word := range kit.Sheets[0].Words() {
			if strings.Contains(text, " "+word+" ") {
				t.Errorf("%q prints the word %q", text, word)
			}
		}
	}
}

func TestDeriveRecoverySecret_ReachesTheKeyOfTheWords(t *testing.T) {
	t.Parallel()
	words := abandonWords(t)
	viaSecret, err := words.DeriveRecoverySecret().DeriveRecoveryKey()
	if err != nil {
		t.Fatal(err)
	}
	direct := deriveRecovery(t, words)
	if !bytes.Equal(viaSecret.Public().Sign, direct.Public().Sign) || viaSecret.Public().Box != direct.Public().Box {
		t.Error("the secret of the words derives another recovery key than the words")
	}
}

func TestRestoreSecret_RestoresTheSecretOfAnyWords(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		entropy := rapid.SliceOfN(rapid.Byte(), 16, 16).Draw(t, "entropy")
		words, err := identity.NewRecoveryWords(bytes.NewReader(entropy))
		if err != nil {
			t.Fatal(err)
		}
		kit, err := identity.NewKit(io.LimitReader(kitStream{t}, 4096), words.DeriveRecoverySecret())
		if err != nil {
			t.Fatal(err)
		}
		picked := rapid.Permutation(kit.Sheets[:]).Draw(t, "order")[:2]
		secret, err := identity.RestoreSecret(picked)
		if err != nil {
			t.Fatal(err)
		}
		got, err := secret.DeriveRecoveryKey()
		if err != nil {
			t.Fatal(err)
		}
		restored, want := got.Public(), deriveRecovery(t, words).Public()
		if !bytes.Equal(restored.Sign, want.Sign) || restored.Box != want.Box {
			t.Fatal("two sheets restore another recovery key")
		}
	})
}
