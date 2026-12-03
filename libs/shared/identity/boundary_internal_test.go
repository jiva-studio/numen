package identity

import (
	"errors"
	"testing"
)

func TestVerify_RefusesSignedBoundariesThatAreNotStrictlyAscendingByLog(t *testing.T) {
	t.Parallel()
	f := newForgery(t)
	catalog := LogPosition{Log: []byte{0x01}, Version: 5, Hash: [32]byte{0xa7}}
	share := LogPosition{Log: []byte{0x02, 0x5c}, Version: 3, Hash: [32]byte{0xb8}}
	cases := map[string][]LogPosition{
		"another order":      {share, catalog},
		"the same log twice": {catalog, catalog},
	}
	for name, boundaries := range cases {
		chain := f.resign(func(e *Entry) { e.Revoke.Boundaries = boundaries })
		if err := chain.Verify(); !errors.Is(err, ErrMalformed) {
			t.Errorf("%s: error = %v, want ErrMalformed", name, err)
		}
	}
}

func TestVerify_AcceptsSignedBoundariesInAscendingOrder(t *testing.T) {
	t.Parallel()
	f := newForgery(t)
	boundaries := []LogPosition{
		{Log: []byte{0x01}, Version: 5, Hash: [32]byte{0xa7}},
		{Log: []byte{0x02, 0x5c}, Version: 3, Hash: [32]byte{0xb8}},
	}
	chain := f.resign(func(e *Entry) { e.Revoke.Boundaries = boundaries })
	if err := chain.Verify(); err != nil {
		t.Errorf("Verify() = %v", err)
	}
}
