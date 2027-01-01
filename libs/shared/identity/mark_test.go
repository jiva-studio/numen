package identity_test

import (
	"crypto/rand"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/identity"
)

func TestEmptyChainHasNoMark(t *testing.T) {
	t.Parallel()
	var chain identity.Chain
	if !chain.GetMark().IsZero() || chain.HasMark(identity.Mark{}) {
		t.Fatal("the empty chain must have no mark")
	}
}

func TestGenesisMarkIsPresentInTheChainAndItsExtension(t *testing.T) {
	t.Parallel()
	a := newChain(t)
	mark := a.chain.GetMark()
	if mark.IsZero() || mark.Length != 1 || !a.chain.HasMark(mark) {
		t.Fatalf("genesis mark: %v", mark)
	}
	extended, err := appended(a.chain, a.recovery, newDeviceOf(t).Public(), "Phone", epoch())
	if err != nil {
		t.Fatal(err)
	}
	if !extended.HasMark(mark) {
		t.Fatal("the extension lost its genesis mark")
	}
}

func TestChainRejectsMarksOutsideItsLength(t *testing.T) {
	t.Parallel()
	chain := newTeam(t).chain
	mark := chain.GetMark()
	for _, length := range []int{-1, 0, chain.Len() + 1} {
		mark.Length = length
		if chain.HasMark(mark) {
			t.Errorf("accepted a mark at length %d", length)
		}
	}
}

func TestParseMarkRequiresAPositiveLengthAndSixteenBytes(t *testing.T) {
	t.Parallel()
	const head = "3FA912C077B13FA912C077B13FA912C0"
	for _, text := range []string{
		"0-" + head, "-1-" + head, "x-" + head, head, "1-" + head + "00",
		"1-" + head + "zz", "1-" + head + "f",
		"1-" + head + "z", "1-" + head[:31] + "z",
		strings.Repeat("9", 32) + "-" + head,
	} {
		if _, err := identity.ParseMark(text); !errors.Is(err, identity.ErrMalformed) {
			t.Errorf("ParseMark(%q) = %v, want ErrMalformed", text, err)
		}
	}
	mark, err := identity.ParseMark(" 1 - " + strings.ToLower(head))
	if err != nil || mark.String() != "1-"+head {
		t.Fatalf("first mark: %v, %v", mark, err)
	}
}

func TestChainMark_HasAtLeastSixteenBytesOfTheHash(t *testing.T) {
	t.Parallel()
	m := newTeam(t)

	text := m.chain.GetMark().String()

	_, head, _ := strings.Cut(text, "-")
	if len(head) < 32 {
		t.Errorf("the mark %q has %d hex digits of hash, want at least 32", text, len(head))
	}
}

func TestParseMark_RefusesAMarkWithAShortHead(t *testing.T) {
	t.Parallel()

	_, err := identity.ParseMark("3-3FA912C077B1")

	if !errors.Is(err, identity.ErrMalformed) {
		t.Errorf("ParseMark of a 6-byte head = %v, want ErrMalformed", err)
	}
}

func TestChainMark_IsContainedByTheChainItWasTakenFromAndByItsExtensionsOnly(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	mark := m.chain.GetMark()
	longer, _, err := m.chain.RotateKeys(m.recovery, m.keys, rand.Reader, epoch().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	other := newTeam(t)
	shorter, err := identity.ParseChain(m.chain.Bytes())
	if err != nil {
		t.Fatal(err)
	}

	if !m.chain.HasMark(mark) || !longer.HasMark(mark) {
		t.Error("the chain or its extension does not contain its own mark")
	}
	if other.chain.HasMark(mark) {
		t.Error("another history contains the mark")
	}
	if mark.Length != shorter.Len() || shorter.Len() >= longer.Len() {
		t.Errorf("mark length = %d, chain = %d, longer = %d", mark.Length, shorter.Len(), longer.Len())
	}
	parsed, err := identity.ParseMark(" " + mark.String() + " ")
	if err != nil || parsed != mark {
		t.Errorf("ParseMark(%q) = %v, %v", mark.String(), parsed, err)
	}
	if _, err := identity.ParseMark("7-xyz"); !errors.Is(err, identity.ErrMalformed) {
		t.Errorf("ParseMark of a bad text = %v, want ErrMalformed", err)
	}
}
