package share_test

import (
	"bytes"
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

func (w *world) revokeLaptop(t *testing.T, boundaries []identity.LogPosition) (identity.DeviceKey, share.Rules) {
	t.Helper()
	desktop, err := identity.NewDeviceKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, time.December, 3, 12, 0, 0, 0, time.UTC)
	added, err := w.owner.chain.AppendDevice(w.owner.root, desktop.Public(), "desktop", at)
	if err != nil {
		t.Fatal(err)
	}
	revoked, _, err := added.RevokeDevice(desktop, w.owner.keys, w.owner.device.Public().Sign, boundaries, rand.Reader, at.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	authors, err := trust.NewAuthors(w.owner.chain.Bytes(), revoked.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	rules := w.rules(t)
	rules.Authors = authors
	return desktop, rules
}

func (w *world) getBoundary(version uint64) identity.LogPosition {
	return identity.LogPosition{
		Log: syncprotocol.GetShareLogID(getLogShareID()), Version: version, Hash: (cloud.ShareFormat{}).GetEntryID(w.entries[version-1]),
	}
}

func followWith(t *testing.T, w *world, rules share.Rules, entries []*share.LogEntry) (share.Position, error) {
	t.Helper()
	follower := share.NewFollower(rules, share.Position{})
	err := follower.Follow(t.Context(), entries, w.getServedSeal(t, entries))
	return follower.GetPosition(), err
}

func TestFollower_FollowsALogWhoseHeadARevokedDeviceWroteAtItsBoundary(t *testing.T) {
	w := newWorld(t)
	_, rules := w.revokeLaptop(t, []identity.LogPosition{w.getBoundary(3)})

	position, err := followWith(t, w, rules, w.entries)

	if err != nil || position.Version != 3 || !position.IsActive {
		t.Fatalf("position = %+v, error = %v, want version 3 and an active share", position, err)
	}
	for epoch, want := range w.keys {
		if got, ok := position.Keys.Get(uint32(epoch)); !ok || got != want {
			t.Errorf("key of epoch %d = %x (%v), want %x", epoch, got, ok, want)
		}
	}
}

func TestFollower_FollowsTheEntriesOfAnActiveDeviceAfterTheBoundary(t *testing.T) {
	w := newWorld(t)
	desktop, rules := w.revokeLaptop(t, []identity.LogPosition{w.getBoundary(2)})
	w.sign(w.entries[2], desktop)

	position, err := followWith(t, w, rules, w.entries)

	if err != nil || position.Version != 3 {
		t.Errorf("position = %+v, error = %v, want the entry of the desktop after the boundary followed to version 3", position, err)
	}
}

func TestFollower_RefusesAnEntryOfARevokedDeviceOutsideItsBoundary(t *testing.T) {
	for name, boundaries := range map[string]func(w *world) []identity.LogPosition{
		"an entry past the boundary": func(w *world) []identity.LogPosition { return []identity.LogPosition{w.getBoundary(2)} },
		"another entry at the version of the boundary": func(w *world) []identity.LogPosition {
			boundary := w.getBoundary(3)
			boundary.Hash[0] ^= 0xff
			return []identity.LogPosition{boundary}
		},
		"a revoke with no boundaries": func(*world) []identity.LogPosition { return nil },
		"a revoke with the boundary of another share log only": func(w *world) []identity.LogPosition {
			boundary := w.getBoundary(3)
			boundary.Log = syncprotocol.GetShareLogID(bytes.Repeat([]byte{8}, 16))
			return []identity.LogPosition{boundary}
		},
		"a revoke with the boundary of the catalog only": func(w *world) []identity.LogPosition {
			boundary := w.getBoundary(3)
			boundary.Log = syncprotocol.GetCatalogLogID()
			return []identity.LogPosition{boundary}
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			_, rules := w.revokeLaptop(t, boundaries(w))

			_, err := followWith(t, w, rules, w.entries)

			if !errors.Is(err, share.ErrDamagedLog) {
				t.Errorf("error = %v, want ErrDamagedLog", err)
			}
		})
	}
}

func TestCheckLog_ReturnsTheHeadOfALogWhoseHeadARevokedDeviceWroteAtItsBoundary(t *testing.T) {
	w := newWorld(t)
	_, rules := w.revokeLaptop(t, []identity.LogPosition{w.getBoundary(3)})

	head, err := share.CheckLog(w.entries, rules)

	if err != nil || head.Version != 3 || head.ID != (cloud.ShareFormat{}).GetEntryID(w.entries[2]) {
		t.Errorf("head = %+v, error = %v, want version 3 with the id of the last entry", head, err)
	}
}

func TestCheckLog_RefusesAnEntryOfARevokedDevicePastItsBoundary(t *testing.T) {
	w := newWorld(t)
	_, rules := w.revokeLaptop(t, []identity.LogPosition{w.getBoundary(2)})

	_, err := share.CheckLog(w.entries, rules)

	if !errors.Is(err, share.ErrDamagedLog) {
		t.Errorf("error = %v, want ErrDamagedLog for the entry the revoked laptop signed after its boundary", err)
	}
}

func TestCheckLog_RefusesALogThatEndsBeforeTheBoundaryOfARevokedDevice(t *testing.T) {
	w := newWorld(t)
	_, rules := w.revokeLaptop(t, []identity.LogPosition{w.getBoundary(3)})

	_, err := share.CheckLog(w.forgeFirstEntries(w.owner.device), rules)

	if !errors.Is(err, share.ErrDamagedLog) {
		t.Errorf("error = %v, want ErrDamagedLog for entries of the revoked device in a log short of its boundary", err)
	}
}

func (w *world) forgeFirstEntries(device identity.DeviceKey) []*share.LogEntry {
	forged := clone(w.entries[:2])
	forged[0].VaultID = bytes.Repeat([]byte{6}, 16)
	w.sign(forged[0], device)
	forged[1].PrevHash = mustPrev(forged[0])
	w.sign(forged[1], device)
	return forged
}

func TestFollower_RefusesALogThatEndsBeforeTheBoundaryOfARevokedDevice(t *testing.T) {
	for name, serve := range map[string]func(w *world) []*share.LogEntry{
		"entries the revoked device signed anew": func(w *world) []*share.LogEntry { return w.forgeFirstEntries(w.owner.device) },
		"the first entries of the log":           func(w *world) []*share.LogEntry { return w.entries[:2] },
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			_, rules := w.revokeLaptop(t, []identity.LogPosition{w.getBoundary(3)})

			_, err := followWith(t, w, rules, serve(w))

			if !errors.Is(err, share.ErrDamagedLog) {
				t.Errorf("error = %v, want ErrDamagedLog for entries of the revoked device in a log short of its boundary", err)
			}
		})
	}
}

func TestFollower_RefusesAnotherEntryOfAnActiveDeviceAtTheBoundaryOfARevokedDevice(t *testing.T) {
	w := newWorld(t)
	desktop, rules := w.revokeLaptop(t, []identity.LogPosition{w.getBoundary(3)})
	w.sign(w.entries[2], desktop)

	_, err := followWith(t, w, rules, w.entries)

	if !errors.Is(err, share.ErrDamagedLog) {
		t.Errorf("error = %v, want ErrDamagedLog for a log whose entry at the boundary version is not the recorded one", err)
	}
}

func TestFollower_ContinuesToTheBoundaryFromAPositionVerifiedBeforeTheRevoke(t *testing.T) {
	for name, test := range map[string]struct {
		served  func(w *world) []*share.LogEntry
		isValid bool
	}{
		"entries that reach the boundary":      {served: func(w *world) []*share.LogEntry { return w.entries[1:] }, isValid: true},
		"entries that end before the boundary": {served: func(w *world) []*share.LogEntry { return w.entries[1:2] }, isValid: false},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			before := share.NewFollower(w.rules(t), share.Position{})
			if err := before.Follow(t.Context(), w.entries[:1], nil); err != nil {
				t.Fatal(err)
			}
			_, rules := w.revokeLaptop(t, []identity.LogPosition{w.getBoundary(3)})

			served := test.served(w)
			err := share.NewFollower(rules, before.GetPosition()).Follow(t.Context(), served, w.getServedSeal(t, served))

			if test.isValid && err != nil {
				t.Errorf("error = %v, want the entries of the revoked device up to its boundary followed", err)
			}
			if !test.isValid && !errors.Is(err, share.ErrDamagedLog) {
				t.Errorf("error = %v, want ErrDamagedLog for entries of the revoked device short of its boundary", err)
			}
		})
	}
}

func TestFollower_ContinuesFromAPositionVerifiedPastTheBoundary(t *testing.T) {
	w := newWorld(t)
	desktop, rules := w.revokeLaptop(t, []identity.LogPosition{w.getBoundary(2)})
	w.sign(w.entries[2], desktop)
	first := share.NewFollower(rules, share.Position{})
	if err := first.Follow(t.Context(), w.entries, w.getServedSeal(t, w.entries)); err != nil {
		t.Fatal(err)
	}
	w.append(t, &share.LogEntry{Kind: share.LogClose, Epoch: 1})
	w.sign(w.entries[3], desktop)

	next := share.NewFollower(rules, first.GetPosition())
	err := next.Follow(t.Context(), w.entries[3:], nil)

	if err != nil || next.GetPosition().Version != 4 {
		t.Errorf("position = %+v, error = %v, want the entry of the desktop followed to version 4", next.GetPosition(), err)
	}
}
