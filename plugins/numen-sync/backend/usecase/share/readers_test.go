package share

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	domainshare "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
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
