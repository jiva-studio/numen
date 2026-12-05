package share_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/trust"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/cloud"
)

// ownedLog is a share log as the owner writes it: each entry seals one change for the devices of the owner.
type ownedLog struct {
	owner   person
	keys    [][32]byte
	entries []*share.LogEntry
	device  identity.DeviceKey
}

func getChangeTime(version int) time.Time {
	return time.Date(2026, time.December, 3, 9, 0, 0, 0, time.UTC).Add(time.Duration(version) * time.Minute)
}

func newOwnedLog(t *testing.T, folder string) *ownedLog {
	t.Helper()
	l := &ownedLog{owner: newPerson(t), keys: [][32]byte{newKey(1)}}
	l.device = l.owner.device
	l.append(t, &share.LogEntry{Kind: share.LogCreate, VaultID: bytes.Repeat([]byte{5}, 16)}, share.OwnerBody{Folder: folder, Key: l.keys[0][:]})
	return l
}

func (l *ownedLog) add(t *testing.T, reader person, label string) {
	t.Helper()
	box := reader.chain.GetKeyHistory().AccountBoxKey()
	body := share.OwnerBody{Reader: &share.Reader{
		Root: reader.chain.Root().Sign, Box: box[:], Label: label, Fingerprint: reader.chain.Root().Fingerprint().String(),
	}}
	l.append(t, &share.LogEntry{Kind: share.LogAddReader, SubjectKey: reader.chain.Root().Sign}, body)
}

func (l *ownedLog) startEpoch(t *testing.T, kind share.LogKind, subject []byte, bodyKey *[32]byte) {
	t.Helper()
	epoch := uint32(len(l.keys))
	l.keys = append(l.keys, newKey(byte(epoch+1)))
	previous, err := share.SealPreviousKey(rand.Reader, l.keys[epoch], l.keys[epoch-1], getLogShareID(), epoch)
	if err != nil {
		t.Fatal(err)
	}
	key := l.keys[epoch]
	if bodyKey != nil {
		key = *bodyKey
	}
	l.append(t, &share.LogEntry{Kind: kind, Epoch: epoch, SubjectKey: subject, PrevKeySeal: previous}, share.OwnerBody{Key: key[:]})
}

func (l *ownedLog) append(t *testing.T, entry *share.LogEntry, body share.OwnerBody) {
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
	body.At = getChangeTime(int(entry.Version))
	raw, err := body.Encode()
	if err != nil {
		t.Fatal(err)
	}
	entry.OwnerBody, err = identity.SealToAccountBox(rand.Reader, l.owner.chain.GetKeyHistory().AccountBoxKey(), share.PluginID,
		share.GetOwnerBodyContext(getLogShareID(), entry.Version), raw)
	if err != nil {
		t.Fatal(err)
	}
	if entry.ShareBody, err = share.SealBody(rand.Reader, key, getLogShareID(), entry.Epoch, share.Body{Name: "Food"}); err != nil {
		t.Fatal(err)
	}
	(&world{}).sign(entry, l.device)
	l.entries = append(l.entries, entry)
}

func (l *ownedLog) rules(t *testing.T, authors share.Authors) share.Rules {
	t.Helper()
	if authors == nil {
		own, err := trust.NewAuthors(l.owner.chain.Bytes(), l.owner.chain.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		authors = own
	}
	open := func(_ context.Context, boxContext, sealed []byte) ([]byte, error) {
		return l.owner.keys.OpenSealedBox(syncprotocol.SignInPluginID, boxContext, sealed)
	}
	return share.Rules{
		ShareRootID: getLogShareID(), Reader: nil, Authors: authors, Open: open, Format: cloud.ShareFormat{},
		LogID: syncprotocol.GetShareLogID(getLogShareID()),
	}
}

func (l *ownedLog) follow(t *testing.T, rules share.Rules, from share.OwnerPosition, entries []*share.LogEntry) (share.OwnerPosition, error) {
	t.Helper()
	follower := share.NewOwnerFollower(rules, from)
	err := follower.Follow(t.Context(), entries)
	return follower.GetPosition(), err
}

type ownedWorld struct {
	log  *ownedLog
	anna person
	bo   person
	cy   person
}

func newOwnedWorld(t *testing.T) *ownedWorld {
	t.Helper()
	w := &ownedWorld{log: newOwnedLog(t, "Food"), anna: newPerson(t), bo: newPerson(t), cy: newPerson(t)}
	w.log.add(t, w.anna, "Anna")
	w.log.add(t, w.bo, "Bo")
	w.log.add(t, w.cy, "Cy")
	w.log.startEpoch(t, share.LogRemoveReader, w.bo.chain.Root().Sign, nil)
	w.log.startEpoch(t, share.LogRotate, nil, nil)
	w.log.append(t, &share.LogEntry{Kind: share.LogUpdate}, share.OwnerBody{Folder: "Life/Food"})
	return w
}

func findOwnedReader(readers []share.Reader, root []byte) (share.Reader, bool) {
	for _, one := range readers {
		if bytes.Equal(one.Root, root) {
			return one, true
		}
	}
	return share.Reader{}, false
}

func TestOwnerFollower_RebuildsTheFolderTheKeysAndTheReadersFromTheLog(t *testing.T) {
	w := newOwnedWorld(t)

	position, err := w.log.follow(t, w.log.rules(t, nil), share.OwnerPosition{}, w.log.entries)

	if err != nil {
		t.Fatal(err)
	}
	if position.Version != 7 || position.Epoch != 2 || position.Folder != "Life/Food" || position.IsClosed ||
		position.HeadID != (cloud.ShareFormat{}).GetEntryID(w.log.entries[6]) {
		t.Errorf("position = %+v, want version 7, epoch 2, the folder Life/Food, open, with the id of the last entry", position)
	}
	for epoch, want := range w.log.keys {
		if got, ok := position.Keys.Get(uint32(epoch)); !ok || got != want {
			t.Errorf("key of epoch %d = %x (%v), want %x", epoch, got, ok, want)
		}
	}
	if len(position.Readers) != 3 {
		t.Fatalf("%d readers, want Anna, Bo and Cy", len(position.Readers))
	}
	bo, _ := findOwnedReader(position.Readers, w.bo.chain.Root().Sign)
	if bo.IsActive() || !bo.RemovedAt.Equal(getChangeTime(5)) || bo.Label != "Bo" {
		t.Errorf("Bo = %+v, want removed at the time of the removal", bo)
	}
	anna, _ := findOwnedReader(position.Readers, w.anna.chain.Root().Sign)
	box := w.anna.chain.GetKeyHistory().AccountBoxKey()
	if !anna.IsActive() || !anna.AddedAt.Equal(getChangeTime(2)) || !bytes.Equal(anna.Box, box[:]) ||
		anna.Fingerprint != w.anna.chain.Root().Fingerprint().String() {
		t.Errorf("Anna = %+v, want active since the time of the add with her account box key", anna)
	}
}

func TestOwnerFollower_ClosesTheShareAndRemovesEveryActiveReader(t *testing.T) {
	w := newOwnedWorld(t)
	w.log.append(t, &share.LogEntry{Kind: share.LogClose}, share.OwnerBody{})

	position, err := w.log.follow(t, w.log.rules(t, nil), share.OwnerPosition{}, w.log.entries)

	if err != nil {
		t.Fatal(err)
	}
	if !position.IsClosed || position.Version != 8 {
		t.Errorf("position = %+v, want closed at version 8", position)
	}
	for _, reader := range position.Readers {
		want := getChangeTime(8)
		if bytes.Equal(reader.Root, w.bo.chain.Root().Sign) {
			want = getChangeTime(5)
		}
		if !reader.RemovedAt.Equal(want) {
			t.Errorf("%s removed at %v, want %v", reader.Label, reader.RemovedAt, want)
		}
	}
}

func TestOwnerFollower_ContinuesFromACachedPositionToTheSameState(t *testing.T) {
	w := newOwnedWorld(t)
	rules := w.log.rules(t, nil)
	whole, err := w.log.follow(t, rules, share.OwnerPosition{}, w.log.entries)
	if err != nil {
		t.Fatal(err)
	}
	cached, err := w.log.follow(t, rules, share.OwnerPosition{}, w.log.entries[:3])
	if err != nil {
		t.Fatal(err)
	}

	continued, err := w.log.follow(t, rules, cached, w.log.entries[3:])

	if err != nil {
		t.Fatal(err)
	}
	if continued.Version != whole.Version || continued.HeadID != whole.HeadID || continued.Folder != whole.Folder ||
		len(continued.Keys) != len(whole.Keys) || len(continued.Readers) != len(whole.Readers) {
		t.Errorf("continued = %+v, want %+v", continued, whole)
	}
}

func TestOwnerFollower_RefusesAKeyThatIsNotTheOneTheEntryCommitsTo(t *testing.T) {
	w := newOwnedWorld(t)
	other := newKey(77)
	w.log.startEpoch(t, share.LogRotate, nil, &other)

	_, err := w.log.follow(t, w.log.rules(t, nil), share.OwnerPosition{}, w.log.entries)

	if !errors.Is(err, share.ErrDamagedLog) {
		t.Errorf("error = %v, want ErrDamagedLog for a body whose key fails the commitment", err)
	}
}

func TestOwnerFollower_RefusesALogTheOwnerDidNotSignAsItIs(t *testing.T) {
	stranger := newPerson(t)
	for name, damage := range map[string]func(l *ownedLog) []*share.LogEntry{
		"a gap in the versions": func(l *ownedLog) []*share.LogEntry { return []*share.LogEntry{l.entries[0], l.entries[2]} },
		"a previous hash that is not the entry before": func(l *ownedLog) []*share.LogEntry {
			entries := clone(l.entries)
			entries[2].PrevHash = bytes.Repeat([]byte{9}, 32)
			(&world{}).sign(entries[2], l.device)
			return entries
		},
		"an author outside the chain of the owner": func(l *ownedLog) []*share.LogEntry {
			entries := clone(l.entries)
			(&world{}).sign(entries[2], stranger.device)
			return entries
		},
		"an owner body of another account": func(l *ownedLog) []*share.LogEntry {
			entries := clone(l.entries)
			sealed, err := identity.SealToAccountBox(rand.Reader, stranger.chain.GetKeyHistory().AccountBoxKey(), share.PluginID,
				share.GetOwnerBodyContext(getLogShareID(), 3), []byte(`{"at":"2026-12-03T09:03:00Z"}`))
			if err != nil {
				t.Fatal(err)
			}
			entries[2].OwnerBody = sealed
			(&world{}).sign(entries[2], l.device)
			return entries
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newOwnedWorld(t)

			_, err := w.log.follow(t, w.log.rules(t, nil), share.OwnerPosition{}, damage(w.log))

			if err == nil {
				t.Error("the owner followed a log it did not write")
			}
		})
	}
}

func (l *ownedLog) revokeLaptop(t *testing.T, boundaries []identity.LogPosition) (identity.DeviceKey, share.Authors) {
	t.Helper()
	desktop, err := identity.NewDeviceKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, time.December, 3, 12, 0, 0, 0, time.UTC)
	added, err := l.owner.chain.AppendDevice(l.owner.root, desktop.Public(), "desktop", at)
	if err != nil {
		t.Fatal(err)
	}
	revoked, _, err := added.RevokeDevice(desktop, l.owner.keys, l.owner.device.Public().Sign, boundaries, rand.Reader, at.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	authors, err := trust.NewAuthors(l.owner.chain.Bytes(), revoked.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	return desktop, authors
}

func (l *ownedLog) getBoundary(version uint64) identity.LogPosition {
	return identity.LogPosition{
		Log: syncprotocol.GetShareLogID(getLogShareID()), Version: version, Hash: (cloud.ShareFormat{}).GetEntryID(l.entries[version-1]),
	}
}

func TestOwnerFollower_FollowsALogWhoseHeadARevokedDeviceWroteAtItsBoundary(t *testing.T) {
	w := newOwnedWorld(t)
	_, authors := w.log.revokeLaptop(t, []identity.LogPosition{w.log.getBoundary(7)})

	position, err := w.log.follow(t, w.log.rules(t, authors), share.OwnerPosition{}, w.log.entries)

	if err != nil || position.Version != 7 {
		t.Errorf("position = %+v, error = %v, want the log followed to its head at the boundary", position, err)
	}
}

func TestOwnerFollower_RefusesAnEntryOfARevokedDeviceOutsideItsBoundary(t *testing.T) {
	for name, boundaries := range map[string]func(l *ownedLog) []identity.LogPosition{
		"an entry past the boundary": func(l *ownedLog) []identity.LogPosition { return []identity.LogPosition{l.getBoundary(5)} },
		"another entry at the version of the boundary": func(l *ownedLog) []identity.LogPosition {
			boundary := l.getBoundary(7)
			boundary.Hash[0] ^= 0xff
			return []identity.LogPosition{boundary}
		},
		"a revoke with no boundaries": func(*ownedLog) []identity.LogPosition { return nil },
	} {
		t.Run(name, func(t *testing.T) {
			w := newOwnedWorld(t)
			_, authors := w.log.revokeLaptop(t, boundaries(w.log))

			_, err := w.log.follow(t, w.log.rules(t, authors), share.OwnerPosition{}, w.log.entries)

			if !errors.Is(err, share.ErrDamagedLog) {
				t.Errorf("error = %v, want ErrDamagedLog", err)
			}
		})
	}
}

func TestOwnerFollower_RefusesALogThatEndsBeforeTheBoundaryOfARevokedDevice(t *testing.T) {
	w := newOwnedWorld(t)
	_, authors := w.log.revokeLaptop(t, []identity.LogPosition{w.log.getBoundary(7)})

	_, err := w.log.follow(t, w.log.rules(t, authors), share.OwnerPosition{}, w.log.entries[:5])

	if !errors.Is(err, share.ErrDamagedLog) {
		t.Errorf("error = %v, want ErrDamagedLog for entries of the revoked device in a log short of its boundary", err)
	}
}

func TestOwnerFollower_FollowsTheEntriesOfAnActiveDeviceAfterTheBoundary(t *testing.T) {
	w := newOwnedWorld(t)
	desktop, authors := w.log.revokeLaptop(t, []identity.LogPosition{w.log.getBoundary(7)})
	w.log.device = desktop
	w.log.append(t, &share.LogEntry{Kind: share.LogUpdate}, share.OwnerBody{Folder: "Life/Meals"})

	position, err := w.log.follow(t, w.log.rules(t, authors), share.OwnerPosition{}, w.log.entries)

	if err != nil || position.Version != 8 || position.Folder != "Life/Meals" {
		t.Errorf("position = %+v, error = %v, want the update of the desktop followed to version 8", position, err)
	}
}

func TestOpenOwnerPosition_OpensThePositionOnlyWithItsKeyForItsShare(t *testing.T) {
	shareID, key := bytes.Repeat([]byte{0x31}, 16), newKey(5)
	position := share.OwnerPosition{Version: 3, HeadID: [32]byte{9}, Folder: "Food", Keys: share.Keys{}.Add(0, newKey(1))}
	sealed, err := share.SealOwnerPosition(rand.Reader, key, shareID, position)
	if err != nil {
		t.Fatal(err)
	}

	opened, err := share.OpenOwnerPosition(key, shareID, sealed)

	if err != nil || opened.Version != 3 || opened.HeadID != position.HeadID || opened.Folder != "Food" || len(opened.Keys) != 1 {
		t.Fatalf("position = %+v, error = %v, want %+v", opened, err, position)
	}
	if _, err := share.OpenOwnerPosition(newKey(6), shareID, sealed); !errors.Is(err, share.ErrCannotOpen) {
		t.Errorf("open with another key: error = %v, want ErrCannotOpen", err)
	}
	if _, err := share.OpenOwnerPosition(key, bytes.Repeat([]byte{0x32}, 16), sealed); !errors.Is(err, share.ErrCannotOpen) {
		t.Errorf("open for another share: error = %v, want ErrCannotOpen", err)
	}
}
