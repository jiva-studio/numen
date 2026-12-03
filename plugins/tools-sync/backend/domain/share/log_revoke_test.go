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

func followWith(ctx context.Context, rules share.Rules, entries []*share.LogEntry) (share.Position, error) {
	follower := share.NewFollower(rules, share.Position{})
	err := follower.Follow(ctx, entries)
	return follower.GetPosition(), err
}

func TestFollower_FollowsALogWhoseHeadARevokedDeviceWroteAtItsBoundary(t *testing.T) {
	w := newWorld(t)
	_, rules := w.revokeLaptop(t, []identity.LogPosition{w.getBoundary(3)})

	position, err := followWith(t.Context(), rules, w.entries)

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

	position, err := followWith(t.Context(), rules, w.entries)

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

			_, err := followWith(t.Context(), rules, w.entries)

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
