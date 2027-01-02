package slip39_test

import (
	"bytes"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"testing/iotest"

	"pgregory.net/rapid"

	"github.com/jiva-studio/numen/libs/shared/identity/slip39"
)

func repeating(b byte) io.Reader {
	return iotest.OneByteReader(bytes.NewReader(bytes.Repeat([]byte{b}, 1<<16)))
}

type splitStream struct{ t *rapid.T }

func (s splitStream) Read(p []byte) (int, error) {
	return copy(p, rapid.SliceOfN(rapid.Byte(), len(p), len(p)).Draw(s.t, "stream")), nil
}

func drawStream(t *rapid.T, prefix []byte) io.Reader {
	return io.LimitReader(io.MultiReader(bytes.NewReader(prefix), splitStream{t}), 4096)
}

func mustSplit(tb testing.TB, random io.Reader, secret []byte, threshold, count int) []slip39.Share {
	tb.Helper()
	shares, err := slip39.Split(random, secret, threshold, count)
	if err != nil {
		tb.Fatalf("Split(%d bytes, %d of %d) error = %v", len(secret), threshold, count, err)
	}
	return shares
}

func mustCombine(tb testing.TB, shares []slip39.Share) []byte {
	tb.Helper()
	secret, err := slip39.Combine(shares, nil)
	if err != nil {
		tb.Fatalf("Combine error = %v", err)
	}
	return secret
}

func secretOf(size int) []byte {
	secret := make([]byte, size)
	for i := range secret {
		secret[i] = byte(i*7 + 1)
	}
	return secret
}

func TestSplit_WritesTheSharesOfTheFixedForm(t *testing.T) {
	t.Parallel()
	shares := mustSplit(t, repeating(0x5A), secretOf(32), 2, 3)
	if len(shares) != 3 {
		t.Fatalf("Split gave %d shares, want 3", len(shares))
	}
	for i, share := range shares {
		if int(share.MemberIndex) != i {
			t.Errorf("share %d has member index %d", i, share.MemberIndex)
		}
		if share.MemberThreshold != 2 || share.GroupThreshold != 1 || share.GroupCount != 1 || share.GroupIndex != 0 {
			t.Errorf("share %d: member threshold %d, group %d of %d at %d; want 2, 1 of 1 at 0", i, share.MemberThreshold, share.GroupThreshold, share.GroupCount, share.GroupIndex)
		}
		if !share.Extendable {
			t.Errorf("share %d is not extendable", i)
		}
		if share.IterationExponent != 1 {
			t.Errorf("share %d has iteration exponent %d, want 1", i, share.IterationExponent)
		}
		if share.Identifier != shares[0].Identifier {
			t.Errorf("share %d has another identifier", i)
		}
		if share.Identifier >= 1<<15 {
			t.Errorf("identifier %d does not fit 15 bits", share.Identifier)
		}
		if len(share.Value) != 32 {
			t.Errorf("share %d value has %d bytes, want 32", i, len(share.Value))
		}
		if got := len(share.Words()); got != 33 {
			t.Errorf("share %d has %d words, want 33", i, got)
		}
	}
}

func TestSplit_Writes20WordsForA128BitSecret(t *testing.T) {
	t.Parallel()
	for _, share := range mustSplit(t, repeating(1), secretOf(16), 2, 3) {
		if got := len(share.Words()); got != 20 {
			t.Errorf("a share of a 16-byte secret has %d words, want 20", got)
		}
	}
}

func cloneShares(shares []slip39.Share) []slip39.Share {
	copies := slices.Clone(shares)
	for i := range copies {
		copies[i].Value = slices.Clone(shares[i].Value)
	}
	return copies
}

func TestCombine_TwoOfThree(t *testing.T) {
	t.Parallel()
	secret := secretOf(32)
	original := mustSplit(t, repeating(0x33), secret, 2, 3)

	t.Run("RestoresTheSecretFromAnyTwoOfThree", func(t *testing.T) {
		t.Parallel()
		shares := cloneShares(original)
		for _, pair := range [][2]int{{0, 1}, {0, 2}, {1, 2}, {2, 1}} {
			got := mustCombine(t, []slip39.Share{shares[pair[0]], shares[pair[1]]})
			if !bytes.Equal(got, secret) {
				t.Errorf("shares %v restore %x, want %x", pair, got, secret)
			}
		}
	})

	t.Run("RefusesOneShareOfTwoOfThree", func(t *testing.T) {
		t.Parallel()
		shares := cloneShares(original)
		if _, err := slip39.Combine(shares[:1], nil); !errors.Is(err, slip39.ErrNotEnoughShares) {
			t.Errorf("error = %v, want ErrNotEnoughShares", err)
		}
		if _, err := slip39.Combine(nil, nil); err == nil {
			t.Error("no shares restore a secret")
		}
	})

	t.Run("RefusesTheSameShareTwice", func(t *testing.T) {
		t.Parallel()
		shares := cloneShares(original)
		_, err := slip39.Combine([]slip39.Share{shares[1], shares[1]}, nil)
		if !errors.Is(err, slip39.ErrDuplicateMember) {
			t.Errorf("error = %v, want ErrDuplicateMember", err)
		}
	})

	t.Run("RefusesAShareWithAChangedValueByDigest", func(t *testing.T) {
		t.Parallel()
		shares := cloneShares(original)
		changed := shares[1]
		changed.Value[0] ^= 0x01
		if _, err := slip39.Combine([]slip39.Share{shares[0], changed}, nil); !errors.Is(err, slip39.ErrDigest) {
			t.Errorf("error = %v, want ErrDigest", err)
		}
	})

	t.Run("UsesThePassphrase", func(t *testing.T) {
		t.Parallel()
		shares := cloneShares(original)
		got, err := slip39.Combine(shares[:2], []byte("other"))
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Equal(got, secret) {
			t.Error("another passphrase restores the secret")
		}
	})
}

func TestCombine_RefusesSharesOfTwoSplits(t *testing.T) {
	t.Parallel()
	secret := secretOf(32)
	first := mustSplit(t, repeating(0x11), secret, 2, 3)
	second := mustSplit(t, repeating(0x22), secret, 2, 3)
	_, err := slip39.Combine([]slip39.Share{first[0], second[1]}, nil)
	if !errors.Is(err, slip39.ErrMixedSets) {
		t.Errorf("error = %v, want ErrMixedSets", err)
	}
}

func TestSplit_IsDeterministicForOneRandomStream(t *testing.T) {
	t.Parallel()
	first := mustSplit(t, repeating(0x77), secretOf(32), 2, 3)
	second := mustSplit(t, repeating(0x77), secretOf(32), 2, 3)
	for i := range first {
		if strings.Join(first[i].Words(), " ") != strings.Join(second[i].Words(), " ") {
			t.Errorf("share %d differs between two splits of one stream", i)
		}
	}
}

func TestSplit_DoesNotLeakTheSecretInAValue(t *testing.T) {
	t.Parallel()
	for _, secret := range [][]byte{secretOf(32), make([]byte, 32), make([]byte, 16)} {
		for i, share := range mustSplit(t, repeating(0x44), secret, 2, 3) {
			if bytes.Equal(share.Value, secret) {
				t.Errorf("share %d value equals the secret %x", i, secret)
			}
			if bytes.Equal(share.Value, make([]byte, len(share.Value))) {
				t.Errorf("share %d of the secret %x is all zero", i, secret)
			}
		}
	}
}

type failOnceReader struct {
	prefix []byte
	err    error
	failed bool
}

func (r *failOnceReader) Read(p []byte) (int, error) {
	if len(r.prefix) > 0 {
		n := copy(p, r.prefix)
		r.prefix = r.prefix[n:]
		return n, nil
	}
	if !r.failed {
		r.failed = true
		return 0, r.err
	}
	clear(p)
	return len(p), nil
}

func TestSplit_FailsWhenTheRandomSourceFails(t *testing.T) {
	t.Parallel()
	wantErr := errors.New("no entropy")
	if _, err := slip39.Split(iotest.ErrReader(wantErr), secretOf(32), 2, 3); !errors.Is(err, wantErr) {
		t.Errorf("error = %v, want %v", err, wantErr)
	}
	if _, err := slip39.Split(bytes.NewReader([]byte{1, 2, 3}), secretOf(32), 2, 3); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("error = %v, want io.ErrUnexpectedEOF", err)
	}
	reader := &failOnceReader{prefix: []byte{0x12, 0x34}, err: wantErr}
	if _, err := slip39.Split(reader, secretOf(32), 3, 4); !errors.Is(err, wantErr) {
		t.Errorf("threshold 3 error = %v, want %v", err, wantErr)
	}
}

func TestSplit_DerivesIdentifierFromFirstTwoRandomBytes(t *testing.T) {
	t.Parallel()
	shares := mustSplit(t, bytes.NewReader([]byte{0xAB, 0xCD}), secretOf(16), 1, 1)
	want := uint16(0x2BCD)
	if shares[0].Identifier != want {
		t.Errorf("Identifier = %#04x, want %#04x", shares[0].Identifier, want)
	}
}

func TestSplit_RefusesParametersOutsideTheRules(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name             string
		size             int
		threshold, count int
	}{
		{"secret of 15 bytes", 15, 2, 3},
		{"secret of 17 bytes", 17, 2, 3},
		{"secret of 14 bytes", 14, 2, 3},
		{"secret of 34 bytes", 34, 2, 3},
		{"empty secret", 0, 2, 3},
		{"threshold above count", 32, 4, 3},
		{"threshold zero", 32, 0, 3},
		{"count zero", 32, 1, 0},
		{"count 17", 32, 2, 17},
		{"threshold 1 of 3", 32, 1, 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if shares, err := slip39.Split(repeating(1), secretOf(tt.size), tt.threshold, tt.count); !errors.Is(err, slip39.ErrInvalidShare) {
				t.Errorf("Split gave %d shares, error = %v, want ErrInvalidShare", len(shares), err)
			}
		})
	}
}

func TestCombine_RefusesMismatchedSetMetadata(t *testing.T) {
	t.Parallel()
	shares := mustSplit(t, repeating(0x33), secretOf(16), 2, 3)

	t.Run("extendable differs", func(t *testing.T) {
		t.Parallel()
		other := shares[1]
		other.Extendable = !other.Extendable
		if _, err := slip39.Combine([]slip39.Share{shares[0], other}, nil); !errors.Is(err, slip39.ErrMixedSets) {
			t.Errorf("error = %v, want ErrMixedSets", err)
		}
	})

	t.Run("value length differs", func(t *testing.T) {
		t.Parallel()
		other := shares[1]
		other.Value = secretOf(32)
		if _, err := slip39.Combine([]slip39.Share{shares[0], other}, nil); !errors.Is(err, slip39.ErrMixedSets) {
			t.Errorf("error = %v, want ErrMixedSets", err)
		}
	})

	t.Run("member threshold differs", func(t *testing.T) {
		t.Parallel()
		other := shares[1]
		other.MemberThreshold = 3
		if _, err := slip39.Combine([]slip39.Share{shares[0], other}, nil); !errors.Is(err, slip39.ErrMixedSets) {
			t.Errorf("error = %v, want ErrMixedSets", err)
		}
	})
}

func TestCombine_RefusesTooManyMemberShares(t *testing.T) {
	t.Parallel()
	shares := mustSplit(t, repeating(0x33), secretOf(16), 2, 3)
	if _, err := slip39.Combine(shares, nil); !errors.Is(err, slip39.ErrInvalidShare) {
		t.Errorf("error = %v, want ErrInvalidShare", err)
	}
}

func TestCombine_RefusesWrongGroupCount(t *testing.T) {
	t.Parallel()
	base := slip39.Share{
		Identifier:        0x1234,
		Extendable:        true,
		IterationExponent: 1,
		GroupIndex:        0,
		GroupThreshold:    2,
		GroupCount:        2,
		MemberIndex:       0,
		MemberThreshold:   1,
		Value:             secretOf(16),
	}
	if _, err := slip39.Combine([]slip39.Share{base}, nil); !errors.Is(err, slip39.ErrNotEnoughShares) {
		t.Errorf("1 of 2 groups: error = %v, want ErrNotEnoughShares", err)
	}

	first := base
	first.GroupThreshold = 1
	second := first
	second.GroupIndex = 1
	if _, err := slip39.Combine([]slip39.Share{first, second}, nil); !errors.Is(err, slip39.ErrInvalidShare) {
		t.Errorf("2 groups for threshold 1: error = %v, want ErrInvalidShare", err)
	}
}

func TestCombine_RefusesCorruptedGroupDigest(t *testing.T) {
	t.Parallel()
	first := slip39.Share{
		Identifier:        0x1234,
		Extendable:        true,
		IterationExponent: 1,
		GroupIndex:        0,
		GroupThreshold:    2,
		GroupCount:        2,
		MemberIndex:       0,
		MemberThreshold:   1,
		Value:             secretOf(16),
	}
	second := first
	second.GroupIndex = 1
	second.Value = bytes.Repeat([]byte{0xAA}, 16)
	if _, err := slip39.Combine([]slip39.Share{first, second}, nil); !errors.Is(err, slip39.ErrDigest) {
		t.Errorf("error = %v, want ErrDigest", err)
	}
}

func TestCombine_RefusesAnEmptyShareValue(t *testing.T) {
	t.Parallel()
	share := slip39.Share{
		Extendable:      true,
		GroupThreshold:  1,
		GroupCount:      1,
		MemberThreshold: 1,
	}
	if _, err := slip39.Combine([]slip39.Share{share}, nil); err == nil {
		t.Error("Combine accepts an empty share value")
	}
}

func TestSplit_AcceptsOneOfOne(t *testing.T) {
	t.Parallel()
	secret := secretOf(16)
	shares := mustSplit(t, repeating(9), secret, 1, 1)
	if got := mustCombine(t, shares); !bytes.Equal(got, secret) {
		t.Errorf("Combine = %x, want %x", got, secret)
	}
}

func TestSplitAcceptsTheMaximumCount(t *testing.T) {
	t.Parallel()
	shares := mustSplit(t, repeating(9), secretOf(16), 2, 16)
	if len(shares) != 16 || shares[15].MemberThreshold != 2 || shares[15].MemberIndex != 15 {
		t.Fatalf("Split returned %d shares, want 16 indexed from 0 to 15 with threshold 2", len(shares))
	}
}

func TestCombine_RestoresTheSecretOfAnySplit(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		size := rapid.SampledFrom([]int{16, 32}).Draw(t, "size")
		secret := rapid.SliceOfN(rapid.Byte(), size, size).Draw(t, "secret")
		count := rapid.IntRange(2, 16).Draw(t, "count")
		threshold := rapid.IntRange(2, count).Draw(t, "threshold")
		shares, err := slip39.Split(drawStream(t, nil), secret, threshold, count)
		if err != nil {
			t.Fatalf("Split(%d of %d) error = %v", threshold, count, err)
		}
		picked := rapid.Permutation(shares).Draw(t, "order")[:threshold]
		got, err := slip39.Combine(picked, nil)
		if err != nil {
			t.Fatalf("Combine of %d shares error = %v", threshold, err)
		}
		if !bytes.Equal(got, secret) {
			t.Fatalf("Combine = %x, want %x", got, secret)
		}
		if _, err := slip39.Combine(picked[:threshold-1], nil); !errors.Is(err, slip39.ErrNotEnoughShares) {
			t.Fatalf("Combine of %d shares error = %v, want ErrNotEnoughShares", threshold-1, err)
		}
	})
}

func TestParseShare_ReadsTheWordsOfAnyShare(t *testing.T) {
	t.Parallel()
	list := readWordList(t)
	rapid.Check(t, func(t *rapid.T) {
		size := rapid.SampledFrom([]int{16, 32}).Draw(t, "size")
		share := slip39.Share{
			Identifier:        rapid.Uint16Range(0, 0x7fff).Draw(t, "identifier"),
			Extendable:        true,
			IterationExponent: 1,
			GroupThreshold:    1,
			GroupCount:        1,
			MemberIndex:       rapid.Uint8Range(0, 2).Draw(t, "member"),
			MemberThreshold:   2,
			Value:             rapid.SliceOfN(rapid.Byte(), size, size).Draw(t, "value"),
		}
		words := share.Words()
		parsed, err := slip39.ParseShare(words)
		if err != nil {
			t.Fatalf("the words of a share do not parse: %v", err)
		}
		if !bytes.Equal(parsed.Value, share.Value) || parsed.MemberIndex != share.MemberIndex || parsed.Identifier != share.Identifier {
			t.Fatal("the parsed share differs")
		}
		at := rapid.IntRange(0, len(words)-1).Draw(t, "position")
		other := rapid.SampledFrom(list).Filter(func(word string) bool { return word != words[at] }).Draw(t, "other")
		broken := slices.Clone(words)
		broken[at] = other
		if _, err := slip39.ParseShare(broken); !errors.Is(err, slip39.ErrChecksum) {
			t.Fatalf("one changed word: error = %v, want ErrChecksum", err)
		}
	})
}

func TestSplit_SeparatesTwoSplitsOfOneSecret(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		secret := rapid.SliceOfN(rapid.Byte(), 32, 32).Draw(t, "secret")
		prefix := rapid.SliceOfN(rapid.Byte(), 64, 64)
		a := prefix.Draw(t, "first prefix")
		b := prefix.Filter(func(b []byte) bool { return !bytes.Equal(a, b) }).Draw(t, "second prefix")
		first, err := slip39.Split(drawStream(t, a), secret, 2, 3)
		if err != nil {
			t.Fatal(err)
		}
		second, err := slip39.Split(drawStream(t, b), secret, 2, 3)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Equal(first[0].Value, second[0].Value) {
			t.Fatal("two splits of one secret have one value")
		}
	})
}
