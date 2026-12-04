package identity

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"fmt"
	"slices"
	"time"
)

// entryLog is the entries of a chain in order: it encodes, hashes and signs each entry and checks it against the entry before.
type entryLog []Entry

// appendSigned returns a copy of the log with the entry linked to the last one, dated no earlier than it, and signed by the signer.
func (l entryLog) appendSigned(by Signer, entry Entry, at time.Time) entryLog {
	last := l[len(l)-1]
	entry.Seq = last.Seq + 1
	entry.Prev = l.getHash(len(l) - 1)
	entry.Time = getEntryTime(at, last)
	entry.Signer = slices.Clone(by.SignerKey())
	next := append(slices.Clone(l), entry)
	next.sign(len(next)-1, by)
	return next
}

func (l entryLog) sign(i int, by Signer) {
	copy(l[i].Signature[:], by.signEntry(l.getSignedMessage(i)))
}

func (l entryLog) getSignedMessage(i int) []byte {
	message := append([]byte(labelChainEntry), 0)
	return append(message, l.getBody(i)...)
}

func (l entryLog) encode(i int) []byte {
	return append(l.getBody(i), l[i].Signature[:]...)
}

func (l entryLog) getHash(i int) [32]byte { return sha256.Sum256(l.encode(i)) }

func (l entryLog) getMark(length int) Mark {
	head := l.getHash(length - 1)
	return Mark{Length: length, Head: [markHeadSize]byte(head[:markHeadSize])}
}

// getKeyChange returns the keys of the next epoch that the entry at i starts: the revoke of a device or a rotation; nil for any other entry.
func (l entryLog) getKeyChange(i int) *Revoke {
	if l[i].Kind == KindRevokeDevice || l[i].Kind == KindRotateKeys {
		return l[i].Revoke
	}
	return nil
}

func (l entryLog) hasValidSignature(i int) bool {
	entry := l[i]
	return len(entry.Signer) == ed25519.PublicKeySize && ed25519.Verify(entry.Signer, l.getSignedMessage(i), entry.Signature[:])
}

func (l entryLog) checkLink(i int) error {
	var want [32]byte
	if i > 0 {
		want = l.getHash(i - 1)
	}
	if l[i].Seq != uint64(i) || l[i].Prev != want {
		return fmt.Errorf("%w: entry %d", ErrBrokenLink, i)
	}
	return nil
}

func (l entryLog) verifyGenesis() (ed25519.PublicKey, error) {
	entry := l[0]
	if entry.Genesis == nil || !bytes.Equal(entry.Signer, entry.Genesis.Recovery.Sign) {
		return nil, fmt.Errorf("%w: the genesis is not signed by its recovery key", ErrMalformed)
	}
	if !l.hasValidSignature(0) {
		return nil, fmt.Errorf("%w: entry 0", ErrBadSignature)
	}
	if err := checkBoxPublicKey(entry.Genesis.Recovery.Box); err != nil {
		return nil, fmt.Errorf("entry 0: %w", err)
	}
	return entry.Genesis.Recovery.Sign, nil
}

// verify checks the entry at i against the devices the entries before it list; the genesis sets those devices up.
func (l entryLog) verify(i int, state *deviceSet) error {
	entry := l[i]
	if (i == 0) != (entry.Kind == KindGenesis) {
		return fmt.Errorf("%w: entry %d has kind %d", ErrMalformed, i, entry.Kind)
	}
	if err := l.checkLink(i); err != nil {
		return err
	}
	if i == 0 {
		root, err := l.verifyGenesis()
		if err != nil {
			return err
		}
		*state = newDeviceSet(root)
		return nil
	}
	if entry.Time.Before(l[i-1].Time) {
		return fmt.Errorf("%w: entry %d is older than the entry before", ErrEntryTime, i)
	}
	if !state.isSigner(entry.Signer) {
		return fmt.Errorf("%w: entry %d", ErrUnknownSigner, i)
	}
	if !l.hasValidSignature(i) {
		return fmt.Errorf("%w: entry %d", ErrBadSignature, i)
	}
	return state.verify(entry, i)
}
