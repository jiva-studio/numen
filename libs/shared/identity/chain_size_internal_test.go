package identity

import (
	"crypto/ed25519"
	"errors"
	"strings"
	"testing"
)

func createSizedChain(t *testing.T, size int, isRecovery bool) Chain {
	t.Helper()
	const count = 900
	root := make(ed25519.PublicKey, ed25519.PublicKeySize)
	signer := make(ed25519.PublicKey, ed25519.PublicKeySize)
	if !isRecovery {
		signer[0] = 1
	}
	entries := make(entryLog, count)
	entries[0] = Entry{Kind: KindGenesis, Signer: root, Genesis: &Genesis{Recovery: RecoveryPublicKey{Sign: root}}}
	for i := 1; i < count; i++ {
		entries[i] = Entry{Kind: KindAddDevice, Signer: signer, AddDevice: &AddDevice{}}
	}
	chain := Chain{entries: entries}
	// Each name is shorter than 128 bytes, so padding leaves its encoded length one byte wide.
	remaining := size - len(chain.Bytes())
	for i := 1; i < count && remaining > 0; i++ {
		length := min(maxDeviceName, remaining)
		entries[i].AddDevice.Name = strings.Repeat("a", length)
		remaining -= length
	}
	if got := len(chain.Bytes()); got != size {
		t.Fatalf("encoded size = %d, want %d", got, size)
	}
	return chain
}

func TestChainSizeIncludesTheEncodedCountAtEachLimit(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name       string
		limit      int
		isRecovery bool
	}{
		{"device", MaxChainBytes - RecoveryReserveBytes, false},
		{"recovery", MaxChainBytes, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			for _, size := range []int{test.limit - 1, test.limit, test.limit + 1} {
				chain := createSizedChain(t, size, test.isRecovery)
				err := chain.checkSize()
				if size <= test.limit && err != nil {
					t.Errorf("size %d: %v", size, err)
				}
				if size > test.limit && !errors.Is(err, ErrChainTooLong) {
					t.Errorf("size %d: got %v, want ErrChainTooLong", size, err)
				}
			}
		})
	}
}

func TestRecoveryEntryPreservesTheSizeLimitOfTheDevicePrefix(t *testing.T) {
	t.Parallel()
	limit := MaxChainBytes - RecoveryReserveBytes
	for _, size := range []int{limit, limit + 1} {
		chain := createSizedChain(t, size, false)
		chain.entries = append(chain.entries, Entry{Kind: KindAddDevice, Signer: chain.Root().Sign, AddDevice: &AddDevice{}})
		err := chain.checkSize()
		if size == limit && err != nil {
			t.Errorf("prefix at the limit: %v", err)
		}
		if size > limit && !errors.Is(err, ErrChainTooLong) {
			t.Errorf("oversized prefix: got %v, want ErrChainTooLong", err)
		}
	}
}

func TestChainSizeIncludesTheCountAtTheFirstLengthTransition(t *testing.T) {
	t.Parallel()
	const count = 128
	entries := make(entryLog, count)
	entries[0] = Entry{Kind: KindGenesis, Genesis: &Genesis{}}
	for i := 1; i < count; i++ {
		entries[i] = Entry{Kind: KindAddDevice, Signer: []byte{1}, AddDevice: &AddDevice{}}
	}
	entries[1] = Entry{Kind: KindRotateKeys, Revoke: &Revoke{}}
	chain := Chain{entries: entries}
	limit := MaxChainBytes - RecoveryReserveBytes
	// Both encoded lengths occupy three bytes throughout the padding adjustment.
	const initialSize = 1 << 16
	for _, size := range []int{limit, limit + 1} {
		entries[1].Revoke.PreviousKeys = make([]byte, initialSize)
		padding := size - len(chain.Bytes())
		entries[1].Revoke.PreviousKeys = make([]byte, initialSize+padding)
		if got := len(chain.Bytes()); got != size {
			t.Fatalf("encoded size = %d, want %d", got, size)
		}
		err := chain.checkSize()
		if size == limit && err != nil || size > limit && !errors.Is(err, ErrChainTooLong) {
			t.Errorf("size %d: error = %v", size, err)
		}
	}
}
