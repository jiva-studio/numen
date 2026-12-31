package identity

import (
	"crypto/ed25519"
	"errors"
	"strings"
	"testing"
)

// The size check takes the byte count of each prefix, including the lengths of the entries and the entry count.
func createSizedChain(t *testing.T, count, size int, isRecovery bool) Chain {
	t.Helper()
	root := make(ed25519.PublicKey, ed25519.PublicKeySize)
	device := make(ed25519.PublicKey, ed25519.PublicKeySize)
	device[0] = 1
	entries := make(entryLog, count)
	entries[0] = Entry{Kind: KindGenesis, Signer: root, Genesis: &Genesis{Recovery: RecoveryPublicKey{Sign: root}}}
	for i := 1; i < count; i++ {
		entries[i] = Entry{Kind: KindAddDevice, Signer: device, AddDevice: &AddDevice{}}
	}
	if isRecovery {
		entries[count-1].Signer = root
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
				chain := createSizedChain(t, 800, size, test.isRecovery)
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
		chain := createSizedChain(t, 800, size, false)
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
