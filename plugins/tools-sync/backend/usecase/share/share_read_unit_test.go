package share

import (
	"bytes"
	"encoding/hex"
	"errors"
	"testing"

	domainshare "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
)

func TestGetRemoteAndRewrapFolder_ReadTheLinkAndTheAuthors(t *testing.T) {
	t.Parallel()
	sentinel := errors.New("boom")

	t.Run("getRemote maps not connected, received, bad hex, read error, and valid link", func(t *testing.T) {
		t.Parallel()
		env := newShareEnv(t)
		got, err := newReadShares(env.deps).GetRemote(t.Context(), unitShareVault)
		if err != nil || !bytes.Equal(got, env.remote) {
			t.Fatalf("getRemote valid got (%x, %v), want (%x, nil)", got, err, env.remote)
		}

		env.links.readErr = vaultlink.ErrNotConnected
		if _, err := newReadShares(env.deps).GetRemote(t.Context(), unitShareVault); !errors.Is(err, domainshare.ErrNotConnected) {
			t.Fatalf("err = %v, want ErrNotConnected", err)
		}

		env.links.readErr = sentinel
		if _, err := newReadShares(env.deps).GetRemote(t.Context(), unitShareVault); !errors.Is(err, sentinel) {
			t.Fatalf("err = %v, want %v", err, sentinel)
		}

		env.links.readErr = nil
		env.links.link.Kind = vaultlink.KindReceived
		if _, err := newReadShares(env.deps).GetRemote(t.Context(), unitShareVault); !errors.Is(err, domainshare.ErrReceivedVault) {
			t.Fatalf("err = %v, want ErrReceivedVault", err)
		}

		env.links.link.Kind = vaultlink.KindOwn
		env.links.link.RemoteVaultID = "not-hex!"
		if _, err := newReadShares(env.deps).GetRemote(t.Context(), unitShareVault); err == nil {
			t.Fatalf("expected hex decode error")
		}
	})

	t.Run("RewrapFolder handles identity, chain, and trust errors of the authors", func(t *testing.T) {
		t.Parallel()
		env := newShareEnv(t)
		root := domainshare.Root{ID: bytes.Repeat([]byte{6}, 16), VaultID: env.remote, Folder: "Docs", Keys: domainshare.Keys{}.Add(0, [32]byte{1}), Version: 1}
		rewrapFolder := func() error { return NewRewrapFolder(env.deps.wire()).Execute(t.Context(), unitShareVault, root) }

		if err := rewrapFolder(); err != nil {
			t.Fatalf("RewrapFolder err = %v, want nil", err)
		}

		env.id.idErr = sentinel
		if err := rewrapFolder(); !errors.Is(err, sentinel) {
			t.Fatalf("identity err = %v, want %v", err, sentinel)
		}

		env.id.idErr = nil
		env.chain.err = sentinel
		if err := rewrapFolder(); !errors.Is(err, sentinel) {
			t.Fatalf("chain err = %v, want %v", err, sentinel)
		}

		env.chain.err = nil
		env.chain.chain = []byte("invalid-chain")
		if err := rewrapFolder(); err == nil {
			t.Fatalf("expected invalid chain error")
		}
	})
}

func TestReadShares_ExecuteAndReadRoot(t *testing.T) {
	t.Parallel()
	sentinel := errors.New("boom")

	t.Run("returns nil for not-connected and received vaults", func(t *testing.T) {
		t.Parallel()
		env := newShareEnv(t)
		env.links.readErr = vaultlink.ErrNotConnected
		roots, err := newReadShares(env.deps).Execute(t.Context(), unitShareVault)
		if err != nil || roots != nil {
			t.Fatalf("not connected got (%+v, %v), want (nil, nil)", roots, err)
		}

		env.links.readErr = nil
		env.links.link.Kind = vaultlink.KindReceived
		roots, err = newReadShares(env.deps).Execute(t.Context(), unitShareVault)
		if err != nil || roots != nil {
			t.Fatalf("received got (%+v, %v), want (nil, nil)", roots, err)
		}
	})

	t.Run("propagates remote, list, states, identity errors", func(t *testing.T) {
		t.Parallel()
		env := newShareEnv(t)
		env.links.readErr = sentinel
		if _, err := newReadShares(env.deps).Execute(t.Context(), unitShareVault); !errors.Is(err, sentinel) {
			t.Fatalf("readLink err = %v, want %v", err, sentinel)
		}

		env.links.readErr = nil
		env.shares.listErr = sentinel
		if _, err := newReadShares(env.deps).Execute(t.Context(), unitShareVault); !errors.Is(err, sentinel) {
			t.Fatalf("list err = %v, want %v", err, sentinel)
		}

		env.shares.listErr = nil
		env.states.readErr = sentinel
		if _, err := newReadShares(env.deps).Execute(t.Context(), unitShareVault); !errors.Is(err, sentinel) {
			t.Fatalf("states err = %v, want %v", err, sentinel)
		}

		env.states.readErr = nil
		env.id.idErr = sentinel
		if _, err := newReadShares(env.deps).Execute(t.Context(), unitShareVault); !errors.Is(err, sentinel) {
			t.Fatalf("identity err = %v, want %v", err, sentinel)
		}
	})

	t.Run("filters by vault, selects last entry, sets since, normalizes folder, resolves phase and closed", func(t *testing.T) {
		t.Parallel()
		env := newShareEnv(t)
		shareA := []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
		shareB := []byte{2, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
		otherVault := []byte{9, 9, 9, 9}
		var k0 [32]byte
		k0[0] = 7
		entryA1 := env.makeCreateEntry(t, shareA, "/Docs/", k0)
		entryA2 := env.makeNextEntry(t, entryA1, domainshare.LogClose, nil, domainshare.OwnerBody{})
		entryB1 := env.makeCreateEntry(t, shareB, "Notes", k0)

		env.shares.summaries = []domainshare.Summary{
			{ShareRootID: []byte("ignored"), VaultID: otherVault, HeadVersion: 1},
			{ShareRootID: shareA, VaultID: env.remote, HeadVersion: 2, IsClosed: false},
			{ShareRootID: shareB, VaultID: env.remote, HeadVersion: 1, IsClosed: true},
		}
		env.shares.logs[hex.EncodeToString(shareA)] = []*domainshare.LogEntry{entryA1, entryA2}
		env.shares.logs[hex.EncodeToString(shareB)] = []*domainshare.LogEntry{entryB1}
		env.states.states = []domainshare.Progress{{ShareRootID: hex.EncodeToString(shareA), Phase: domainshare.PhaseCreated}}

		roots, err := newReadShares(env.deps).Execute(t.Context(), unitShareVault)
		if err != nil {
			t.Fatalf("Execute err = %v", err)
		}
		if len(roots) != 2 {
			t.Fatalf("len(roots) = %d, want 2", len(roots))
		}
		if roots[0].Folder != "Docs" || roots[0].Version != 2 || !roots[0].IsClosed || roots[0].Phase != domainshare.PhaseCreated {
			t.Errorf("roots[0] = %+v", roots[0])
		}
		if roots[1].Folder != "Notes" || roots[1].Version != 1 || !roots[1].IsClosed || roots[1].Phase != domainshare.PhaseActive {
			t.Errorf("roots[1] = %+v", roots[1])
		}
		if env.shares.lastSince != 0 {
			t.Errorf("lastSince of a share with no cached state was %d, want 0", env.shares.lastSince)
		}
	})

	t.Run("readRoot follows the whole log of an uncached share and refuses a damaged one", func(t *testing.T) {
		t.Parallel()
		shareID := []byte{1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1}
		var k0 [32]byte
		summary := domainshare.Summary{ShareRootID: shareID, VaultID: nil, HeadVersion: 1}
		readRoot := func(env *shareEnv, summary domainshare.Summary) (domainshare.Root, error) {
			summary.VaultID = env.remote
			env.shares.summaries = []domainshare.Summary{summary}
			roots, err := newReadShares(env.deps).ReadRemote(t.Context(), env.remote)
			if err != nil || len(roots) != 1 {
				return domainshare.Root{}, err
			}
			return roots[0], nil
		}

		t.Run("an uncached share at version 3 is read from version 0", func(t *testing.T) {
			t.Parallel()
			env := newShareEnv(t)
			created := env.makeCreateEntry(t, shareID, "A", k0)
			renamed := env.makeNextEntry(t, created, domainshare.LogUpdate, nil, domainshare.OwnerBody{Folder: "B"})
			again := env.makeNextEntry(t, renamed, domainshare.LogUpdate, nil, domainshare.OwnerBody{Folder: "C"})
			env.shares.logs[hex.EncodeToString(shareID)] = []*domainshare.LogEntry{created, renamed, again}
			root, err := readRoot(env, domainshare.Summary{ShareRootID: shareID, VaultID: env.remote, HeadVersion: 3})
			if err != nil || root.Version != 3 || root.Folder != "C" || env.shares.lastSince != 0 {
				t.Fatalf("got (v=%d, folder=%q, since=%d, err=%v), want (3, C, 0, nil)", root.Version, root.Folder, env.shares.lastSince, err)
			}
		})

		t.Run("GetLog error and empty log", func(t *testing.T) {
			t.Parallel()
			env := newShareEnv(t)
			env.shares.getLogErr = sentinel
			if _, err := readRoot(env, summary); !errors.Is(err, sentinel) {
				t.Fatalf("GetLog err = %v, want %v", err, sentinel)
			}

			env.shares.getLogErr = nil
			if _, err := readRoot(env, summary); err == nil || errors.Is(err, sentinel) {
				t.Fatalf("empty log err = %v, want the error of a log with no head", err)
			}
		})

		t.Run("bad server chain", func(t *testing.T) {
			t.Parallel()
			env := newShareEnv(t)
			entry := env.makeCreateEntry(t, shareID, "A", k0)
			env.shares.logs[hex.EncodeToString(shareID)] = []*domainshare.LogEntry{entry}
			env.shares.logChain = []byte("corrupt")
			if _, err := readRoot(env, summary); err == nil {
				t.Fatalf("expected bad chain error")
			}
		})

		t.Run("an entry that does not verify damages the log", func(t *testing.T) {
			t.Parallel()
			cases := []struct {
				name  string
				setup func(env *shareEnv, entry *domainshare.LogEntry)
			}{
				{"CheckEntry error", func(env *shareEnv, _ *domainshare.LogEntry) { env.shareFmt.checkErr = errors.New("bad") }},
				{"wrong ShareRootID", func(_ *shareEnv, entry *domainshare.LogEntry) { entry.ShareRootID = []byte("other-share-id00") }},
				{"short signature", func(_ *shareEnv, entry *domainshare.LogEntry) { entry.Signature = make([]byte, 63) }},
				{"untrusted author", func(_ *shareEnv, entry *domainshare.LogEntry) { entry.AuthorKey = make([]byte, 32) }},
				{"invalid signature", func(env *shareEnv, _ *domainshare.LogEntry) { env.shareFmt.forceBadSig = true }},
				{"key commitment of another key", func(env *shareEnv, entry *domainshare.LogEntry) {
					other := domainshare.GetKeyCommitment([32]byte{1}, shareID, 0)
					entry.KeyCommitment = other[:]
					entry.Signature = computeTestSig(env.acc.deviceKey, env.shareFmt.GetEntryMessage(entry))
				}},
			}
			for _, tc := range cases {
				env := newShareEnv(t)
				entry := env.makeCreateEntry(t, shareID, "A", k0)
				tc.setup(env, entry)
				env.shares.logs[hex.EncodeToString(shareID)] = []*domainshare.LogEntry{entry}
				if _, err := readRoot(env, summary); !errors.Is(err, domainshare.ErrDamagedLog) {
					t.Errorf("%s: err = %v, want ErrDamagedLog", tc.name, err)
				}
			}
		})

		t.Run("OpenData error and invalid owner body JSON", func(t *testing.T) {
			t.Parallel()
			env := newShareEnv(t)
			entry := env.makeCreateEntry(t, shareID, "A", k0)
			env.shares.logs[hex.EncodeToString(shareID)] = []*domainshare.LogEntry{entry}
			env.crypto.openErr = sentinel
			if _, err := readRoot(env, summary); !errors.Is(err, sentinel) {
				t.Fatalf("OpenData err = %v, want %v", err, sentinel)
			}

			env.crypto.openErr = nil
			badSealed, err := env.crypto.SealData(t.Context(), domainshare.GetOwnerBodyContext(shareID, 1), []byte("{bad-json"))
			if err != nil {
				t.Fatal(err)
			}
			entry.OwnerBody = badSealed
			entry.Signature = computeTestSig(env.acc.deviceKey, env.shareFmt.GetEntryMessage(entry))
			if _, err := readRoot(env, summary); err == nil {
				t.Fatalf("expected ParseOwnerBody error")
			}
		})
	})
}
