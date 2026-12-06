package share_test

import (
	"bytes"
	"crypto/rand"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/syncformat"
)

// sealedLog is a share log of one owner and the reader under test, whose seal the server serves beside the entries.
type sealedLog struct {
	owner   person
	reader  person
	other   person
	keys    [][32]byte
	entries []*share.LogEntry
}

func newSealedLog(t *testing.T) *sealedLog {
	t.Helper()
	l := &sealedLog{owner: newPerson(t), reader: newPerson(t), other: newPerson(t), keys: [][32]byte{newKey(1)}}
	l.append(t, &share.LogEntry{Kind: share.LogCreate, VaultID: bytes.Repeat([]byte{5}, 16)})
	l.append(t, &share.LogEntry{Kind: share.LogAddReader, SubjectKey: l.reader.chain.Root().Sign})
	l.append(t, &share.LogEntry{Kind: share.LogAddReader, SubjectKey: l.other.chain.Root().Sign})
	l.startEpoch(t, share.LogRotate, nil)
	l.startEpoch(t, share.LogRemoveReader, l.other.chain.Root().Sign)
	return l
}

func (l *sealedLog) startEpoch(t *testing.T, kind share.LogKind, subject []byte) {
	t.Helper()
	epoch := checkedint.ClampUint32(len(l.keys))
	l.keys = append(l.keys, newKey(byte((epoch+1)&0xff)))
	previous, err := syncformat.New().SealPreviousKey(rand.Reader, l.keys[epoch], l.keys[epoch-1], getLogShareID(), epoch)
	if err != nil {
		t.Fatal(err)
	}
	l.append(t, &share.LogEntry{Kind: kind, Epoch: epoch, SubjectKey: subject, PrevKeySeal: previous})
}

func (l *sealedLog) append(t *testing.T, entry *share.LogEntry) {
	t.Helper()
	if len(l.entries) > 0 {
		last := l.entries[len(l.entries)-1]
		id := (cloud.ShareFormat{}).GetEntryID(last)
		entry.PrevHash = id[:]
		if entry.Kind != share.LogRemoveReader && entry.Kind != share.LogRotate {
			entry.Epoch = last.Epoch
		}
	}
	entry.ShareRootID, entry.Version = getLogShareID(), uint64(len(l.entries))+1
	key := l.keys[entry.Epoch]
	if entry.Kind == share.LogCreate || entry.Kind == share.LogRemoveReader || entry.Kind == share.LogRotate {
		commitment := share.GetKeyCommitment(key, getLogShareID(), entry.Epoch)
		entry.KeyCommitment = commitment[:]
	}
	body, err := syncformat.New().SealBody(rand.Reader, key, getLogShareID(), entry.Epoch, share.Body{Name: "Food"})
	if err != nil {
		t.Fatal(err)
	}
	entry.OwnerBody, entry.ShareBody = []byte("owner body"), body
	w := &world{owner: l.owner}
	w.sign(entry, l.owner.device)
	l.entries = append(l.entries, entry)
}

func (l *sealedLog) seal(t *testing.T, epoch uint32, key [32]byte) *share.ReaderSeal {
	t.Helper()
	sealed, err := share.SealToReader(rand.Reader, l.reader.chain.GetKeyHistory().AccountBoxKey(), getLogShareID(), l.reader.chain.Root().Sign, epoch, key)
	if err != nil {
		t.Fatal(err)
	}
	return &share.ReaderSeal{Epoch: epoch, Sealed: sealed}
}

func (l *sealedLog) rules(t *testing.T) share.Rules {
	t.Helper()
	return (&world{owner: l.owner, reader: l.reader}).rules(t)
}

func (l *sealedLog) follow(t *testing.T, from share.Position, entries []*share.LogEntry, seal *share.ReaderSeal) (share.Position, error) {
	t.Helper()
	follower := share.NewFollower(l.rules(t), from)
	err := follower.Follow(t.Context(), entries, seal)
	return follower.GetPosition(), err
}

func TestFollower_ReadsTheKeyOfTheLastEpochFromTheSealAndWalksBackToEveryOlderKey(t *testing.T) {
	l := newSealedLog(t)

	position, err := l.follow(t, share.Position{}, l.entries, l.seal(t, 2, l.keys[2]))

	if err != nil {
		t.Fatal(err)
	}
	if !position.IsActive || position.Version != 5 || position.Epoch != 2 || position.Name != "Food" {
		t.Errorf("position = %+v, want active at version 5 and epoch 2 with the name Food", position)
	}
	for epoch, want := range l.keys {
		if got, ok := position.Keys.Get(uint32(epoch)); !ok || got != want {
			t.Errorf("key of epoch %d = %x (%v), want %x", epoch, got, ok, want)
		}
	}
	if !bytes.Equal(position.Commitment, l.entries[4].KeyCommitment) {
		t.Errorf("commitment = %x, want the commitment of the entry that started epoch 2", position.Commitment)
	}
}

func TestFollower_RefusesASealThatDoesNotOpenToTheCommittedKey(t *testing.T) {
	l := newSealedLog(t)

	position, err := l.follow(t, share.Position{}, l.entries, l.seal(t, 2, newKey(99)))

	if !errors.Is(err, share.ErrDamagedLog) {
		t.Errorf("error = %v, want ErrDamagedLog for a seal of a key the owner did not commit to", err)
	}
	if got, ok := position.Keys.Get(2); ok && got == newKey(99) {
		t.Error("the reader took the key of a forged seal")
	}
}

func TestFollower_RefusesASealOfAnotherEpochThanTheLastEntry(t *testing.T) {
	for name, seal := range map[string]func(l *sealedLog) *share.ReaderSeal{
		"the seal of epoch 1":                 func(l *sealedLog) *share.ReaderSeal { return l.seal(t, 1, l.keys[1]) },
		"the key of epoch 1 named as epoch 2": func(l *sealedLog) *share.ReaderSeal { s := l.seal(t, 1, l.keys[1]); s.Epoch = 2; return s },
		"the key of epoch 2 named as epoch 1": func(l *sealedLog) *share.ReaderSeal { s := l.seal(t, 2, l.keys[2]); s.Epoch = 1; return s },
		"a seal with a box that does not open": func(_ *sealedLog) *share.ReaderSeal {
			return &share.ReaderSeal{Epoch: 2, Sealed: bytes.Repeat([]byte{1}, 84)}
		},
	} {
		t.Run(name, func(t *testing.T) {
			l := newSealedLog(t)

			_, err := l.follow(t, share.Position{}, l.entries, seal(l))

			if !errors.Is(err, share.ErrDamagedLog) {
				t.Errorf("error = %v, want ErrDamagedLog", err)
			}
		})
	}
}

func TestFollower_RefusesAnActiveReaderWithNoSealForTheKeyOfItsEpoch(t *testing.T) {
	l := newSealedLog(t)

	_, err := l.follow(t, share.Position{}, l.entries, nil)

	if !errors.Is(err, share.ErrDamagedLog) {
		t.Errorf("error = %v, want ErrDamagedLog for an active reader the server gave no seal", err)
	}
}

func TestFollower_NeedsNoSealWhenTheKeyOfTheEpochIsKnown(t *testing.T) {
	l := newSealedLog(t)
	first, err := l.follow(t, share.Position{}, l.entries, l.seal(t, 2, l.keys[2]))
	if err != nil {
		t.Fatal(err)
	}
	l.append(t, &share.LogEntry{Kind: share.LogUpdate})

	next, err := l.follow(t, first, l.entries[5:], nil)

	if err != nil || next.Version != 6 || !next.IsActive {
		t.Errorf("position = %+v, error = %v, want version 6 followed without a seal", next, err)
	}
}

func TestFollower_OpensTheSealOfANewEpochFromAStoredPosition(t *testing.T) {
	l := newSealedLog(t)
	first, err := l.follow(t, share.Position{}, l.entries[:4], l.seal(t, 1, l.keys[1]))
	if err != nil {
		t.Fatal(err)
	}

	next, err := l.follow(t, first, l.entries[4:], l.seal(t, 2, l.keys[2]))

	if err != nil {
		t.Fatal(err)
	}
	if got, ok := next.Keys.Get(2); !ok || got != l.keys[2] {
		t.Errorf("key of epoch 2 = %x (%v), want %x", got, ok, l.keys[2])
	}
	if !bytes.Equal(next.Commitment, l.entries[4].KeyCommitment) {
		t.Errorf("commitment = %x, want the commitment of epoch 2", next.Commitment)
	}
}

func TestFollower_ChecksASealServedWithNoNewEntryAgainstTheStoredCommitment(t *testing.T) {
	l := newSealedLog(t)
	first, err := l.follow(t, share.Position{}, l.entries[:4], l.seal(t, 1, l.keys[1]))
	if err != nil {
		t.Fatal(err)
	}
	stored := first
	stored.Version, stored.HeadID, stored.Epoch = 5, (cloud.ShareFormat{}).GetEntryID(l.entries[4]), 2
	stored.Commitment = l.entries[4].KeyCommitment

	taken, err := l.follow(t, stored, nil, l.seal(t, 2, l.keys[2]))
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := taken.Keys.Get(2); !ok || got != l.keys[2] {
		t.Errorf("key of epoch 2 = %x (%v), want %x", got, ok, l.keys[2])
	}
	if _, err := l.follow(t, stored, nil, l.seal(t, 2, newKey(99))); !errors.Is(err, share.ErrDamagedLog) {
		t.Errorf("a forged seal against the stored commitment: error = %v, want ErrDamagedLog", err)
	}
}

func TestFollower_IgnoresTheSealOfTheEpochThatRemovedTheReader(t *testing.T) {
	l := newSealedLog(t)
	l.startEpoch(t, share.LogRemoveReader, l.reader.chain.Root().Sign)

	position, err := l.follow(t, share.Position{}, l.entries, l.seal(t, 3, l.keys[3]))

	if err != nil {
		t.Fatal(err)
	}
	if position.IsActive || !position.IsEnded {
		t.Errorf("position = %+v, want ended", position)
	}
	if _, ok := position.Keys.Get(3); ok {
		t.Error("the removed reader holds the key of the epoch that started with its removal")
	}
}

func TestFollower_OpensTheSealOfAReaderThatJoinedAfterManyEpochs(t *testing.T) {
	l := &sealedLog{owner: newPerson(t), reader: newPerson(t), other: newPerson(t), keys: [][32]byte{newKey(1)}}
	l.append(t, &share.LogEntry{Kind: share.LogCreate, VaultID: bytes.Repeat([]byte{5}, 16)})
	for range 30 {
		l.append(t, &share.LogEntry{Kind: share.LogAddReader, SubjectKey: l.other.chain.Root().Sign})
		l.startEpoch(t, share.LogRemoveReader, l.other.chain.Root().Sign)
	}
	l.append(t, &share.LogEntry{Kind: share.LogAddReader, SubjectKey: l.reader.chain.Root().Sign})

	position, err := l.follow(t, share.Position{}, l.entries, l.seal(t, 30, l.keys[30]))

	if err != nil {
		t.Fatal(err)
	}
	for epoch, want := range l.keys {
		if got, ok := position.Keys.Get(uint32(epoch)); !ok || got != want {
			t.Errorf("key of epoch %d = %x (%v), want %x", epoch, got, ok, want)
		}
	}
}
