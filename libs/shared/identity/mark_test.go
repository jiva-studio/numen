package identity_test

import (
	"crypto/rand"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/identity"
)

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
