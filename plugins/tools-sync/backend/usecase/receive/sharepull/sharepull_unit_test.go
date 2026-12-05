package sharepull

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/identity"
	domainshare "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/trust"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/syncformat"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/receivetest"
)

func TestPullShare_RejectsUnreceivedEndedAndLinkErrors(t *testing.T) {
	t.Parallel()

	t.Run("read link error", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		h.links.readErr = errFakePullBoom
		_, err := h.uc.Execute(t.Context(), testPullVault)
		if !errors.Is(err, errFakePullBoom) {
			t.Fatalf("err = %v, want %v", err, errFakePullBoom)
		}
	})

	t.Run("not connected link", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		h.links.readErr = vaultlink.ErrNotConnected
		_, err := h.uc.Execute(t.Context(), testPullVault)
		if !errors.Is(err, errNotReceived) {
			t.Fatalf("err = %v, want %v", err, errNotReceived)
		}
	})

	t.Run("own vault link", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		h.links.link.Kind = vaultlink.KindOwn
		_, err := h.uc.Execute(t.Context(), testPullVault)
		if !errors.Is(err, errNotReceived) {
			t.Fatalf("err = %v, want %v", err, errNotReceived)
		}
	})

	t.Run("nil received record", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		h.links.link.Received = nil
		_, err := h.uc.Execute(t.Context(), testPullVault)
		if !errors.Is(err, errNotReceived) {
			t.Fatalf("err = %v, want %v", err, errNotReceived)
		}
	})

	t.Run("already ended share", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		h.links.link.Received.IsEnded = true
		_, err := h.uc.Execute(t.Context(), testPullVault)
		if !errors.Is(err, domainshare.ErrEnded) {
			t.Fatalf("err = %v, want %v", err, domainshare.ErrEnded)
		}
	})
}

func TestPullShare_PrepareErrors(t *testing.T) {
	t.Parallel()

	t.Run("invalid share root hex", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		h.links.link.Received.ShareRootID = "not-hex!"
		_, err := h.uc.Execute(t.Context(), testPullVault)
		if err == nil || !strings.Contains(err.Error(), "read the share id") {
			t.Fatalf("err = %v, want share id decode error", err)
		}
	})

	t.Run("open sealed keys error", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		h.crypto.OpenErr = errFakePullBoom
		_, err := h.uc.Execute(t.Context(), testPullVault)
		if !errors.Is(err, errFakePullBoom) {
			t.Fatalf("err = %v, want %v", err, errFakePullBoom)
		}
	})

	t.Run("corrupt share keys json", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		h.links.link.Received.SealedKeys = []byte("{bad-json")
		_, err := h.uc.Execute(t.Context(), testPullVault)
		if err == nil {
			t.Fatal("expected error for corrupt share keys JSON")
		}
	})

	t.Run("identity lookup error", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		h.identity.Err = errFakePullBoom
		_, err := h.uc.Execute(t.Context(), testPullVault)
		if !errors.Is(err, errFakePullBoom) {
			t.Fatalf("err = %v, want %v", err, errFakePullBoom)
		}
	})

	t.Run("invalid own chain", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		h.identity.Pub.Chain = []byte("invalid-chain")
		_, err := h.uc.Execute(t.Context(), testPullVault)
		if err == nil {
			t.Fatal("expected error for invalid own chain")
		}
	})

	t.Run("read records error", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		h.records.ReadErr = errFakePullBoom
		_, err := h.uc.Execute(t.Context(), testPullVault)
		if !errors.Is(err, errFakePullBoom) {
			t.Fatalf("err = %v, want %v", err, errFakePullBoom)
		}
	})
}

func TestPullShare_FollowLogBranches(t *testing.T) {
	t.Parallel()

	t.Run("bad head id length", func(t *testing.T) {
		t.Parallel()
		for _, length := range []int{0, 31, 33} {
			h := newPullHarness(t)
			h.links.link.Received.HeadID = bytes.Repeat([]byte{1}, length)
			_, err := h.uc.Execute(t.Context(), testPullVault)
			if !errors.Is(err, errBadHead) {
				t.Fatalf("len %d: err = %v, want %v", length, err, errBadHead)
			}
		}
	})

	t.Run("get log passes version minus one and propagates error", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		h.shares.logErr = errFakePullBoom
		_, err := h.uc.Execute(t.Context(), testPullVault)
		if !errors.Is(err, errFakePullBoom) {
			t.Fatalf("err = %v, want %v", err, errFakePullBoom)
		}
		if len(h.shares.logSinceCalls) != 1 || h.shares.logSinceCalls[0] != 1 {
			t.Fatalf("logSinceCalls = %v, want [1]", h.shares.logSinceCalls)
		}
	})

	t.Run("log rollback detected by ListEntriesAfter", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		h.shares.logEntries = nil
		_, err := h.uc.Execute(t.Context(), testPullVault)
		if !errors.Is(err, domainshare.ErrRolledBack) {
			t.Fatalf("err = %v, want %v", err, domainshare.ErrRolledBack)
		}
	})

	t.Run("shorter owner chain refused", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		extraDevice, err := identity.NewDeviceKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		at := time.Date(2026, time.November, 24, 12, 0, 0, 0, time.UTC)
		longer, err := h.owner.Chain.AppendDevice(h.owner.Device, extraDevice.Public(), "phone", at)
		if err != nil {
			t.Fatal(err)
		}
		h.links.link.Received.OwnerChain = longer.Bytes()
		h.shares.logChain = h.owner.Chain.Bytes()

		_, err = h.uc.Execute(t.Context(), testPullVault)
		if !errors.Is(err, trust.ErrChainRolledBack) {
			t.Fatalf("err = %v, want %v", err, trust.ErrChainRolledBack)
		}
	})

	t.Run("different owner root rejected by NewAuthors", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		stranger := receivetest.NewPerson(t)
		h.shares.logChain = stranger.Chain.Bytes()
		_, err := h.uc.Execute(t.Context(), testPullVault)
		if err == nil {
			t.Fatal("expected error for untrusted owner chain")
		}
	})

	t.Run("follower error on damaged log entry", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		badEntry := &domainshare.LogEntry{
			ShareRootID: h.shareID,
			Version:     3,
			Epoch:       0,
			Kind:        domainshare.LogUpdate,
			AuthorKey:   h.owner.Device.Public().Sign,
			Signature:   bytes.Repeat([]byte{9}, 64),
		}
		h.shares.logEntries = []*domainshare.LogEntry{h.headEntry, badEntry}
		_, err := h.uc.Execute(t.Context(), testPullVault)
		if !errors.Is(err, domainshare.ErrDamagedLog) {
			t.Fatalf("err = %v, want %v", err, domainshare.ErrDamagedLog)
		}
	})

	t.Run("rotate entry seals new keys and updates name and epoch", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		var epochKey1 [32]byte
		for i := range epochKey1 {
			epochKey1[i] = byte(0x80 + i)
		}
		sealPlain := append(binary.BigEndian.AppendUint32(nil, 1), epochKey1[:]...)
		body, err := syncformat.New().SealBody(rand.Reader, epochKey1, h.shareID, 1, domainshare.Body{Name: "Renamed"})
		if err != nil {
			t.Fatal(err)
		}
		rotate := h.makeLogEntry(
			h.headEntry,
			domainshare.LogRotate,
			1,
			nil,
			&epochKey1,
			body,
		)
		h.shares.logEntries = []*domainshare.LogEntry{h.headEntry, rotate}
		h.shares.logSeal = &domainshare.ReaderSeal{Epoch: 1, Sealed: sealPlain}

		_, err = h.uc.Execute(t.Context(), testPullVault)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if h.crypto.SealCalls != 1 {
			t.Fatalf("sealCalls = %d, want 1", h.crypto.SealCalls)
		}
		if h.links.link.Received.Epoch != 1 || h.links.link.Received.Name != "Renamed" || h.links.link.Received.ServerVersion != 3 {
			t.Fatalf("link.Received = %+v, want epoch 1, name Renamed, version 3", h.links.link.Received)
		}
		parsedKeys, err := syncformat.New().ParseKeys(h.links.link.Received.SealedKeys)
		if err != nil {
			t.Fatal(err)
		}
		if got, ok := parsedKeys.Get(1); !ok || got != epochKey1 {
			t.Fatalf("epoch 1 key not persisted: ok=%v", ok)
		}
	})

	t.Run("rotate entry sealKeys error", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		var epochKey1 [32]byte
		sealPlain := append(binary.BigEndian.AppendUint32(nil, 1), epochKey1[:]...)
		rotate := h.makeLogEntry(
			h.headEntry,
			domainshare.LogRotate,
			1,
			nil,
			&epochKey1,
			nil,
		)
		h.shares.logEntries = []*domainshare.LogEntry{h.headEntry, rotate}
		h.shares.logSeal = &domainshare.ReaderSeal{Epoch: 1, Sealed: sealPlain}
		h.crypto.SealErr = errFakePullBoom

		_, err := h.uc.Execute(t.Context(), testPullVault)
		if !errors.Is(err, errFakePullBoom) {
			t.Fatalf("err = %v, want %v", err, errFakePullBoom)
		}
	})

	t.Run("no new keys skips sealData", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		_, err := h.uc.Execute(t.Context(), testPullVault)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if h.crypto.SealCalls != 0 {
			t.Fatalf("sealCalls = %d, want 0", h.crypto.SealCalls)
		}
	})

	t.Run("followLog writeLink error stops before pages", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		h.links.updateErr = errFakePullBoom
		h.links.updateErrAt = 1
		_, err := h.uc.Execute(t.Context(), testPullVault)
		if !errors.Is(err, errFakePullBoom) {
			t.Fatalf("err = %v, want %v", err, errFakePullBoom)
		}
		if h.shares.pageCalls != 0 {
			t.Fatalf("pageCalls = %d, want 0", h.shares.pageCalls)
		}
	})

	t.Run("close log entry ends share and skips pages", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		closeEntry := h.makeLogEntry(h.headEntry, domainshare.LogClose, 0, nil, nil, nil)
		h.shares.logEntries = []*domainshare.LogEntry{h.headEntry, closeEntry}

		_, err := h.uc.Execute(t.Context(), testPullVault)
		if !errors.Is(err, domainshare.ErrEnded) {
			t.Fatalf("err = %v, want %v", err, domainshare.ErrEnded)
		}
		if !h.links.link.Received.IsEnded {
			t.Fatal("expected IsEnded to be persisted as true")
		}
		if h.shares.pageCalls != 0 {
			t.Fatalf("pageCalls = %d, want 0", h.shares.pageCalls)
		}
	})

	t.Run("server EndedError marks link ended and formats version", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		h.shares.pageErr = domainshare.EndedError{Version: 7}

		_, err := h.uc.Execute(t.Context(), testPullVault)
		if !errors.Is(err, domainshare.ErrEnded) || !strings.Contains(err.Error(), "7") {
			t.Fatalf("err = %v, want ErrEnded at version 7", err)
		}
		if !h.links.link.Received.IsEnded {
			t.Fatal("expected IsEnded to be true")
		}
	})

	t.Run("server EndedError propagates writeLink failure", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		h.shares.pageErr = domainshare.EndedError{Version: 7}
		h.links.updateErr = errFakePullBoom
		h.links.updateErrAt = 2

		_, err := h.uc.Execute(t.Context(), testPullVault)
		if !errors.Is(err, errFakePullBoom) {
			t.Fatalf("err = %v, want %v", err, errFakePullBoom)
		}
	})
}
