package share_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/trust"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/syncformat"
)

func getLogShareID() []byte { return bytes.Repeat([]byte{7}, 16) }

type person struct {
	keys   identity.AccountKeys
	root   identity.RecoveryKey
	device identity.DeviceKey
	chain  identity.Chain
}

func newPerson(t *testing.T) person {
	t.Helper()
	words, err := identity.NewRecoveryWords(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	root, err := words.DeriveRecoveryKey()
	if err != nil {
		t.Fatal(err)
	}
	keys, err := identity.NewAccountKeys(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	device, err := identity.NewDeviceKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, time.November, 23, 12, 0, 0, 0, time.UTC)
	chain, err := identity.NewChain(root, keys, at)
	if err != nil {
		t.Fatal(err)
	}
	if chain, err = chain.AppendDevice(root, device.Public(), "laptop", at); err != nil {
		t.Fatal(err)
	}
	return person{keys: keys, root: root, device: device, chain: chain}
}

// world is a share log of one owner with one reader, entry by entry as the owner makes them.
type world struct {
	owner   person
	reader  person
	entries []*share.LogEntry
	keys    [][32]byte
}

func newWorld(t *testing.T) *world {
	t.Helper()
	w := &world{owner: newPerson(t), reader: newPerson(t)}
	w.keys = append(w.keys, newKey(1))
	w.append(t, &share.LogEntry{Kind: share.LogCreate, VaultID: bytes.Repeat([]byte{5}, 16)})
	w.append(t, &share.LogEntry{Kind: share.LogAddReader, SubjectKey: w.reader.chain.Root().Sign})
	w.keys = append(w.keys, newKey(2))
	previous, err := syncformat.New().SealPreviousKey(rand.Reader, w.keys[1], w.keys[0], getLogShareID(), 1)
	if err != nil {
		t.Fatal(err)
	}
	w.append(t, &share.LogEntry{Kind: share.LogRotate, Epoch: 1, PrevKeySeal: previous})
	return w
}

func (w *world) seal(t *testing.T, epoch uint32) *share.ReaderSeal {
	t.Helper()
	root := w.reader.chain.Root().Sign
	sealed, err := share.SealToReader(rand.Reader, w.reader.chain.GetKeyHistory().AccountBoxKey(), getLogShareID(), root, epoch, w.keys[epoch])
	if err != nil {
		t.Fatal(err)
	}
	return &share.ReaderSeal{Epoch: epoch, Sealed: sealed}
}

func (w *world) append(t *testing.T, entry *share.LogEntry) {
	t.Helper()
	entry.ShareRootID, entry.Version = getLogShareID(), uint64(len(w.entries))+1
	if len(w.entries) > 0 {
		id := (cloud.ShareFormat{}).GetEntryID(w.entries[len(w.entries)-1])
		entry.PrevHash = id[:]
	}
	key := w.keys[entry.Epoch]
	if entry.Kind == share.LogCreate || entry.Kind == share.LogRemoveReader || entry.Kind == share.LogRotate {
		commitment := share.GetKeyCommitment(key, getLogShareID(), entry.Epoch)
		entry.KeyCommitment = commitment[:]
	}
	body, err := syncformat.New().SealBody(rand.Reader, key, getLogShareID(), entry.Epoch, share.Body{Name: "Food"})
	if err != nil {
		t.Fatal(err)
	}
	entry.OwnerBody, entry.ShareBody = []byte("owner body"), body
	w.sign(entry, w.owner.device)
	w.entries = append(w.entries, entry)
}

func (w *world) sign(entry *share.LogEntry, device identity.DeviceKey) {
	entry.AuthorKey = device.Public().Sign
	signature := device.SignForPlugin(accountprotocol.SignInPluginID, (cloud.ShareFormat{}).GetEntryMessage(entry))
	entry.Signature = signature[:]
}

func (w *world) rules(t *testing.T) share.Rules {
	t.Helper()
	authors, err := trust.NewAuthors(w.owner.chain.Bytes(), w.owner.chain.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	open := func(_ context.Context, boxContext, sealed []byte) ([]byte, error) {
		return w.reader.keys.OpenSealedBox(accountprotocol.SignInPluginID, boxContext, sealed)
	}
	return share.Rules{ShareRootID: getLogShareID(), Reader: w.reader.chain.Root().Sign, Authors: authors, Open: open,
		Codec: syncformat.New(), Format: cloud.ShareFormat{}, LogID: syncprotocol.GetShareLogID(getLogShareID())}
}

func (w *world) getServedSeal(t *testing.T, entries []*share.LogEntry) *share.ReaderSeal {
	t.Helper()
	if len(entries) == 0 || int(entries[len(entries)-1].Epoch) >= len(w.keys) {
		return nil
	}
	return w.seal(t, entries[len(entries)-1].Epoch)
}

func (w *world) follow(t *testing.T, entries []*share.LogEntry) (share.Position, error) {
	t.Helper()
	follower := share.NewFollower(w.rules(t), share.Position{})
	err := follower.Follow(t.Context(), entries, w.getServedSeal(t, entries))
	return follower.GetPosition(), err
}

func clone(entries []*share.LogEntry) []*share.LogEntry {
	copied := make([]*share.LogEntry, len(entries))
	for i, entry := range entries {
		cloned := *entry
		copied[i] = &cloned
	}
	return copied
}

func TestFollower_ReadsEveryEpochKeyAndShareName(t *testing.T) {
	w := newWorld(t)

	position, err := w.follow(t, w.entries)

	if err != nil {
		t.Fatal(err)
	}
	if position.Version != 3 || position.Epoch != 1 || !position.IsActive || position.IsEnded || position.Name != "Food" ||
		!bytes.Equal(position.VaultID, bytes.Repeat([]byte{5}, 16)) {
		t.Errorf("position = %+v, want version 3, epoch 1, active, vault id and the name Food", position)
	}
	for epoch, want := range w.keys {
		if got, ok := position.Keys.Get(uint32(epoch)); !ok || got != want {
			t.Errorf("key of epoch %d = %x (%v), want %x", epoch, got, ok, want)
		}
	}
}

func newLateWorld(t *testing.T) *world {
	t.Helper()
	w := &world{owner: newPerson(t), reader: newPerson(t)}
	w.keys = [][32]byte{newKey(1), newKey(2)}
	w.append(t, &share.LogEntry{Kind: share.LogCreate, VaultID: bytes.Repeat([]byte{5}, 16)})
	previous, err := syncformat.New().SealPreviousKey(rand.Reader, w.keys[1], w.keys[0], getLogShareID(), 1)
	if err != nil {
		t.Fatal(err)
	}
	w.append(t, &share.LogEntry{Kind: share.LogRotate, Epoch: 1, PrevKeySeal: previous})
	w.append(t, &share.LogEntry{Kind: share.LogAddReader, Epoch: 1, SubjectKey: w.reader.chain.Root().Sign})
	return w
}

func TestFollower_OpensTheEarlierEpochsOfAReaderThatJoinedLaterFromThePreviousKeySeals(t *testing.T) {
	w := newLateWorld(t)

	position, err := w.follow(t, w.entries)

	if err != nil {
		t.Fatal(err)
	}
	for epoch, want := range w.keys {
		if got, ok := position.Keys.Get(uint32(epoch)); !ok || got != want {
			t.Errorf("key of epoch %d = %x (%v), want %x", epoch, got, ok, want)
		}
	}
}

func mustPrev(entry *share.LogEntry) []byte {
	id := (cloud.ShareFormat{}).GetEntryID(entry)
	return id[:]
}

func TestFollower_EndsTheShareAtTheRemovalAndFollowsTheLogOn(t *testing.T) {
	w := newWorld(t)
	w.keys = append(w.keys, newKey(3))
	previous, err := syncformat.New().SealPreviousKey(rand.Reader, w.keys[2], w.keys[1], getLogShareID(), 2)
	if err != nil {
		t.Fatal(err)
	}
	w.append(t, &share.LogEntry{
		Kind: share.LogRemoveReader, Epoch: 2, SubjectKey: w.reader.chain.Root().Sign, PrevKeySeal: previous,
	})
	w.append(t, &share.LogEntry{Kind: share.LogUpdate, Epoch: 2})

	position, err := w.follow(t, w.entries)

	if err != nil {
		t.Fatal(err)
	}
	if !position.IsEnded || position.IsActive || position.Version != 5 {
		t.Errorf("position = %+v, want ended, at version 5 of the log that goes on after the removal", position)
	}
	if _, ok := position.Keys.Get(2); ok {
		t.Error("the removed reader holds the key of the epoch that started with its removal")
	}
}

func TestFollower_RefusesALogTheOwnerDidNotSignAsItIs(t *testing.T) {
	stranger := newPerson(t)
	for name, damage := range map[string]func(w *world, entries []*share.LogEntry) []*share.LogEntry{
		"a gap in the versions": func(_ *world, entries []*share.LogEntry) []*share.LogEntry {
			return []*share.LogEntry{entries[0], entries[2]}
		},
		"a previous hash that is not the entry before": func(w *world, entries []*share.LogEntry) []*share.LogEntry {
			entries[1].PrevHash = bytes.Repeat([]byte{9}, 32)
			w.sign(entries[1], w.owner.device)
			return entries
		},
		"a bad signature": func(_ *world, entries []*share.LogEntry) []*share.LogEntry {
			entries[1].Signature = append([]byte(nil), entries[1].Signature...)
			entries[1].Signature[0] ^= 1
			return entries
		},
		"an author outside the chain of the owner": func(w *world, entries []*share.LogEntry) []*share.LogEntry {
			w.sign(entries[1], stranger.device)
			return entries
		},
		"another share": func(w *world, entries []*share.LogEntry) []*share.LogEntry {
			entries[1].ShareRootID = bytes.Repeat([]byte{8}, 16)
			w.sign(entries[1], w.owner.device)
			return entries
		},
		"an epoch that goes down": func(w *world, entries []*share.LogEntry) []*share.LogEntry {
			down := &share.LogEntry{
				ShareRootID: getLogShareID(), Version: 4, PrevHash: mustPrev(entries[2]), Kind: share.LogUpdate, Epoch: 0,
				OwnerBody: []byte("owner body"), ShareBody: entries[1].ShareBody,
			}
			w.sign(down, w.owner.device)
			return append(entries, down)
		},
		"a key commitment the owner did not sign": func(w *world, entries []*share.LogEntry) []*share.LogEntry {
			entries[2].KeyCommitment = bytes.Repeat([]byte{9}, 32)
			return entries
		},
		"a key commitment of another key": func(w *world, entries []*share.LogEntry) []*share.LogEntry {
			commitment := share.GetKeyCommitment(newKey(99), getLogShareID(), 1)
			entries[2].KeyCommitment = commitment[:]
			w.sign(entries[2], w.owner.device)
			return entries
		},
		"a creation after the first entry": func(w *world, entries []*share.LogEntry) []*share.LogEntry {
			entries[1].Kind, entries[1].SubjectKey = share.LogCreate, nil
			w.sign(entries[1], w.owner.device)
			return entries
		},
	} {
		w := newWorld(t)

		_, err := w.follow(t, damage(w, clone(w.entries)))

		if !errors.Is(err, share.ErrDamagedLog) {
			t.Errorf("%s: error = %v, want ErrDamagedLog", name, err)
		}
	}
}

func TestFollower_RefusesASealToAnotherReader(t *testing.T) {
	w := newWorld(t)
	stranger := newPerson(t)
	sealed, err := share.SealToReader(rand.Reader, stranger.chain.GetKeyHistory().AccountBoxKey(), getLogShareID(), stranger.chain.Root().Sign, 1, w.keys[1])
	if err != nil {
		t.Fatal(err)
	}

	err = share.NewFollower(w.rules(t), share.Position{}).Follow(t.Context(), w.entries, &share.ReaderSeal{Epoch: 1, Sealed: sealed})

	if !errors.Is(err, share.ErrDamagedLog) {
		t.Errorf("error = %v, want ErrDamagedLog", err)
	}
}

func TestFollower_RefusesAnOwnerChainOfAnotherRootBeforeAnyEntry(t *testing.T) {
	w := newWorld(t)
	stranger := newPerson(t)

	_, err := trust.NewAuthors(stranger.chain.Bytes(), w.owner.chain.Bytes())

	if err == nil {
		t.Error("the chain of another root was taken for the chain of the owner")
	}
}

func TestFollower_ContinuesFromTheEntryItVerifiedLast(t *testing.T) {
	w := newWorld(t)
	first := share.NewFollower(w.rules(t), share.Position{})
	if err := first.Follow(t.Context(), w.entries[:2], w.seal(t, 0)); err != nil {
		t.Fatal(err)
	}

	next := share.NewFollower(w.rules(t), first.GetPosition())
	err := next.Follow(t.Context(), w.entries[2:], w.seal(t, 1))

	if err != nil {
		t.Fatal(err)
	}
	if got := next.GetPosition(); got.Version != 3 || got.Epoch != 1 {
		t.Errorf("position = %+v, want version 3 and epoch 1", got)
	}
}

type stubFormat struct {
	share.LogFormat
	skipCheck bool
	checkErr  error
	verifyOK  bool
}

func (f stubFormat) CheckEntry(entry *share.LogEntry) error {
	if f.skipCheck {
		return nil
	}
	if f.checkErr != nil {
		return f.checkErr
	}
	return f.LogFormat.CheckEntry(entry)
}

func (f stubFormat) VerifySignature(signKey, signature, message []byte) bool {
	if f.verifyOK {
		return true
	}
	return f.LogFormat.VerifySignature(signKey, signature, message)
}

func TestFollower_IsolatedChecksAndErrorWrapping(t *testing.T) {
	stranger := newPerson(t)
	checkBoom := errors.New("format rejected")
	var multi interface{ Unwrap() []error }

	t.Run("format CheckEntry error", func(t *testing.T) {
		w := newWorld(t)
		rules := w.rules(t)
		rules.Format = stubFormat{LogFormat: cloud.ShareFormat{}, checkErr: checkBoom}
		err := share.NewFollower(rules, share.Position{}).Follow(t.Context(), w.entries[:1], nil)
		if !errors.Is(err, share.ErrDamagedLog) || !errors.Is(err, checkBoom) {
			t.Errorf("err = %v, want ErrDamagedLog wrapping checkBoom", err)
		}
	})

	t.Run("version gap with valid previous hash", func(t *testing.T) {
		w := newWorld(t)
		entries := clone(w.entries[:2])
		entries[1].Version = 3
		w.sign(entries[1], w.owner.device)
		_, err := w.follow(t, entries)
		if !errors.Is(err, share.ErrDamagedLog) || !errors.As(err, &multi) || len(multi.Unwrap()) != 2 {
			t.Errorf("err = %v, want ErrDamagedLog wrapping cause", err)
		}
	})

	t.Run("non-create as first entry", func(t *testing.T) {
		w := newWorld(t)
		rules := w.rules(t)
		rules.Format = stubFormat{LogFormat: cloud.ShareFormat{}, skipCheck: true}
		first := clone(w.entries[:1])[0]
		first.Kind = share.LogUpdate
		w.sign(first, w.owner.device)
		if err := share.NewFollower(rules, share.Position{}).Follow(t.Context(), []*share.LogEntry{first}, nil); !errors.Is(err, share.ErrDamagedLog) {
			t.Errorf("err = %v, want ErrDamagedLog", err)
		}
	})

	t.Run("create after first entry with valid vault id", func(t *testing.T) {
		w := newWorld(t)
		rules := w.rules(t)
		rules.Format = stubFormat{LogFormat: cloud.ShareFormat{}, skipCheck: true}
		entries := clone(w.entries[:2])
		entries[1].Kind, entries[1].VaultID, entries[1].SubjectKey = share.LogCreate, bytes.Repeat([]byte{5}, 16), nil
		w.sign(entries[1], w.owner.device)
		if err := share.NewFollower(rules, share.Position{}).Follow(t.Context(), entries, nil); !errors.Is(err, share.ErrDamagedLog) {
			t.Errorf("err = %v, want ErrDamagedLog", err)
		}
	})

	t.Run("wrong share root id on last entry", func(t *testing.T) {
		w := newWorld(t)
		entries := clone(w.entries[:2])
		entries[1].ShareRootID = bytes.Repeat([]byte{8}, 16)
		w.sign(entries[1], w.owner.device)
		if _, err := w.follow(t, entries); !errors.Is(err, share.ErrDamagedLog) {
			t.Errorf("err = %v, want ErrDamagedLog", err)
		}
	})

	t.Run("untrusted author on last entry", func(t *testing.T) {
		w := newWorld(t)
		entries := clone(w.entries[:2])
		w.sign(entries[1], stranger.device)
		if _, err := w.follow(t, entries); !errors.Is(err, share.ErrDamagedLog) {
			t.Errorf("err = %v, want ErrDamagedLog", err)
		}
	})

	t.Run("short signature rejected even if format verifies", func(t *testing.T) {
		w := newWorld(t)
		rules := w.rules(t)
		rules.Format = stubFormat{LogFormat: cloud.ShareFormat{}, skipCheck: true, verifyOK: true}
		entries := clone(w.entries[:1])
		entries[0].Signature = []byte{1, 2, 3}
		err := share.NewFollower(rules, share.Position{}).Follow(t.Context(), entries, nil)
		if !errors.Is(err, share.ErrDamagedLog) {
			t.Errorf("err = %v, want ErrDamagedLog", err)
		}
	})

	t.Run("takeSeal wraps opener error", func(t *testing.T) {
		w := newWorld(t)
		openBoom := errors.New("box failed")
		rules := w.rules(t)
		rules.Open = func(context.Context, []byte, []byte) ([]byte, error) { return nil, openBoom }
		err := share.NewFollower(rules, share.Position{}).Follow(t.Context(), w.entries[:2], w.seal(t, 0))
		if !errors.Is(err, share.ErrDamagedLog) || !errors.Is(err, openBoom) {
			t.Errorf("err = %v, want ErrDamagedLog wrapping openBoom", err)
		}
	})
}

func TestFollower_HandlesTheRemovalOfAnotherReaderAndTheClose(t *testing.T) {
	stranger := newPerson(t)
	w := newWorld(t)
	w.keys = append(w.keys, newKey(3))
	prev2, err := syncformat.New().SealPreviousKey(rand.Reader, w.keys[2], w.keys[1], getLogShareID(), 2)
	if err != nil {
		t.Fatal(err)
	}
	w.append(t, &share.LogEntry{Kind: share.LogRemoveReader, Epoch: 2, SubjectKey: stranger.chain.Root().Sign, PrevKeySeal: prev2})
	w.append(t, &share.LogEntry{Kind: share.LogClose, Epoch: 2})

	position, err := w.follow(t, w.entries[:4])
	if err != nil {
		t.Fatal(err)
	}
	if !position.IsActive || position.IsEnded {
		t.Errorf("after removing another reader: position = %+v, want active", position)
	}
	if got, ok := position.Keys.Get(2); !ok || got != w.keys[2] {
		t.Errorf("epoch 2 key = %x (%v), want %x", got, ok, w.keys[2])
	}

	closed, err := w.follow(t, w.entries)
	if err != nil {
		t.Fatal(err)
	}
	if closed.IsActive || !closed.IsEnded {
		t.Errorf("after close: position = %+v, want ended", closed)
	}
}

func TestFollower_CloseBeforeJoinDoesNotMarkEnded(t *testing.T) {
	w := &world{owner: newPerson(t), reader: newPerson(t), keys: [][32]byte{newKey(1)}}
	w.append(t, &share.LogEntry{Kind: share.LogCreate, VaultID: bytes.Repeat([]byte{5}, 16)})
	w.append(t, &share.LogEntry{Kind: share.LogClose, Epoch: 0})

	position, err := w.follow(t, w.entries)
	if err != nil {
		t.Fatal(err)
	}
	if position.IsActive || position.IsEnded {
		t.Errorf("position = %+v, want neither active nor ended", position)
	}
}

func TestFollower_ReadNameIgnoresInactiveOrUnopenedBodies(t *testing.T) {
	t.Run("inactive reader keeps previous name", func(t *testing.T) {
		w := newWorld(t)
		w.append(t, &share.LogEntry{Kind: share.LogClose, Epoch: 1})
		renamedBody, err := syncformat.New().SealBody(rand.Reader, w.keys[1], getLogShareID(), 1, share.Body{Name: "Renamed"})
		if err != nil {
			t.Fatal(err)
		}
		update := &share.LogEntry{
			ShareRootID: getLogShareID(), Version: 5, PrevHash: mustPrev(w.entries[3]),
			Kind: share.LogUpdate, Epoch: 1, OwnerBody: []byte("owner body"), ShareBody: renamedBody,
		}
		w.sign(update, w.owner.device)
		w.entries = append(w.entries, update)

		position, err := w.follow(t, w.entries)
		if err != nil {
			t.Fatal(err)
		}
		if position.Name != "" {
			t.Errorf("name = %q, want none: the reader ended before it held a key", position.Name)
		}
		active, err := w.follow(t, w.entries[:3])
		if err != nil {
			t.Fatal(err)
		}
		next := share.NewFollower(w.rules(t), active)
		if err := next.Follow(t.Context(), w.entries[3:], nil); err != nil {
			t.Fatal(err)
		}
		if got := next.GetPosition().Name; got != "Food" {
			t.Errorf("name = %q, want Food (unchanged after removal)", got)
		}
	})

	t.Run("active reader keeps the name of the last body that opens", func(t *testing.T) {
		w := newWorld(t)
		zeroBody, err := syncformat.New().SealBody(rand.Reader, [32]byte{}, getLogShareID(), 1, share.Body{Name: "Zero"})
		if err != nil {
			t.Fatal(err)
		}
		update := &share.LogEntry{
			ShareRootID: getLogShareID(), Version: 4, PrevHash: mustPrev(w.entries[2]),
			Kind: share.LogUpdate, Epoch: 1, OwnerBody: []byte("owner body"), ShareBody: zeroBody,
		}
		w.sign(update, w.owner.device)
		w.entries = append(w.entries, update)

		position, err := w.follow(t, w.entries)
		if err != nil {
			t.Fatal(err)
		}
		if position.Name != "Food" {
			t.Errorf("name = %q, want Food (not zero-key body)", position.Name)
		}
	})
}

func (w *world) startEpoch(t *testing.T, kind share.LogKind, subject, previous []byte) {
	t.Helper()
	epoch := checkedint.ClampUint32(len(w.keys))
	w.keys = append(w.keys, newKey(byte((epoch+1)&0xff)))
	if previous == nil {
		sealed, err := syncformat.New().SealPreviousKey(rand.Reader, w.keys[epoch], w.keys[epoch-1], getLogShareID(), epoch)
		if err != nil {
			t.Fatal(err)
		}
		previous = sealed
	}
	w.append(t, &share.LogEntry{Kind: kind, Epoch: epoch, SubjectKey: subject, PrevKeySeal: previous})
}

func (w *world) followOn(t *testing.T, from share.Position, entries []*share.LogEntry) (share.Position, error) {
	t.Helper()
	follower := share.NewFollower(w.rules(t), from)
	err := follower.Follow(t.Context(), entries, w.getServedSeal(t, entries))
	return follower.GetPosition(), err
}

func TestFollower_WalkBackHandlesSkipsMissingAndCorruptSeals(t *testing.T) {
	t.Run("a removal with a previous key seal that does not open keeps the keys held", func(t *testing.T) {
		w := &world{owner: newPerson(t), reader: newPerson(t), keys: [][32]byte{newKey(1)}}
		w.append(t, &share.LogEntry{Kind: share.LogCreate, VaultID: bytes.Repeat([]byte{5}, 16)})
		w.startEpoch(t, share.LogRotate, nil, nil)
		w.startEpoch(t, share.LogRotate, nil, nil)
		w.append(t, &share.LogEntry{Kind: share.LogAddReader, Epoch: 2, SubjectKey: w.reader.chain.Root().Sign})
		member, err := w.follow(t, w.entries)
		if err != nil {
			t.Fatal(err)
		}
		w.startEpoch(t, share.LogRemoveReader, w.reader.chain.Root().Sign, []byte("bad-epoch-3"))

		position, err := w.followOn(t, member, w.entries[4:])
		if err != nil {
			t.Fatal(err)
		}
		for _, epoch := range []uint32{0, 1, 2} {
			if got, ok := position.Keys.Get(epoch); !ok || got != w.keys[epoch] {
				t.Errorf("epoch %d = %x (%v), want %x", epoch, got, ok, w.keys[epoch])
			}
		}
	})

	t.Run("skips walkback when older key is already known", func(t *testing.T) {
		w := &world{owner: newPerson(t), reader: newPerson(t), keys: [][32]byte{newKey(1)}}
		w.append(t, &share.LogEntry{Kind: share.LogCreate, VaultID: bytes.Repeat([]byte{5}, 16)})
		w.append(t, &share.LogEntry{Kind: share.LogAddReader, Epoch: 0, SubjectKey: w.reader.chain.Root().Sign})
		member, err := w.follow(t, w.entries)
		if err != nil {
			t.Fatal(err)
		}
		w.startEpoch(t, share.LogRotate, nil, []byte("corrupt-but-unused"))

		if _, err := w.followOn(t, member, w.entries[2:]); err != nil {
			t.Fatalf("unexpected error when older key is already known: %v", err)
		}
	})

	t.Run("skips a previous key seal of an entry followed before", func(t *testing.T) {
		w := &world{owner: newPerson(t), reader: newPerson(t), keys: [][32]byte{newKey(1)}}
		w.append(t, &share.LogEntry{Kind: share.LogCreate, VaultID: bytes.Repeat([]byte{5}, 16)})
		w.startEpoch(t, share.LogRotate, nil, nil)
		before, err := w.follow(t, w.entries)
		if err != nil {
			t.Fatal(err)
		}
		w.append(t, &share.LogEntry{Kind: share.LogAddReader, Epoch: 1, SubjectKey: w.reader.chain.Root().Sign})

		position, err := w.followOn(t, before, w.entries[2:])
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := position.Keys.Get(0); ok {
			t.Error("epoch 0 key should not exist without a previous key seal")
		}
	})

	t.Run("fails when one-byte previous key seal cannot open", func(t *testing.T) {
		w := &world{owner: newPerson(t), reader: newPerson(t), keys: [][32]byte{newKey(1)}}
		w.append(t, &share.LogEntry{Kind: share.LogCreate, VaultID: bytes.Repeat([]byte{5}, 16)})
		w.startEpoch(t, share.LogRotate, nil, []byte{0x01})
		w.append(t, &share.LogEntry{Kind: share.LogAddReader, Epoch: 1, SubjectKey: w.reader.chain.Root().Sign})

		_, err := w.follow(t, w.entries)
		if !errors.Is(err, share.ErrDamagedLog) || !errors.Is(err, share.ErrCannotOpen) || !strings.Contains(err.Error(), "the key of epoch 0") {
			t.Errorf("err = %v, want ErrDamagedLog wrapping ErrCannotOpen for epoch 0", err)
		}
	})

	t.Run("skips walkback when both newer and older keys are unknown", func(t *testing.T) {
		w := &world{owner: newPerson(t), reader: newPerson(t), keys: [][32]byte{newKey(1)}}
		w.append(t, &share.LogEntry{Kind: share.LogCreate, VaultID: bytes.Repeat([]byte{5}, 16)})
		w.append(t, &share.LogEntry{Kind: share.LogAddReader, Epoch: 0, SubjectKey: w.reader.chain.Root().Sign})
		w.startEpoch(t, share.LogRemoveReader, w.reader.chain.Root().Sign, []byte("sealed-1"))
		w.startEpoch(t, share.LogRotate, nil, []byte("sealed-2"))

		if _, err := w.follow(t, w.entries); err != nil {
			t.Fatalf("unexpected error when both epoch 2 and epoch 1 keys are unknown: %v", err)
		}
	})

	t.Run("keeps the keys of an earlier membership and walks back from a new one", func(t *testing.T) {
		w := &world{owner: newPerson(t), reader: newPerson(t), keys: [][32]byte{newKey(1)}}
		w.append(t, &share.LogEntry{Kind: share.LogCreate, VaultID: bytes.Repeat([]byte{5}, 16)})
		w.startEpoch(t, share.LogRotate, nil, nil)
		w.append(t, &share.LogEntry{Kind: share.LogAddReader, Epoch: 1, SubjectKey: w.reader.chain.Root().Sign})
		first, err := w.follow(t, w.entries)
		if err != nil {
			t.Fatal(err)
		}
		w.startEpoch(t, share.LogRemoveReader, w.reader.chain.Root().Sign, nil)
		w.startEpoch(t, share.LogRotate, nil, nil)
		w.append(t, &share.LogEntry{Kind: share.LogAddReader, Epoch: 3, SubjectKey: w.reader.chain.Root().Sign})

		position, err := w.followOn(t, first, w.entries[3:])
		if err != nil {
			t.Fatal(err)
		}
		for epoch, want := range w.keys {
			if got, ok := position.Keys.Get(uint32(epoch)); !ok || got != want {
				t.Errorf("epoch %d key = %x (%v), want %x", epoch, got, ok, want)
			}
		}
	})
}

func TestOpenSeal_ValidatesLengthAndEpoch(t *testing.T) {
	t.Parallel()
	shareID, reader := getLogShareID(), bytes.Repeat([]byte{2}, 32)
	boom := errors.New("opener failed")
	if _, err := share.OpenSeal(t.Context(), func(context.Context, []byte, []byte) ([]byte, error) {
		return nil, boom
	}, shareID, reader, 1, nil); !errors.Is(err, boom) {
		t.Errorf("err = %v, want %v", err, boom)
	}
	shortMatchingEpoch := append(binary.BigEndian.AppendUint32(nil, 1), 9, 9)
	if _, err := share.OpenSeal(t.Context(), func(context.Context, []byte, []byte) ([]byte, error) {
		return shortMatchingEpoch, nil
	}, shareID, reader, 1, nil); !errors.Is(err, share.ErrCannotOpen) {
		t.Errorf("short err = %v, want ErrCannotOpen", err)
	}
	wrongEpoch := append(binary.BigEndian.AppendUint32(nil, 2), bytes.Repeat([]byte{9}, 32)...)
	if _, err := share.OpenSeal(t.Context(), func(context.Context, []byte, []byte) ([]byte, error) {
		return wrongEpoch, nil
	}, shareID, reader, 1, nil); !errors.Is(err, share.ErrCannotOpen) {
		t.Errorf("wrong epoch err = %v, want ErrCannotOpen", err)
	}
}

func TestGetMetaHash_MatchesSHA256(t *testing.T) {
	t.Parallel()
	if got, want := share.GetMetaHash([]byte("meta")), sha256.Sum256([]byte("meta")); got != want {
		t.Errorf("GetMetaHash = %x, want %x", got, want)
	}
}

func TestListEntriesAfter_ChecksHeadAndReturnsSuffix(t *testing.T) {
	w := newWorld(t)
	format := cloud.ShareFormat{}
	headID := format.GetEntryID(w.entries[0])

	after, err := share.ListEntriesAfter(w.entries, 1, headID, format)
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != 2 || after[0] != w.entries[1] || after[1] != w.entries[2] {
		t.Errorf("after = %v, want entries[1:]", after)
	}
	if _, err := share.ListEntriesAfter(nil, 1, headID, format); !errors.Is(err, share.ErrRolledBack) {
		t.Errorf("empty err = %v, want ErrRolledBack", err)
	}
	if _, err := share.ListEntriesAfter(w.entries, 2, headID, format); !errors.Is(err, share.ErrRolledBack) {
		t.Errorf("wrong version err = %v, want ErrRolledBack", err)
	}
	var otherID [32]byte
	if _, err := share.ListEntriesAfter(w.entries, 1, otherID, format); !errors.Is(err, share.ErrRolledBack) {
		t.Errorf("wrong head err = %v, want ErrRolledBack", err)
	}
}
