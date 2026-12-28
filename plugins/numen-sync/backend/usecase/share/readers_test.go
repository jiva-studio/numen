package share

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	domainshare "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/trust"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/syncformat"
)

func addActiveShareFixture(
	t *testing.T,
	env *shareEnv,
	shareID []byte,
	folder string,
	key [32]byte,
	readers []domainshare.Reader,
	phase domainshare.Phase,
) {
	t.Helper()
	var removed []domainshare.Reader
	for _, reader := range readers {
		if !reader.IsActive() {
			removed = append(removed, reader)
		}
	}
	keys := make([][32]byte, 0, len(removed)+1)
	for i := range removed {
		keys = append(keys, [32]byte(bytes.Repeat([]byte{byte(0xa0 + i)}, 32)))
	}
	keys = append(keys, key)
	l := &ownerLog{env: env, shareID: shareID, keys: keys[:1], readers: map[string]logReader{}, at: env.deps.Clock.Now().Add(-time.Hour)}
	env.shares.summaries = append(env.shares.summaries, domainshare.Summary{ShareRootID: shareID, VaultID: env.remote, HeadVersion: 0})
	l.append(t, domainshare.LogCreate, nil, nil, domainshare.OwnerBody{Folder: folder, Key: keys[0][:]})
	for _, reader := range readers {
		added := reader
		added.AddedAt, added.RemovedAt = time.Time{}, time.Time{}
		l.at = reader.AddedAt
		l.append(t, domainshare.LogAddReader, reader.Root, nil, domainshare.OwnerBody{Reader: &added})
	}
	for _, reader := range removed {
		epoch := checkedint.ClampUint32(len(l.keys))
		previous, err := syncformat.New().SealPreviousKey(rand.Reader, keys[epoch], keys[epoch-1], shareID, epoch)
		if err != nil {
			t.Fatal(err)
		}
		l.keys = keys[:epoch+1]
		l.at = reader.RemovedAt
		l.append(t, domainshare.LogRemoveReader, reader.Root, previous, domainshare.OwnerBody{Key: keys[epoch][:]})
	}
	if phase != "" {
		env.states.states = append(env.states.states, domainshare.Progress{
			ShareRootID: hex.EncodeToString(shareID),
			Phase:       phase,
		})
	}
}

func readShares(t *testing.T, env *shareEnv) {
	t.Helper()
	if _, err := newReadShares(env.deps).Execute(t.Context(), unitShareVault); err != nil {
		t.Fatal(err)
	}
}

func newLogReader(chain identity.Chain, label string, addedAt time.Time) domainshare.Reader {
	box := chain.GetKeyHistory().AccountBoxKey()
	return domainshare.Reader{
		Root: chain.Root().Sign, Box: box[:], Label: label, Fingerprint: chain.Root().Fingerprint().String(), AddedAt: addedAt,
	}
}

func openAppendedOwnerBody(t *testing.T, env *shareEnv, entry *domainshare.LogEntry) domainshare.OwnerBody {
	t.Helper()
	plain, err := env.crypto.OpenData(t.Context(), domainshare.GetOwnerBodyContext(entry.ShareRootID, entry.Version), entry.OwnerBody)
	if err != nil {
		t.Fatalf("open owner body: %v", err)
	}
	body, err := syncformat.New().ParseOwnerBody(plain)
	if err != nil {
		t.Fatalf("parse owner body: %v", err)
	}
	return body
}

func readFoodRoot(t *testing.T, env *shareEnv) domainshare.Root {
	t.Helper()
	roots, err := newReadShares(env.deps).Execute(t.Context(), unitShareVault)
	if err != nil {
		t.Fatalf("read the shares: %v", err)
	}
	for _, root := range roots {
		if root.Folder == "Food" {
			return root
		}
	}
	t.Fatalf("roots = %+v, want the share of Food", roots)
	return domainshare.Root{}
}

func findReader(t *testing.T, readers []domainshare.Reader, root []byte) domainshare.Reader {
	t.Helper()
	for _, reader := range readers {
		if bytes.Equal(reader.Root, root) {
			return reader
		}
	}
	t.Fatalf("readers = %+v, want the reader %x", readers, root)
	return domainshare.Reader{}
}

func makeReaderAccount(t *testing.T) (identity.Chain, string) {
	t.Helper()
	acc := newTestAccount(t)
	chain, err := identity.ParseChain(acc.chain)
	if err != nil {
		t.Fatal(err)
	}
	return chain, domainshare.NewReaderCode(acc.chain)
}

func TestAddReader_RejectsBadCode(t *testing.T) {
	env := newShareEnv(t)
	_, err := NewAddReader(env.deps.wire()).Execute(t.Context(), AddReaderInput{
		VaultID: unitShareVault,
		Folder:  "Food",
		Code:    "not-a-reader-code",
		Label:   "Anna",
	})
	if !errors.Is(err, domainshare.ErrBadCode) {
		t.Fatalf("err = %v, want ErrBadCode", err)
	}
}

func TestAddReader_PropagatesIdentityError(t *testing.T) {
	env := newShareEnv(t)
	_, code := makeReaderAccount(t)
	wantErr := errors.New("identity read failure")
	env.id.idErr = wantErr

	_, err := NewAddReader(env.deps.wire()).Execute(t.Context(), AddReaderInput{
		VaultID: unitShareVault,
		Folder:  "Food",
		Code:    code,
		Label:   "Anna",
	})
	if !errors.Is(err, wantErr) {
		t.Fatalf("err = %v, want %v", err, wantErr)
	}
}

func TestAddReader_RejectsCorruptOwnChain(t *testing.T) {
	env := newShareEnv(t)
	_, code := makeReaderAccount(t)
	env.id.id.Chain = []byte("corrupt-chain")

	_, err := NewAddReader(env.deps.wire()).Execute(t.Context(), AddReaderInput{
		VaultID: unitShareVault,
		Folder:  "Food",
		Code:    code,
		Label:   "Anna",
	})
	if err == nil {
		t.Fatal("expected error for corrupt own chain")
	}
}

func TestAddReader_RejectsOwnIdentity(t *testing.T) {
	env := newShareEnv(t)
	ownCode := domainshare.NewReaderCode(env.acc.chain)

	_, err := NewAddReader(env.deps.wire()).Execute(t.Context(), AddReaderInput{
		VaultID: unitShareVault,
		Folder:  "Food",
		Code:    ownCode,
		Label:   "Self",
	})
	if !errors.Is(err, domainshare.ErrOwnIdentity) {
		t.Fatalf("err = %v, want ErrOwnIdentity", err)
	}
}

func TestAddReader_MissingShareReturnsNotReady(t *testing.T) {
	env := newShareEnv(t)
	_, code := makeReaderAccount(t)

	_, err := NewAddReader(env.deps.wire()).Execute(t.Context(), AddReaderInput{
		VaultID: unitShareVault,
		Folder:  "Food",
		Code:    code,
		Label:   "Anna",
	})
	if !errors.Is(err, domainshare.ErrNotReady) {
		t.Fatalf("err = %v, want ErrNotReady", err)
	}
}

func TestAddReader_CreatedPhaseReturnsNotReady(t *testing.T) {
	env := newShareEnv(t)
	_, code := makeReaderAccount(t)
	shareID := bytes.Repeat([]byte{0x21}, 16)
	addActiveShareFixture(t, env, shareID, "Food", [32]byte(bytes.Repeat([]byte{0x41}, 32)), nil, domainshare.PhaseCreated)

	_, err := NewAddReader(env.deps.wire()).Execute(t.Context(), AddReaderInput{
		VaultID: unitShareVault,
		Folder:  "Food",
		Code:    code,
		Label:   "Anna",
	})
	if !errors.Is(err, domainshare.ErrNotReady) {
		t.Fatalf("err = %v, want ErrNotReady", err)
	}
}

func TestAddReader_CheckReaderErrorsAndConfirm(t *testing.T) {
	env := newShareEnv(t)
	reader1, code1 := makeReaderAccount(t)
	reader2, code2 := makeReaderAccount(t)
	shareID := bytes.Repeat([]byte{0x22}, 16)
	existing := []domainshare.Reader{newLogReader(reader1, "Anna", time.Date(2026, 6, 15, 11, 0, 0, 0, time.UTC))}
	addActiveShareFixture(t, env, shareID, "Food", [32]byte(bytes.Repeat([]byte{0x42}, 32)), existing, domainshare.PhaseActive)

	_, err := NewAddReader(env.deps.wire()).Execute(t.Context(), AddReaderInput{
		VaultID: unitShareVault,
		Folder:  "Food",
		Code:    code1,
		Label:   "Other",
	})
	if !errors.Is(err, domainshare.ErrAlreadyReader) {
		t.Fatalf("duplicate reader err = %v, want ErrAlreadyReader", err)
	}

	_, err = NewAddReader(env.deps.wire()).Execute(t.Context(), AddReaderInput{
		VaultID:     unitShareVault,
		Folder:      "Food",
		Code:        code2,
		Label:       "Anna",
		IsConfirmed: false,
	})
	if !errors.Is(err, domainshare.ErrChangedIdentity) {
		t.Fatalf("unconfirmed label reuse err = %v, want ErrChangedIdentity", err)
	}

	inv, err := NewAddReader(env.deps.wire()).Execute(t.Context(), AddReaderInput{
		VaultID:     unitShareVault,
		Folder:      "Food",
		Code:        code2,
		Label:       "Anna",
		IsConfirmed: true,
	})
	if err != nil {
		t.Fatalf("confirmed label reuse err = %v, want nil", err)
	}
	if inv.Fingerprint != reader2.Root().Fingerprint().String() {
		t.Fatalf("fingerprint = %q, want %q", inv.Fingerprint, reader2.Root().Fingerprint().String())
	}
}

func TestAddReader_PrepareAddRefusesARootWithoutTheKeyOfItsEpoch(t *testing.T) {
	env := newShareEnv(t)
	chain, _ := makeReaderAccount(t)
	root := domainshare.Root{
		ID: bytes.Repeat([]byte{0x23}, 16), Folder: "Food", Epoch: 1, Keys: domainshare.Keys{}.Add(0, [32]byte{1}),
		Phase: domainshare.PhaseRewrapped,
	}

	_, err := NewAddReader(env.deps.wire()).prepareAdd(root, chain, AddReaderInput{VaultID: unitShareVault, Folder: "Food", Label: "Anna"})
	if !errors.Is(err, domainshare.ErrNoKey) {
		t.Fatalf("err = %v, want ErrNoKey", err)
	}
}

func TestAddReader_RefusesALogWhoseCreateHasNoKey(t *testing.T) {
	env := newShareEnv(t)
	_, code := makeReaderAccount(t)
	shareID := bytes.Repeat([]byte{0x23}, 16)
	l := &ownerLog{
		env: env, shareID: shareID, keys: [][32]byte{[32]byte(bytes.Repeat([]byte{0x43}, 32))}, readers: map[string]logReader{},
		at: env.deps.Clock.Now(),
	}
	env.shares.summaries = append(env.shares.summaries, domainshare.Summary{ShareRootID: shareID, VaultID: env.remote, HeadVersion: 0})
	l.append(t, domainshare.LogCreate, nil, nil, domainshare.OwnerBody{Folder: "Food"})

	_, err := NewAddReader(env.deps.wire()).Execute(t.Context(), AddReaderInput{
		VaultID: unitShareVault,
		Folder:  "Food",
		Code:    code,
		Label:   "Anna",
	})
	if !errors.Is(err, domainshare.ErrDamagedLog) || len(env.shares.appended) != 0 {
		t.Fatalf("err = %v with %d appends, want ErrDamagedLog and none", err, len(env.shares.appended))
	}
}

func TestAddReader_SealRandomError(t *testing.T) {
	env := newShareEnv(t)
	_, code := makeReaderAccount(t)
	shareID := bytes.Repeat([]byte{0x24}, 16)
	addActiveShareFixture(t, env, shareID, "Food", [32]byte(bytes.Repeat([]byte{0x44}, 32)), nil, domainshare.PhaseRewrapped)
	randErr := errors.New("random source failed")
	readShares(t, env)
	env.deps.Read.Random = &limitRandom{remaining: 0, err: randErr}

	_, err := NewAddReader(env.deps.wire()).Execute(t.Context(), AddReaderInput{
		VaultID: unitShareVault,
		Folder:  "Food",
		Code:    code,
		Label:   "Anna",
	})
	if !errors.Is(err, randErr) {
		t.Fatalf("err = %v, want %v", err, randErr)
	}
}

func TestAddReader_SetPhaseError(t *testing.T) {
	env := newShareEnv(t)
	_, code := makeReaderAccount(t)
	shareID := bytes.Repeat([]byte{0x25}, 16)
	addActiveShareFixture(t, env, shareID, "Food", [32]byte(bytes.Repeat([]byte{0x45}, 32)), nil, domainshare.PhaseRewrapped)
	writeErr := errors.New("state write failed")
	env.states.writeErr = writeErr

	_, err := NewAddReader(env.deps.wire()).Execute(t.Context(), AddReaderInput{
		VaultID: unitShareVault,
		Folder:  "Food",
		Code:    code,
		Label:   "Anna",
	})
	if !errors.Is(err, writeErr) {
		t.Fatalf("err = %v, want %v", err, writeErr)
	}
}

func TestAddReader_SuccessBuildsEntryAndInvitation(t *testing.T) {
	env := newShareEnv(t)
	readerChain, code := makeReaderAccount(t)
	shareID := bytes.Repeat([]byte{0x26}, 16)
	addActiveShareFixture(t, env, shareID, "Food", [32]byte(bytes.Repeat([]byte{0x46}, 32)), nil, domainshare.PhaseRewrapped)

	inv, err := NewAddReader(env.deps.wire()).Execute(t.Context(), AddReaderInput{
		VaultID: unitShareVault,
		Folder:  "Food",
		Code:    code,
		Label:   "Anna",
	})
	if err != nil {
		t.Fatalf("Execute err = %v", err)
	}
	wantFP := readerChain.Root().Fingerprint()
	if inv.Fingerprint != wantFP.String() {
		t.Fatalf("Fingerprint = %q, want %q", inv.Fingerprint, wantFP.String())
	}
	parsed, err := domainshare.ParseInvitation(inv.Text)
	if err != nil {
		t.Fatalf("ParseInvitation err = %v", err)
	}
	if !bytes.Equal(parsed.ShareRootID, shareID) {
		t.Errorf("ShareRootID = %x, want %x", parsed.ShareRootID, shareID)
	}
	if parsed.ReaderFingerprint != wantFP {
		t.Errorf("ReaderFingerprint = %v, want %v", parsed.ReaderFingerprint, wantFP)
	}
	if !bytes.Equal(parsed.OwnerChain, env.acc.chain) {
		t.Errorf("OwnerChain mismatch")
	}

	if len(env.shares.appended) != 1 {
		t.Fatalf("appended count = %d, want 1", len(env.shares.appended))
	}
	entry := env.shares.appended[0]
	if entry.Kind != domainshare.LogAddReader {
		t.Errorf("Kind = %v, want LogAddReader", entry.Kind)
	}
	if !bytes.Equal(entry.SubjectKey, readerChain.Root().Sign) {
		t.Errorf("SubjectKey mismatch")
	}
	if entry.VaultID != nil {
		t.Errorf("VaultID = %x, want nil", entry.VaultID)
	}
	if entry.Epoch != 0 || entry.Version != 2 {
		t.Errorf("Epoch=%d Version=%d, want 0 and 2", entry.Epoch, entry.Version)
	}
	if entry.PrevKeySeal != nil || entry.KeyCommitment != nil {
		t.Errorf("PrevKeySeal = %x, KeyCommitment = %x, want neither on an add", entry.PrevKeySeal, entry.KeyCommitment)
	}
	seals := env.shares.appendedSeals[0]
	if len(seals) != 1 || !bytes.Equal(seals[0].ReaderKey, readerChain.Root().Sign) || len(seals[0].Sealed) == 0 {
		t.Fatalf("unexpected seals: %+v", seals)
	}

	body := openAppendedOwnerBody(t, env, entry)
	if body.Folder != "" || body.Key != nil || body.Reader == nil {
		t.Fatalf("body = %+v, want the reader alone", body)
	}
	box := readerChain.GetKeyHistory().AccountBoxKey()
	if !bytes.Equal(body.Reader.Root, readerChain.Root().Sign) || !bytes.Equal(body.Reader.Box, box[:]) {
		t.Errorf("reader root or account box key mismatch")
	}
	if body.Reader.Label != "Anna" || body.Reader.Fingerprint != wantFP.String() {
		t.Errorf("reader label=%q fp=%q", body.Reader.Label, body.Reader.Fingerprint)
	}
	if !body.At.Equal(env.deps.Clock.Now().UTC()) {
		t.Errorf("At = %v, want %v", body.At, env.deps.Clock.Now().UTC())
	}

	added := findReader(t, readFoodRoot(t, env).Readers, readerChain.Root().Sign)
	if !added.AddedAt.Equal(env.deps.Clock.Now().UTC()) || !added.RemovedAt.IsZero() {
		t.Errorf("AddedAt=%v RemovedAt=%v", added.AddedAt, added.RemovedAt)
	}

	if len(env.states.states) != 1 || env.states.states[0].Phase != domainshare.PhaseActive {
		t.Fatalf("states = %+v, want PhaseActive", env.states.states)
	}
}

func TestRemoveReader_MissingShareReturnsNotShared(t *testing.T) {
	env := newShareEnv(t)
	err := NewRemoveReader(env.deps.wire()).Execute(t.Context(), unitShareVault, "Food", "000000111111")
	if !errors.Is(err, domainshare.ErrNotShared) {
		t.Fatalf("err = %v, want ErrNotShared", err)
	}
}

func TestRemoveReader_UnknownFingerprintReturnsErrUnknownReader(t *testing.T) {
	env := newShareEnv(t)
	shareID := bytes.Repeat([]byte{0x31}, 16)
	addActiveShareFixture(t, env, shareID, "Food", [32]byte(bytes.Repeat([]byte{0x51}, 32)), nil, domainshare.PhaseActive)

	err := NewRemoveReader(env.deps.wire()).Execute(t.Context(), unitShareVault, "Food", "000000111111")
	if !errors.Is(err, domainshare.ErrUnknownReader) {
		t.Fatalf("err = %v, want ErrUnknownReader", err)
	}
}

func TestRemoveReader_RotationErrors(t *testing.T) {
	reader1, _ := makeReaderAccount(t)
	reader2, _ := makeReaderAccount(t)
	shareID := bytes.Repeat([]byte{0x32}, 16)
	shareKey := [32]byte(bytes.Repeat([]byte{0x52}, 32))
	addedAt := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)

	t.Run("missing epoch key", func(t *testing.T) {
		env := newShareEnv(t)
		root := domainshare.Root{
			ID: shareID, Folder: "Food", Epoch: 1, Keys: domainshare.Keys{}.Add(0, shareKey),
			Readers: []domainshare.Reader{newLogReader(reader1, "A", addedAt)},
		}
		if _, err := newRotation(env.deps).Prepare(t.Context(), root, reader1.Root().Sign); !errors.Is(err, domainshare.ErrNoKey) {
			t.Fatalf("err = %v, want ErrNoKey", err)
		}
	})

	t.Run("new key random error", func(t *testing.T) {
		env := newShareEnv(t)
		readers := []domainshare.Reader{newLogReader(reader1, "A", addedAt)}
		addActiveShareFixture(t, env, shareID, "Food", shareKey, readers, domainshare.PhaseActive)
		randErr := errors.New("fresh key rand failed")
		readShares(t, env)
		env.deps.Read.Random = &limitRandom{remaining: 0, err: randErr}

		err := NewRemoveReader(env.deps.wire()).Execute(t.Context(), unitShareVault, "Food", reader1.Root().Fingerprint().String())
		if !errors.Is(err, randErr) {
			t.Fatalf("err = %v, want %v", err, randErr)
		}
	})

	t.Run("seal previous key random error", func(t *testing.T) {
		env := newShareEnv(t)
		readers := []domainshare.Reader{newLogReader(reader1, "A", addedAt)}
		addActiveShareFixture(t, env, shareID, "Food", shareKey, readers, domainshare.PhaseActive)
		randErr := errors.New("prev key nonce failed")
		readShares(t, env)
		env.deps.Read.Random = &limitRandom{remaining: 32, err: randErr}

		err := NewRemoveReader(env.deps.wire()).Execute(t.Context(), unitShareVault, "Food", reader1.Root().Fingerprint().String())
		if !errors.Is(err, randErr) {
			t.Fatalf("err = %v, want %v", err, randErr)
		}
	})

	t.Run("remaining reader without an account box key", func(t *testing.T) {
		env := newShareEnv(t)
		broken := newLogReader(reader2, "B", addedAt)
		broken.Box = []byte("bad-box")
		readers := []domainshare.Reader{newLogReader(reader1, "A", addedAt), broken}
		addActiveShareFixture(t, env, shareID, "Food", shareKey, readers, domainshare.PhaseActive)

		err := NewRemoveReader(env.deps.wire()).Execute(t.Context(), unitShareVault, "Food", reader1.Root().Fingerprint().String())
		if err == nil || len(env.shares.appended) != 0 {
			t.Fatalf("err = %v with %d appends, want an error and none", err, len(env.shares.appended))
		}
	})

	t.Run("seal to remaining reader random error", func(t *testing.T) {
		env := newShareEnv(t)
		readers := []domainshare.Reader{newLogReader(reader1, "A", addedAt), newLogReader(reader2, "B", addedAt)}
		addActiveShareFixture(t, env, shareID, "Food", shareKey, readers, domainshare.PhaseActive)
		randErr := errors.New("seal to reader failed")
		readShares(t, env)
		env.deps.Read.Random = &limitRandom{remaining: 32 + 24, err: randErr}

		err := NewRemoveReader(env.deps.wire()).Execute(t.Context(), unitShareVault, "Food", reader1.Root().Fingerprint().String())
		if !errors.Is(err, randErr) {
			t.Fatalf("err = %v, want %v", err, randErr)
		}
	})
}

func TestRemoveReader_SuccessRotatesEpochAndSealsRemainingOnly(t *testing.T) {
	env := newShareEnv(t)
	reader1, _ := makeReaderAccount(t)
	reader2, _ := makeReaderAccount(t)
	reader3, _ := makeReaderAccount(t)
	shareID := bytes.Repeat([]byte{0x33}, 16)
	oldKey := [32]byte(bytes.Repeat([]byte{0x53}, 32))
	addedAt := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	earlierRemoved := time.Date(2026, 6, 15, 11, 0, 0, 0, time.UTC)
	removedEarlier := newLogReader(reader3, "Clara", addedAt)
	removedEarlier.RemovedAt = earlierRemoved
	readers := []domainshare.Reader{newLogReader(reader1, "Anna", addedAt), newLogReader(reader2, "Boris", addedAt), removedEarlier}
	addActiveShareFixture(t, env, shareID, "Food", oldKey, readers, domainshare.PhaseActive)

	if err := NewRemoveReader(env.deps.wire()).Execute(t.Context(), unitShareVault, "Food", reader1.Root().Fingerprint().String()); err != nil {
		t.Fatalf("Execute err = %v", err)
	}
	if len(env.shares.appended) != 1 {
		t.Fatalf("appended count = %d, want 1", len(env.shares.appended))
	}
	entry := env.shares.appended[0]
	if entry.Kind != domainshare.LogRemoveReader {
		t.Errorf("Kind = %v, want LogRemoveReader", entry.Kind)
	}
	if !bytes.Equal(entry.SubjectKey, reader1.Root().Sign) {
		t.Errorf("SubjectKey mismatch")
	}
	if entry.VaultID != nil {
		t.Errorf("VaultID = %x, want nil", entry.VaultID)
	}
	if entry.Epoch != 2 {
		t.Errorf("Epoch = %d, want 2", entry.Epoch)
	}
	seals := env.shares.appendedSeals[0]
	if len(seals) != 1 || !bytes.Equal(seals[0].ReaderKey, reader2.Root().Sign) {
		t.Fatalf("seals = %+v, want a single seal for reader2", seals)
	}

	body := openAppendedOwnerBody(t, env, entry)
	if len(body.Key) != 32 || body.Reader != nil || body.Folder != "" {
		t.Fatalf("body = %+v, want the new key alone", body)
	}
	freshKey := [32]byte(body.Key)
	if freshKey == oldKey {
		t.Fatal("epoch 2 key must differ from epoch 1 key")
	}
	if !domainshare.IsCommittedKey(freshKey, shareID, 2, entry.KeyCommitment) {
		t.Errorf("KeyCommitment = %x, want the commitment to the new key", entry.KeyCommitment)
	}
	openedPrev, err := syncformat.New().OpenPreviousKey(freshKey, shareID, 2, entry.PrevKeySeal)
	if err != nil {
		t.Fatalf("OpenPreviousKey err = %v", err)
	}
	if openedPrev != oldKey {
		t.Fatalf("opened previous key mismatch")
	}

	root := readFoodRoot(t, env)
	if len(root.Readers) != 3 {
		t.Fatalf("Readers len = %d, want 3", len(root.Readers))
	}
	if removed := findReader(t, root.Readers, reader1.Root().Sign); removed.IsActive() || !removed.RemovedAt.Equal(env.deps.Clock.Now().UTC()) {
		t.Errorf("reader1 RemovedAt = %v, want %v", removed.RemovedAt, env.deps.Clock.Now().UTC())
	}
	if !findReader(t, root.Readers, reader2.Root().Sign).IsActive() {
		t.Errorf("reader2 should remain active")
	}
	if removed := findReader(t, root.Readers, reader3.Root().Sign); !removed.RemovedAt.Equal(earlierRemoved) {
		t.Errorf("reader3 RemovedAt = %v, want %v", removed.RemovedAt, earlierRemoved)
	}
}

func TestRotation_PrepareWithNoSubjectMakesALogRotate(t *testing.T) {
	env := newShareEnv(t)
	shareID := bytes.Repeat([]byte{0x34}, 16)
	oldKey := [32]byte(bytes.Repeat([]byte{0x54}, 32))
	root := domainshare.Root{
		ID:     shareID,
		Folder: "Food",
		Epoch:  2,
		Keys:   domainshare.Keys{}.Add(2, oldKey),
	}

	d, err := newRotation(env.deps).Prepare(t.Context(), root, nil)
	if err != nil {
		t.Fatalf("Prepare err = %v", err)
	}
	if d.Kind != domainshare.LogRotate {
		t.Errorf("kind = %v, want LogRotate", d.Kind)
	}
	if d.Epoch != 3 {
		t.Errorf("epoch = %d, want 3", d.Epoch)
	}
	if d.Subject != nil {
		t.Errorf("subject = %x, want nil", d.Subject)
	}
}

func TestStopShare_MissingShareReturnsNotShared(t *testing.T) {
	env := newShareEnv(t)
	err := NewStopShare(env.deps.wire()).Execute(t.Context(), unitShareVault, "Food")
	if !errors.Is(err, domainshare.ErrNotShared) {
		t.Fatalf("err = %v, want ErrNotShared", err)
	}
}

func TestStopShare_AppendsCloseAndMarksAllRemoved(t *testing.T) {
	env := newShareEnv(t)
	reader1, _ := makeReaderAccount(t)
	reader2, _ := makeReaderAccount(t)
	shareID := bytes.Repeat([]byte{0x35}, 16)
	oldKey := [32]byte(bytes.Repeat([]byte{0x55}, 32))
	addedAt := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	earlierRemoved := time.Date(2026, 6, 15, 11, 0, 0, 0, time.UTC)
	removedEarlier := newLogReader(reader2, "Boris", addedAt)
	removedEarlier.RemovedAt = earlierRemoved
	readers := []domainshare.Reader{newLogReader(reader1, "Anna", addedAt), removedEarlier}
	addActiveShareFixture(t, env, shareID, "Food", oldKey, readers, domainshare.PhaseActive)

	if err := NewStopShare(env.deps.wire()).Execute(t.Context(), unitShareVault, "Food"); err != nil {
		t.Fatalf("Execute err = %v", err)
	}
	if len(env.shares.appended) != 1 {
		t.Fatalf("appended count = %d, want 1", len(env.shares.appended))
	}
	entry := env.shares.appended[0]
	if entry.Kind != domainshare.LogClose {
		t.Errorf("Kind = %v, want LogClose", entry.Kind)
	}
	if entry.SubjectKey != nil || entry.VaultID != nil || entry.PrevKeySeal != nil || entry.KeyCommitment != nil || env.shares.appendedSeals[0] != nil {
		t.Errorf("unexpected fields on close entry: %+v, seals %+v", entry, env.shares.appendedSeals[0])
	}
	if entry.Epoch != 1 {
		t.Errorf("Epoch = %d, want 1", entry.Epoch)
	}
	body := openAppendedOwnerBody(t, env, entry)
	if body.Folder != "" || body.Key != nil || body.Reader != nil || !body.At.Equal(env.deps.Clock.Now().UTC()) {
		t.Errorf("body = %+v, want the time alone", body)
	}
	root := readFoodRoot(t, env)
	if !root.IsClosed {
		t.Errorf("the share is open after the close")
	}
	if overview, err := NewGetShare(env.deps.wire()).Execute(t.Context(), unitShareVault, "Food"); err != nil || overview.State != domainshare.StateNotShared {
		t.Errorf("GetShare = (%+v, %v) after the close, want %s", overview, err, domainshare.StateNotShared)
	}
	if key, ok := root.Keys.Get(1); !ok || key != oldKey {
		t.Errorf("keys should be preserved on close")
	}
	if removed := findReader(t, root.Readers, reader1.Root().Sign); removed.IsActive() || !removed.RemovedAt.Equal(env.deps.Clock.Now().UTC()) {
		t.Errorf("reader1 RemovedAt = %v, want %v", removed.RemovedAt, env.deps.Clock.Now().UTC())
	}
	if removed := findReader(t, root.Readers, reader2.Root().Sign); !removed.RemovedAt.Equal(earlierRemoved) {
		t.Errorf("reader2 RemovedAt = %v, want %v", removed.RemovedAt, earlierRemoved)
	}
}

func TestShareFolder_GetShareError(t *testing.T) {
	env := newShareEnv(t)
	_, code := makeReaderAccount(t)
	readErr := errors.New("link read failed")
	env.links.readErr = readErr

	_, err := NewShareFolder(env.deps.wire()).Execute(t.Context(), AddReaderInput{
		VaultID: unitShareVault,
		Folder:  "Food",
		Code:    code,
		Label:   "Anna",
	})
	if !errors.Is(err, readErr) {
		t.Fatalf("err = %v, want %v", err, readErr)
	}
}

func TestShareFolder_CreateShareError(t *testing.T) {
	env := newShareEnv(t)
	_, code := makeReaderAccount(t)
	appendErr := errors.New("create append failed")
	env.shares.appendFn = func(_ int, _ *domainshare.LogEntry) (bool, error) {
		return false, appendErr
	}

	_, err := NewShareFolder(env.deps.wire()).Execute(t.Context(), AddReaderInput{
		VaultID: unitShareVault,
		Folder:  "Food",
		Code:    code,
		Label:   "Anna",
	})
	if !errors.Is(err, appendErr) {
		t.Fatalf("err = %v, want %v", err, appendErr)
	}
}

func TestShareFolder_CreatesWhenNotSharedThenAddsReader(t *testing.T) {
	env := newShareEnv(t)
	readerChain, code := makeReaderAccount(t)
	env.shares.appendFn = func(_ int, entry *domainshare.LogEntry) (bool, error) {
		key := hex.EncodeToString(entry.ShareRootID)
		env.shares.logs[key] = append(env.shares.logs[key], entry)
		if entry.Kind == domainshare.LogCreate {
			env.shares.summaries = append(env.shares.summaries, domainshare.Summary{
				ShareRootID: entry.ShareRootID,
				VaultID:     entry.VaultID,
				HeadVersion: entry.Version,
			})
		} else {
			for i := range env.shares.summaries {
				if bytes.Equal(env.shares.summaries[i].ShareRootID, entry.ShareRootID) {
					env.shares.summaries[i].HeadVersion = entry.Version
				}
			}
		}
		return true, nil
	}

	inv, err := NewShareFolder(env.deps.wire()).Execute(t.Context(), AddReaderInput{
		VaultID: unitShareVault,
		Folder:  "Food",
		Code:    code,
		Label:   "Anna",
	})
	if err != nil {
		t.Fatalf("Execute err = %v", err)
	}
	if inv.Fingerprint != readerChain.Root().Fingerprint().String() {
		t.Fatalf("Fingerprint = %q, want %q", inv.Fingerprint, readerChain.Root().Fingerprint().String())
	}
	if env.shares.appendCalls != 2 {
		t.Fatalf("appendCalls = %d, want 2 (create + addReader)", env.shares.appendCalls)
	}
	if env.shares.appended[0].Kind != domainshare.LogCreate || env.shares.appended[1].Kind != domainshare.LogAddReader {
		t.Fatalf("kinds = [%v, %v], want [LogCreate, LogAddReader]", env.shares.appended[0].Kind, env.shares.appended[1].Kind)
	}
}

func TestShareFolder_SkipsCreateWhenAlreadyShared(t *testing.T) {
	env := newShareEnv(t)
	readerChain, code := makeReaderAccount(t)
	shareID := bytes.Repeat([]byte{0x36}, 16)
	addActiveShareFixture(t, env, shareID, "Food", [32]byte(bytes.Repeat([]byte{0x56}, 32)), nil, domainshare.PhaseRewrapped)

	inv, err := NewShareFolder(env.deps.wire()).Execute(t.Context(), AddReaderInput{
		VaultID: unitShareVault,
		Folder:  "Food",
		Code:    code,
		Label:   "Anna",
	})
	if err != nil {
		t.Fatalf("Execute err = %v", err)
	}
	if inv.Fingerprint != readerChain.Root().Fingerprint().String() {
		t.Fatalf("Fingerprint = %q, want %q", inv.Fingerprint, readerChain.Root().Fingerprint().String())
	}
	if env.shares.appendCalls != 1 {
		t.Fatalf("appendCalls = %d, want 1 (addReader only)", env.shares.appendCalls)
	}
	if env.shares.appended[0].Kind != domainshare.LogAddReader {
		t.Fatalf("kind = %v, want LogAddReader", env.shares.appended[0].Kind)
	}
}

// ownerLog writes the log of one share the way the devices of the owner did before the test starts.
type ownerLog struct {
	env     *shareEnv
	shareID []byte
	keys    [][32]byte
	readers map[string]logReader
	at      time.Time
}

type logReader struct {
	root        []byte
	keys        identity.AccountKeys
	fingerprint string
}

func newOwnerLog(t *testing.T, env *shareEnv) *ownerLog {
	t.Helper()
	l := &ownerLog{
		env: env, shareID: bytes.Repeat([]byte{0x31}, 16), keys: [][32]byte{[32]byte(bytes.Repeat([]byte{0x41}, 32))},
		readers: map[string]logReader{}, at: time.Date(2026, 6, 15, 11, 0, 0, 0, time.UTC),
	}
	env.shares.summaries = append(env.shares.summaries, domainshare.Summary{ShareRootID: l.shareID, VaultID: env.remote, HeadVersion: 0})
	l.append(t, domainshare.LogCreate, nil, nil, domainshare.OwnerBody{Folder: "Food", Key: l.keys[0][:]})
	return l
}

func (l *ownerLog) getEntries() []*domainshare.LogEntry {
	return l.env.shares.logs[hex.EncodeToString(l.shareID)]
}

func (l *ownerLog) append(t *testing.T, kind domainshare.LogKind, subject, previous []byte, body domainshare.OwnerBody) {
	t.Helper()
	entries := l.getEntries()
	entry := &domainshare.LogEntry{
		ShareRootID: l.shareID, Version: uint64(len(entries)) + 1, Kind: kind, SubjectKey: subject, PrevKeySeal: previous,
		Epoch: checkedint.ClampUint32(len(l.keys)) - 1, AuthorKey: l.env.acc.deviceKey,
	}
	if kind == domainshare.LogCreate {
		entry.VaultID = l.env.remote
	} else {
		prev := l.env.shareFmt.GetEntryID(entries[len(entries)-1])
		entry.PrevHash = prev[:]
	}
	key := l.keys[entry.Epoch]
	if kind == domainshare.LogCreate || kind == domainshare.LogRemoveReader || kind == domainshare.LogRotate {
		commitment := domainshare.GetKeyCommitment(key, l.shareID, entry.Epoch)
		entry.KeyCommitment = commitment[:]
	}
	body.At = l.at
	raw, err := syncformat.New().EncodeOwnerBody(body)
	if err != nil {
		t.Fatal(err)
	}
	if entry.OwnerBody, err = l.env.deps.Read.Crypto.SealData(t.Context(), domainshare.GetOwnerBodyContext(l.shareID, entry.Version), raw); err != nil {
		t.Fatal(err)
	}
	if entry.ShareBody, err = syncformat.New().SealBody(rand.Reader, key, l.shareID, entry.Epoch, domainshare.Body{Name: "Food"}); err != nil {
		t.Fatal(err)
	}
	entry.Signature = computeTestSig(l.env.acc.deviceKey, l.env.shareFmt.GetEntryMessage(entry))
	l.env.shares.logs[hex.EncodeToString(l.shareID)] = append(entries, entry)
	l.env.shares.moveHead(entry)
}

func (l *ownerLog) add(t *testing.T, label string) logReader {
	t.Helper()
	keys, err := identity.NewAccountKeys(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	root := make([]byte, 32)
	if _, err := rand.Read(root); err != nil {
		t.Fatal(err)
	}
	reader := logReader{root: root, keys: keys, fingerprint: hex.EncodeToString(root[:8])}
	box := keys.BoxPublicKey()
	l.append(t, domainshare.LogAddReader, root, nil, domainshare.OwnerBody{
		Reader: &domainshare.Reader{Root: root, Box: box[:], Label: label, Fingerprint: reader.fingerprint},
	})
	l.readers[label] = reader
	return reader
}

func (l *ownerLog) remove(t *testing.T, label string) {
	t.Helper()
	epoch := checkedint.ClampUint32(len(l.keys))
	fresh := [32]byte(bytes.Repeat([]byte{byte((0x41 + epoch) & 0xff)}, 32))
	previous, err := syncformat.New().SealPreviousKey(rand.Reader, fresh, l.keys[epoch-1], l.shareID, epoch)
	if err != nil {
		t.Fatal(err)
	}
	l.keys = append(l.keys, fresh)
	l.append(t, domainshare.LogRemoveReader, l.readers[label].root, previous, domainshare.OwnerBody{Key: fresh[:]})
}

func (l *ownerLog) openSeal(t *testing.T, reader logReader, epoch uint32, sealed []byte) [32]byte {
	t.Helper()
	open := func(_ context.Context, boxContext, box []byte) ([]byte, error) {
		return reader.keys.OpenSealedBox(accountprotocol.SignInPluginID, boxContext, box)
	}
	key, err := domainshare.OpenSeal(t.Context(), open, l.shareID, reader.root, epoch, sealed)
	if err != nil {
		t.Fatalf("open the seal of epoch %d: %v", epoch, err)
	}
	return key
}

func TestReadShares_ReplaysTheWholeLogWithoutACacheAndListsTheRemovedReaders(t *testing.T) {
	env := newShareEnv(t)
	l := newOwnerLog(t, env)
	l.add(t, "Anna")
	l.add(t, "Bo")
	l.remove(t, "Anna")

	roots, err := newReadShares(env.deps).Execute(t.Context(), unitShareVault)

	if err != nil {
		t.Fatal(err)
	}
	if len(roots) != 1 || roots[0].Version != 4 || roots[0].Epoch != 1 || roots[0].Folder != "Food" || len(roots[0].Readers) != 2 {
		t.Fatalf("roots = %+v, want one share at version 4 and epoch 1 with Anna and Bo", roots)
	}
	for epoch, want := range l.keys {
		if got, ok := roots[0].Keys.Get(uint32(epoch)); !ok || got != want {
			t.Errorf("key of epoch %d = %x (%v), want %x", epoch, got, ok, want)
		}
	}
	for _, reader := range roots[0].Readers {
		if isActive := reader.Label == "Bo"; reader.IsActive() != isActive {
			t.Errorf("%s active = %v, want %v", reader.Label, reader.IsActive(), isActive)
		}
	}
	if env.shares.lastSince != 0 {
		t.Errorf("read the log after version %d, want the whole log", env.shares.lastSince)
	}
}

func TestReadShares_ReadsNoLogWhenTheCachedEntryIsTheHead(t *testing.T) {
	env := newShareEnv(t)
	l := newOwnerLog(t, env)
	l.add(t, "Anna")
	if _, err := newReadShares(env.deps).Execute(t.Context(), unitShareVault); err != nil {
		t.Fatal(err)
	}
	calls := env.shares.getLogCalls

	roots, err := newReadShares(env.deps).Execute(t.Context(), unitShareVault)

	if err != nil || len(roots) != 1 || len(roots[0].Readers) != 1 || roots[0].Version != 2 {
		t.Fatalf("roots = %+v, error = %v, want the share with Anna at version 2", roots, err)
	}
	if env.shares.getLogCalls != calls {
		t.Errorf("%d reads of the log with the head cached, want none", env.shares.getLogCalls-calls)
	}
}

func TestReadShares_ReadsOnlyTheEntriesFromTheCachedOneOn(t *testing.T) {
	env := newShareEnv(t)
	l := newOwnerLog(t, env)
	l.add(t, "Anna")
	l.add(t, "Bo")
	if _, err := newReadShares(env.deps).Execute(t.Context(), unitShareVault); err != nil {
		t.Fatal(err)
	}
	l.add(t, "Cy")

	roots, err := newReadShares(env.deps).Execute(t.Context(), unitShareVault)

	if err != nil || len(roots) != 1 || len(roots[0].Readers) != 3 || roots[0].Version != 4 {
		t.Fatalf("roots = %+v, error = %v, want the share with three readers at version 4", roots, err)
	}
	if env.shares.lastSince != 2 {
		t.Errorf("read the log after version %d, want after 2 so the cached entry 3 comes again", env.shares.lastSince)
	}
}

func TestReadShares_RefusesALogTheServerTookBackPastTheCachedEntry(t *testing.T) {
	env := newShareEnv(t)
	l := newOwnerLog(t, env)
	l.add(t, "Anna")
	l.add(t, "Bo")
	if _, err := newReadShares(env.deps).Execute(t.Context(), unitShareVault); err != nil {
		t.Fatal(err)
	}
	key := hex.EncodeToString(l.shareID)
	env.shares.logs[key] = env.shares.logs[key][:2]
	l.add(t, "Cy")
	l.add(t, "Dee")

	_, err := newReadShares(env.deps).Execute(t.Context(), unitShareVault)

	if !errors.Is(err, domainshare.ErrRolledBack) {
		t.Errorf("error = %v, want ErrRolledBack for another entry at the cached version", err)
	}
}

func TestAddReader_RefusesAFolderWithTheMostReadersBeforeItAppends(t *testing.T) {
	env := newShareEnv(t)
	l := newOwnerLog(t, env)
	for i := range syncprotocol.MaxShareReaders {
		l.add(t, fmt.Sprintf("Reader %05d", i))
	}
	_, code := makeReaderAccount(t)
	input := AddReaderInput{VaultID: unitShareVault, Folder: "Food", Code: code, Label: "One more"}

	_, err := NewAddReader(env.deps.wire()).Execute(t.Context(), input)

	if !errors.Is(err, domainshare.ErrShareFull) {
		t.Fatalf("error = %v, want ErrShareFull", err)
	}
	if env.shares.appendCalls != 0 {
		t.Errorf("%d appends, want none", env.shares.appendCalls)
	}
	l.remove(t, "Reader 00000")
	if _, err := NewAddReader(env.deps.wire()).Execute(t.Context(), input); err != nil {
		t.Errorf("after one removal: error = %v, want the reader added: removed readers do not count", err)
	}
}

func TestAddReader_RefusesANameOver200BytesBeforeItAppends(t *testing.T) {
	env := newShareEnv(t)
	newOwnerLog(t, env)
	_, code := makeReaderAccount(t)

	_, err := NewAddReader(env.deps.wire()).Execute(t.Context(), AddReaderInput{
		VaultID: unitShareVault, Folder: "Food", Code: code, Label: strings.Repeat("a", 201),
	})

	if !errors.Is(err, domainshare.ErrLabelTooLong) || env.shares.appendCalls != 0 {
		t.Errorf("error = %v after %d appends, want ErrLabelTooLong and no append", err, env.shares.appendCalls)
	}
}

func TestAddReader_SealsTheKeyNextToTheEntryAndRecordsTheAccountBoxKey(t *testing.T) {
	env := newShareEnv(t)
	l := newOwnerLog(t, env)
	chain, code := makeReaderAccount(t)

	if _, err := NewAddReader(env.deps.wire()).Execute(t.Context(), AddReaderInput{
		VaultID: unitShareVault, Folder: "Food", Code: code, Label: "Anna",
	}); err != nil {
		t.Fatal(err)
	}

	if len(env.shares.appended) != 1 || len(env.shares.appendedSeals[0]) != 1 {
		t.Fatalf("%d appends, want one ADD_READER with one seal beside it", len(env.shares.appended))
	}
	entry, seal := env.shares.appended[0], env.shares.appendedSeals[0][0]
	if entry.Kind != domainshare.LogAddReader || len(entry.KeyCommitment) != 0 || !bytes.Equal(seal.ReaderKey, chain.Root().Sign) {
		t.Errorf("entry = %+v, seal = %+v, want an add with no commitment and the seal for the reader", entry, seal)
	}
	body := openAppendedOwnerBody(t, env, entry)
	box := chain.GetKeyHistory().AccountBoxKey()
	if body.Reader == nil || !bytes.Equal(body.Reader.Box, box[:]) || body.Reader.Label != "Anna" || len(body.Key) != 0 || body.Folder != "" {
		t.Errorf("owner body = %+v, want only the reader with its account box key", body)
	}
	if head := env.shareFmt.GetEntryID(l.getEntries()[0]); !bytes.Equal(entry.PrevHash, head[:]) {
		t.Error("the add does not follow the head of the log")
	}
}

func TestRemoveReader_SealsTheNewKeyToEachActiveReaderAndToNoOther(t *testing.T) {
	env := newShareEnv(t)
	l := newOwnerLog(t, env)
	anna := l.add(t, "Anna")
	l.add(t, "Bo")
	cy := l.add(t, "Cy")
	dee := l.add(t, "Dee")
	l.remove(t, "Bo")

	if err := NewRemoveReader(env.deps.wire()).Execute(t.Context(), unitShareVault, "Food", anna.fingerprint); err != nil {
		t.Fatal(err)
	}

	if len(env.shares.appended) != 1 {
		t.Fatalf("%d appends, want one REMOVE_READER", len(env.shares.appended))
	}
	entry, seals := env.shares.appended[0], env.shares.appendedSeals[0]
	if entry.Kind != domainshare.LogRemoveReader || entry.Epoch != 2 || !bytes.Equal(entry.SubjectKey, anna.root) {
		t.Errorf("entry = %+v, want the removal of Anna starting epoch 2", entry)
	}
	if len(seals) != 2 || !bytes.Equal(seals[0].ReaderKey, cy.root) || !bytes.Equal(seals[1].ReaderKey, dee.root) {
		t.Fatalf("seals = %+v, want one seal for Cy and one for Dee", seals)
	}
	body := openAppendedOwnerBody(t, env, entry)
	if len(body.Key) != 32 || body.Reader != nil {
		t.Fatalf("owner body = %+v, want only the new key", body)
	}
	fresh := [32]byte(body.Key)
	for i, reader := range []logReader{cy, dee} {
		if got := l.openSeal(t, reader, 2, seals[i].Sealed); got != fresh {
			t.Errorf("seal %d opens to %x, want the new key %x", i, got, fresh)
		}
	}
	if commitment := domainshare.GetKeyCommitment(fresh, l.shareID, 2); !bytes.Equal(entry.KeyCommitment, commitment[:]) {
		t.Errorf("key commitment = %x, want the commitment of the new key", entry.KeyCommitment)
	}
	if older, err := syncformat.New().OpenPreviousKey(fresh, l.shareID, 2, entry.PrevKeySeal); err != nil || older != l.keys[1] {
		t.Errorf("previous key = %x (%v), want the key of epoch 1", older, err)
	}
}

func TestReadShares_CachesAShareOfTenThousandReadersAndManyEpochsPastTheHostSealLimit(t *testing.T) {
	env := newShareEnv(t)
	l := newOwnerLog(t, env)
	for i := range 10_000 {
		l.add(t, fmt.Sprintf("Reader %05d", i))
	}
	for i := range 200 {
		l.remove(t, fmt.Sprintf("Reader %05d", i))
	}
	readShares(t, env)
	calls := env.shares.getLogCalls

	err := NewRemoveReader(env.deps.wire()).Execute(t.Context(), unitShareVault, "Food", l.readers["Reader 09999"].fingerprint)

	if err != nil {
		t.Fatalf("the removal of a reader of a share with 10 000 readers and 201 epochs: %v", err)
	}
	if env.shares.getLogCalls != calls {
		t.Errorf("%d reads of the log with the head cached, want none", env.shares.getLogCalls-calls)
	}
	roots, err := newReadShares(env.deps).Execute(t.Context(), unitShareVault)
	if err != nil || len(roots) != 1 || len(roots[0].Readers) != 10_000 || roots[0].Epoch != 201 {
		t.Fatalf("error = %v, want one share with 10 000 readers at epoch 201", err)
	}
	active := 0
	for _, reader := range roots[0].Readers {
		if reader.IsActive() {
			active++
		}
	}
	if active != 9_799 {
		t.Errorf("%d active readers, want 9 799", active)
	}
	if env.shares.lastSince != uint64(len(l.getEntries()))-2 {
		t.Errorf("read the log after version %d, want only from the cached head on", env.shares.lastSince)
	}
}

func TestShareLogEntries_KeepOneSizeWhateverTheNumberOfReadersAndEpochs(t *testing.T) {
	env := newShareEnv(t)
	newOwnerLog(t, env)
	var fingerprints []string
	for i := range 200 {
		chain, code := makeReaderAccount(t)
		if _, err := NewAddReader(env.deps.wire()).Execute(t.Context(), AddReaderInput{
			VaultID: unitShareVault, Folder: "Food", Code: code, Label: fmt.Sprintf("Reader %03d", i),
		}); err != nil {
			t.Fatalf("add reader %d: %v", i, err)
		}
		fingerprints = append(fingerprints, chain.Root().Fingerprint().String())
	}
	for i := range 100 {
		if err := NewRemoveReader(env.deps.wire()).Execute(t.Context(), unitShareVault, "Food", fingerprints[i]); err != nil {
			t.Fatalf("remove reader %d: %v", i, err)
		}
	}

	sizes := map[domainshare.LogKind][]int{}
	for _, entry := range env.shares.appended {
		sizes[entry.Kind] = append(sizes[entry.Kind], len(entry.OwnerBody))
	}
	for kind, all := range sizes {
		for i, size := range all {
			if size != all[0] || size > 1<<10 {
				t.Errorf("owner body %d of kind %d is %d bytes, the first %d: want one size of at most 1 KiB", i, kind, size, all[0])
				break
			}
		}
	}
	if len(sizes[domainshare.LogAddReader]) != 200 || len(sizes[domainshare.LogRemoveReader]) != 100 {
		t.Errorf("%d adds and %d removals, want 200 and 100", len(sizes[domainshare.LogAddReader]), len(sizes[domainshare.LogRemoveReader]))
	}
	overview, err := NewGetShare(env.deps.wire()).Execute(t.Context(), unitShareVault, "Food")
	removed := 0
	for _, reader := range overview.Readers {
		if !reader.IsActive() {
			removed++
		}
	}
	if err != nil || len(overview.Readers) != 200 || removed != 100 {
		t.Errorf("%d readers, %d removed, error %v: want 200 readers listed, 100 of them removed", len(overview.Readers), removed, err)
	}
}

func TestReadShares_ReturnsTheErrorOfTheCacheOfOwnedShares(t *testing.T) {
	env := newShareEnv(t)
	l := newOwnerLog(t, env)
	l.add(t, "Anna")
	errCache := errors.New("owned-shares.json cannot be read")
	env.owned.readErr = errCache

	_, err := newReadShares(env.deps).Execute(t.Context(), unitShareVault)

	if !errors.Is(err, errCache) {
		t.Errorf("error = %v, want the error of the cache", err)
	}
}

const (
	oldBoxesKey  = "share-reader-keys"
	oldBoxesText = "Could not check the current keys of the readers of a shared folder"
)

// boxReader is a reader whose account revoked its laptop after the owner added it: keys is what the laptop still holds, fresh what the
// remaining devices hold, and revoked the chain the server stores after the revoke.
type boxReader struct {
	logReader

	account revocableAccount
	fresh   identity.AccountKeys
	revoked identity.Chain
}

func (l *ownerLog) addRevokingReader(t *testing.T, label string) boxReader {
	t.Helper()
	account := newRevocableAccount(t)
	root := account.chain.Root().Sign
	reader := logReader{root: root, keys: account.keys, fingerprint: account.chain.Root().Fingerprint().String()}
	box := account.keys.BoxPublicKey()
	l.append(t, domainshare.LogAddReader, root, nil, domainshare.OwnerBody{
		Reader: &domainshare.Reader{Root: root, Box: box[:], Label: label, Fingerprint: reader.fingerprint},
	})
	l.readers[label] = reader
	revoked, fresh, err := account.chain.RevokeDevice(account.recovery, account.keys, account.device.Public().Sign, nil, rand.Reader, account.at.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	return boxReader{logReader: reader, account: account, fresh: fresh, revoked: revoked}
}

func (l *ownerLog) removeAs(t *testing.T, label string) []*domainshare.MemberSeal {
	t.Helper()
	if err := NewRemoveReader(l.env.deps.wire()).Execute(t.Context(), unitShareVault, "Food", l.readers[label].fingerprint); err != nil {
		t.Fatal(err)
	}
	return l.env.shares.appendedSeals[len(l.env.shares.appendedSeals)-1]
}

func findSeal(t *testing.T, seals []*domainshare.MemberSeal, root []byte) []byte {
	t.Helper()
	for _, seal := range seals {
		if bytes.Equal(seal.ReaderKey, root) {
			return seal.Sealed
		}
	}
	t.Fatalf("seals = %+v, want one for the reader %x", seals, root)
	return nil
}

func (l *ownerLog) canOpen(t *testing.T, keys identity.AccountKeys, root []byte, epoch uint32, sealed []byte) bool {
	t.Helper()
	open := func(_ context.Context, boxContext, box []byte) ([]byte, error) {
		return keys.OpenSealedBox(accountprotocol.SignInPluginID, boxContext, box)
	}
	_, err := domainshare.OpenSeal(t.Context(), open, l.shareID, root, epoch, sealed)
	return err == nil
}

func TestRemoveReader_SealsTheNextKeyToTheCurrentBoxOfTheChainTheServerServes(t *testing.T) {
	env := newShareEnv(t)
	l := newOwnerLog(t, env)
	anna := l.addRevokingReader(t, "Anna")
	l.add(t, "Bo")
	env.shares.readerChains = map[string][]byte{hex.EncodeToString(anna.root): anna.revoked.Bytes()}
	env.health.items[oldBoxesKey] = health.Item{Key: oldBoxesKey, Severity: health.Warning, Text: oldBoxesText, Detail: "", Action: nil}

	sealed := findSeal(t, l.removeAs(t, "Bo"), anna.root)

	if l.canOpen(t, anna.keys, anna.root, 1, sealed) {
		t.Error("the keys of the revoked laptop open the seal of epoch 1, want it sealed to the box after the revoke")
	}
	if !l.canOpen(t, anna.fresh, anna.root, 1, sealed) {
		t.Error("the keys of the remaining devices cannot open the seal of epoch 1")
	}
	if _, isReported := env.health.items[oldBoxesKey]; isReported {
		t.Error("the warning about the keys of the readers stays after a removal that checked every chain")
	}
}

func (e *shareEnv) wantOldBoxesReported(t *testing.T) {
	t.Helper()
	if item, isReported := e.health.items[oldBoxesKey]; !isReported || item.Severity != health.Warning || item.Detail == "" {
		t.Errorf("health = %+v, want a warning that the keys of the readers were not checked, with the cause", e.health.items)
	}
}

func TestRemoveReader_SealsToTheBoxOfTheLogWhenTheServedChainIsNotTheChainOfTheReader(t *testing.T) {
	other := newRevocableAccount(t)
	cases := map[string]func(anna boxReader) []byte{
		"another root":               func(boxReader) []byte { return other.chain.Bytes() },
		"no box of the log":          func(anna boxReader) []byte { return anna.withoutBox(t).Bytes() },
		"bytes that are not a chain": func(boxReader) []byte { return []byte("not a chain") },
	}
	for name, serve := range cases {
		t.Run(name, func(t *testing.T) {
			env := newShareEnv(t)
			l := newOwnerLog(t, env)
			anna := l.addRevokingReader(t, "Anna")
			l.add(t, "Bo")
			env.shares.readerChains = map[string][]byte{hex.EncodeToString(anna.root): serve(anna)}

			sealed := findSeal(t, l.removeAs(t, "Bo"), anna.root)

			if !l.canOpen(t, anna.keys, anna.root, 1, sealed) {
				t.Error("the seal of epoch 1 is not sealed to the box the log holds")
			}
			env.wantOldBoxesReported(t)
		})
	}
}

func TestRemoveReader_RemovesWithTheBoxOfTheLogWhenTheChainsCannotBeRead(t *testing.T) {
	env := newShareEnv(t)
	l := newOwnerLog(t, env)
	anna := l.addRevokingReader(t, "Anna")
	l.add(t, "Bo")
	env.shares.chainsErr = errors.New("the server is unreachable: " + strings.Repeat("no route ", 100))

	sealed := findSeal(t, l.removeAs(t, "Bo"), anna.root)

	if !l.canOpen(t, anna.keys, anna.root, 1, sealed) {
		t.Error("the seal of epoch 1 is not sealed to the box the log holds")
	}
	env.wantOldBoxesReported(t)
	if count := utf8.RuneCountInString(env.health.items[oldBoxesKey].Detail); count != health.MaxDetailLength {
		t.Errorf("the detail has %d characters, want the long cause cut to %d", count, health.MaxDetailLength)
	}
}

func TestRemoveReader_SealsToTheBoxOfTheLogWithNoWarningForAReaderTheServerOmits(t *testing.T) {
	env := newShareEnv(t)
	l := newOwnerLog(t, env)
	anna := l.addRevokingReader(t, "Anna")
	l.add(t, "Bo")

	sealed := findSeal(t, l.removeAs(t, "Bo"), anna.root)

	if !l.canOpen(t, anna.keys, anna.root, 1, sealed) {
		t.Error("the seal of epoch 1 is not sealed to the box the log holds")
	}
	if len(env.health.items) != 0 {
		t.Errorf("health = %+v, want no warning for a reader whose account the server no longer has", env.health.items)
	}
}

func TestRemoveReader_ReadsTheChainsOfTheRemainingReadersOnly(t *testing.T) {
	env := newShareEnv(t)
	l := newOwnerLog(t, env)
	anna := l.addRevokingReader(t, "Anna")
	bo := l.add(t, "Bo")
	cy := l.add(t, "Cy")
	l.remove(t, "Cy")

	l.removeAs(t, "Bo")

	roots := env.shares.chainRoots
	if len(roots) != 1 || !bytes.Equal(roots[0], anna.root) {
		t.Errorf("the chains of %x were read, want only Anna %x, not Bo %x nor the removed Cy %x", roots, anna.root, bo.root, cy.root)
	}
}

func (r boxReader) withoutBox(t *testing.T) identity.Chain {
	t.Helper()
	keys, err := identity.NewAccountKeys(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	chain, err := identity.NewChain(r.account.recovery, keys, r.account.at)
	if err != nil {
		t.Fatal(err)
	}
	return chain
}

// accountCrypto seals the way the host does: SealForPlugin under the keys of the account.
type accountCrypto struct{ keys identity.AccountKeys }

func (c accountCrypto) SealData(_ context.Context, dataContext, plain []byte) ([]byte, error) {
	return c.keys.SealForPlugin(rand.Reader, domainshare.PluginID, dataContext, plain)
}

func (c accountCrypto) OpenData(_ context.Context, dataContext, sealed []byte) ([]byte, error) {
	return c.keys.OpenForPlugin(domainshare.PluginID, dataContext, sealed)
}

func TestShareLogEntries_KeepTheOwnerBodyOfAMemberChangeAtMost2KiBAfter300Changes(t *testing.T) {
	env := newShareEnv(t)
	keys, err := identity.NewAccountKeys(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	env.deps.Read.Crypto = accountCrypto{keys: keys}
	newOwnerLog(t, env)
	var fingerprints []string
	for i := range 150 {
		chain, code := makeReaderAccount(t)
		label := fmt.Sprintf("%03d", i) + strings.Repeat("<", 197)
		if _, err := NewAddReader(env.deps.wire()).Execute(t.Context(), AddReaderInput{
			VaultID: unitShareVault, Folder: "Food", Code: code, Label: label,
		}); err != nil {
			t.Fatalf("add reader %d: %v", i, err)
		}
		fingerprints = append(fingerprints, chain.Root().Fingerprint().String())
	}
	for i := range 150 {
		if err := NewRemoveReader(env.deps.wire()).Execute(t.Context(), unitShareVault, "Food", fingerprints[i]); err != nil {
			t.Fatalf("remove reader %d: %v", i, err)
		}
	}
	at := domainshare.FolderRef{Vault: unitShareVault, Folder: "Food", Missing: domainshare.ErrNotShared}
	if _, err := newWriter(env.deps).Change(t.Context(), at, func(root domainshare.Root) (domainshare.LogDraft, error) {
		return newRotation(env.deps).Prepare(t.Context(), root, nil)
	}); err != nil {
		t.Fatalf("rotate: %v", err)
	}

	counts := map[domainshare.LogKind]int{}
	for _, entry := range env.shares.appended {
		counts[entry.Kind]++
		if len(entry.OwnerBody) > syncprotocol.MaxEncMemberOwnerBody {
			t.Errorf("owner body of entry %d, kind %d, is %d bytes, want at most %d", entry.Version, entry.Kind, len(entry.OwnerBody), syncprotocol.MaxEncMemberOwnerBody)
		}
	}
	if counts[domainshare.LogAddReader] != 150 || counts[domainshare.LogRemoveReader] != 150 || counts[domainshare.LogRotate] != 1 {
		t.Errorf("entries by kind = %v, want 150 adds, 150 removals and 1 rotation", counts)
	}
}

// revocableAccount is an account of two devices whose recovery key can revoke the first.
type revocableAccount struct {
	recovery identity.RecoveryKey
	keys     identity.AccountKeys
	chain    identity.Chain
	device   identity.DeviceKey
	at       time.Time
}

func newRevocableAccount(t *testing.T) revocableAccount {
	t.Helper()
	at := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	words, err := identity.NewRecoveryWords(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	recovery, err := words.DeriveRecoveryKey()
	if err != nil {
		t.Fatal(err)
	}
	keys, err := identity.NewAccountKeys(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	chain, err := identity.NewChain(recovery, keys, at)
	if err != nil {
		t.Fatal(err)
	}
	account := revocableAccount{recovery: recovery, keys: keys, at: at}
	for i, name := range []string{"Laptop", "Phone"} {
		device, err := identity.NewDeviceKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		if chain, err = chain.AppendDevice(recovery, device.Public(), name, at.Add(time.Duration(i+1)*time.Minute)); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			account.device = device
		}
	}
	account.chain = chain
	return account
}

func (e *shareEnv) useAccount(chain identity.Chain, device []byte) {
	e.acc = testAccount{chain: chain.Bytes(), deviceKey: device}
	e.chain.chain = chain.Bytes()
	e.id.id.Chain, e.id.id.DeviceSignKey = chain.Bytes(), device
	e.shares.logChain = chain.Bytes()
}

func TestReadShares_RefusesACachedShareWhoseAuthorARevokeLaterPinsPastTheCachedHead(t *testing.T) {
	env := newShareEnv(t)
	account := newRevocableAccount(t)
	env.useAccount(account.chain, account.device.Public().Sign)
	l := newOwnerLog(t, env)
	l.add(t, "Anna")
	readShares(t, env)
	entries := l.getEntries()
	head := entries[len(entries)-1]
	boundary := identity.LogPosition{Log: trust.GetShareLogID(l.shareID), Version: head.Version + 1, Hash: [32]byte{1}}
	revoked, _, err := account.chain.RevokeDevice(account.recovery, account.keys, account.device.Public().Sign,
		[]identity.LogPosition{boundary}, rand.Reader, account.at.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	env.useAccount(revoked, account.device.Public().Sign)

	_, err = newReadShares(env.deps).Execute(t.Context(), unitShareVault)

	if !errors.Is(err, domainshare.ErrDamagedLog) {
		t.Errorf("error = %v, want ErrDamagedLog: the revoke pins the share log of the revoked device past the cached head", err)
	}
}
