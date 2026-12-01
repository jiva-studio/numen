package share

import (
	"bytes"
	"encoding/hex"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/identity"
	domainshare "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
)

func addActiveShareFixture(
	t *testing.T,
	env *shareEnv,
	shareID []byte,
	folder string,
	epoch uint32,
	keys domainshare.Keys,
	readers []domainshare.Reader,
	phase domainshare.Phase,
) *domainshare.LogEntry {
	t.Helper()
	entry := env.makeSignedLogEntry(t, shareID, 1, epoch, domainshare.LogCreate, folder, keys, readers)
	env.shares.summaries = append(env.shares.summaries, domainshare.Summary{
		ShareRootID: shareID,
		VaultID:     env.remote,
		HeadVersion: 1,
		IsClosed:    false,
	})
	env.shares.logs[hex.EncodeToString(shareID)] = []*domainshare.LogEntry{entry}
	if phase != "" {
		env.states.states = append(env.states.states, domainshare.Progress{
			ShareRootID: hex.EncodeToString(shareID),
			Phase:       phase,
		})
	}
	return entry
}

func openAppendedOwnerBody(t *testing.T, env *shareEnv, entry *domainshare.LogEntry) domainshare.OwnerBody {
	t.Helper()
	plain, err := env.crypto.OpenData(t.Context(), domainshare.GetOwnerBodyContext(entry.ShareRootID, entry.Version), entry.OwnerBody)
	if err != nil {
		t.Fatalf("open owner body: %v", err)
	}
	body, err := domainshare.ParseOwnerBody(plain)
	if err != nil {
		t.Fatalf("parse owner body: %v", err)
	}
	return body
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
	_, err := NewAddReader(env.deps).Execute(t.Context(), AddReaderInput{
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

	_, err := NewAddReader(env.deps).Execute(t.Context(), AddReaderInput{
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

	_, err := NewAddReader(env.deps).Execute(t.Context(), AddReaderInput{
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

	_, err := NewAddReader(env.deps).Execute(t.Context(), AddReaderInput{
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

	_, err := NewAddReader(env.deps).Execute(t.Context(), AddReaderInput{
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
	keys := domainshare.Keys{}.Add(0, [32]byte(bytes.Repeat([]byte{0x41}, 32)))
	addActiveShareFixture(t, env, shareID, "Food", 0, keys, nil, domainshare.PhaseCreated)

	_, err := NewAddReader(env.deps).Execute(t.Context(), AddReaderInput{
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
	keys := domainshare.Keys{}.Add(0, [32]byte(bytes.Repeat([]byte{0x42}, 32)))
	existing := []domainshare.Reader{{
		Root:        reader1.Root().Sign,
		Chain:       reader1.Bytes(),
		Label:       "Anna",
		Fingerprint: reader1.Root().Fingerprint().String(),
		AddedAt:     time.Date(2026, 6, 15, 11, 0, 0, 0, time.UTC),
	}}
	addActiveShareFixture(t, env, shareID, "Food", 0, keys, existing, domainshare.PhaseActive)

	_, err := NewAddReader(env.deps).Execute(t.Context(), AddReaderInput{
		VaultID: unitShareVault,
		Folder:  "Food",
		Code:    code1,
		Label:   "Other",
	})
	if !errors.Is(err, domainshare.ErrAlreadyReader) {
		t.Fatalf("duplicate reader err = %v, want ErrAlreadyReader", err)
	}

	_, err = NewAddReader(env.deps).Execute(t.Context(), AddReaderInput{
		VaultID:     unitShareVault,
		Folder:      "Food",
		Code:        code2,
		Label:       "Anna",
		IsConfirmed: false,
	})
	if !errors.Is(err, domainshare.ErrChangedIdentity) {
		t.Fatalf("unconfirmed label reuse err = %v, want ErrChangedIdentity", err)
	}

	inv, err := NewAddReader(env.deps).Execute(t.Context(), AddReaderInput{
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

func TestAddReader_MissingEpochKeyReturnsErrNoKey(t *testing.T) {
	env := newShareEnv(t)
	_, code := makeReaderAccount(t)
	shareID := bytes.Repeat([]byte{0x23}, 16)
	addActiveShareFixture(t, env, shareID, "Food", 0, nil, nil, domainshare.PhaseRewrapped)

	_, err := NewAddReader(env.deps).Execute(t.Context(), AddReaderInput{
		VaultID: unitShareVault,
		Folder:  "Food",
		Code:    code,
		Label:   "Anna",
	})
	if !errors.Is(err, errNoKey) {
		t.Fatalf("err = %v, want errNoKey", err)
	}
}

func TestAddReader_SealRandomError(t *testing.T) {
	env := newShareEnv(t)
	_, code := makeReaderAccount(t)
	shareID := bytes.Repeat([]byte{0x24}, 16)
	keys := domainshare.Keys{}.Add(0, [32]byte(bytes.Repeat([]byte{0x44}, 32)))
	addActiveShareFixture(t, env, shareID, "Food", 0, keys, nil, domainshare.PhaseRewrapped)
	randErr := errors.New("random source failed")
	env.deps.Random = &limitRandom{remaining: 0, err: randErr}

	_, err := NewAddReader(env.deps).Execute(t.Context(), AddReaderInput{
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
	keys := domainshare.Keys{}.Add(0, [32]byte(bytes.Repeat([]byte{0x45}, 32)))
	addActiveShareFixture(t, env, shareID, "Food", 0, keys, nil, domainshare.PhaseRewrapped)
	writeErr := errors.New("state write failed")
	env.states.writeErr = writeErr

	_, err := NewAddReader(env.deps).Execute(t.Context(), AddReaderInput{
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
	shareKey := [32]byte(bytes.Repeat([]byte{0x46}, 32))
	keys := domainshare.Keys{}.Add(0, shareKey)
	addActiveShareFixture(t, env, shareID, "Food", 0, keys, nil, domainshare.PhaseRewrapped)

	inv, err := NewAddReader(env.deps).Execute(t.Context(), AddReaderInput{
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
	if entry.PrevKeySeal != nil {
		t.Errorf("PrevKeySeal = %x, want nil", entry.PrevKeySeal)
	}
	if len(entry.Seals) != 1 || !bytes.Equal(entry.Seals[0].ReaderKey, readerChain.Root().Sign) || len(entry.Seals[0].Sealed) == 0 {
		t.Fatalf("unexpected seals: %+v", entry.Seals)
	}

	body := openAppendedOwnerBody(t, env, entry)
	if body.Folder != "Food" {
		t.Errorf("Folder = %q, want Food", body.Folder)
	}
	if len(body.Readers) != 1 {
		t.Fatalf("Readers len = %d, want 1", len(body.Readers))
	}
	r := body.Readers[0]
	if !bytes.Equal(r.Root, readerChain.Root().Sign) || !bytes.Equal(r.Chain, readerChain.Bytes()) {
		t.Errorf("reader root or chain mismatch")
	}
	if r.Label != "Anna" || r.Fingerprint != wantFP.String() {
		t.Errorf("reader label=%q fp=%q", r.Label, r.Fingerprint)
	}
	if !r.AddedAt.Equal(env.deps.Clock.Now().UTC()) || !r.RemovedAt.IsZero() {
		t.Errorf("AddedAt=%v RemovedAt=%v", r.AddedAt, r.RemovedAt)
	}

	if len(env.states.states) != 1 || env.states.states[0].Phase != domainshare.PhaseActive {
		t.Fatalf("states = %+v, want PhaseActive", env.states.states)
	}
}

func TestRemoveReader_MissingShareReturnsNotShared(t *testing.T) {
	env := newShareEnv(t)
	err := NewRemoveReader(env.deps).Execute(t.Context(), unitShareVault, "Food", "000000111111")
	if !errors.Is(err, domainshare.ErrNotShared) {
		t.Fatalf("err = %v, want ErrNotShared", err)
	}
}

func TestRemoveReader_UnknownFingerprintReturnsErrUnknownReader(t *testing.T) {
	env := newShareEnv(t)
	shareID := bytes.Repeat([]byte{0x31}, 16)
	keys := domainshare.Keys{}.Add(0, [32]byte(bytes.Repeat([]byte{0x51}, 32)))
	addActiveShareFixture(t, env, shareID, "Food", 0, keys, nil, domainshare.PhaseActive)

	err := NewRemoveReader(env.deps).Execute(t.Context(), unitShareVault, "Food", "000000111111")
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
		readers := []domainshare.Reader{{
			Root: reader1.Root().Sign, Chain: reader1.Bytes(), Label: "A",
			Fingerprint: reader1.Root().Fingerprint().String(), AddedAt: addedAt,
		}}
		addActiveShareFixture(t, env, shareID, "Food", 0, nil, readers, domainshare.PhaseActive)
		err := NewRemoveReader(env.deps).Execute(t.Context(), unitShareVault, "Food", reader1.Root().Fingerprint().String())
		if !errors.Is(err, errNoKey) {
			t.Fatalf("err = %v, want errNoKey", err)
		}
	})

	t.Run("new key random error", func(t *testing.T) {
		env := newShareEnv(t)
		readers := []domainshare.Reader{{
			Root: reader1.Root().Sign, Chain: reader1.Bytes(), Label: "A",
			Fingerprint: reader1.Root().Fingerprint().String(), AddedAt: addedAt,
		}}
		addActiveShareFixture(t, env, shareID, "Food", 0, domainshare.Keys{}.Add(0, shareKey), readers, domainshare.PhaseActive)
		randErr := errors.New("fresh key rand failed")
		env.deps.Random = &limitRandom{remaining: 0, err: randErr}

		err := NewRemoveReader(env.deps).Execute(t.Context(), unitShareVault, "Food", reader1.Root().Fingerprint().String())
		if !errors.Is(err, randErr) {
			t.Fatalf("err = %v, want %v", err, randErr)
		}
	})

	t.Run("seal previous key random error", func(t *testing.T) {
		env := newShareEnv(t)
		readers := []domainshare.Reader{{
			Root: reader1.Root().Sign, Chain: reader1.Bytes(), Label: "A",
			Fingerprint: reader1.Root().Fingerprint().String(), AddedAt: addedAt,
		}}
		addActiveShareFixture(t, env, shareID, "Food", 0, domainshare.Keys{}.Add(0, shareKey), readers, domainshare.PhaseActive)
		randErr := errors.New("prev key nonce failed")
		env.deps.Random = &limitRandom{remaining: 32, err: randErr}

		err := NewRemoveReader(env.deps).Execute(t.Context(), unitShareVault, "Food", reader1.Root().Fingerprint().String())
		if !errors.Is(err, randErr) {
			t.Fatalf("err = %v, want %v", err, randErr)
		}
	})

	t.Run("remaining reader corrupt chain", func(t *testing.T) {
		env := newShareEnv(t)
		readers := []domainshare.Reader{
			{Root: reader1.Root().Sign, Chain: reader1.Bytes(), Label: "A", Fingerprint: reader1.Root().Fingerprint().String(), AddedAt: addedAt},
			{Root: reader2.Root().Sign, Chain: []byte("bad-chain"), Label: "B", Fingerprint: reader2.Root().Fingerprint().String(), AddedAt: addedAt},
		}
		addActiveShareFixture(t, env, shareID, "Food", 0, domainshare.Keys{}.Add(0, shareKey), readers, domainshare.PhaseActive)

		err := NewRemoveReader(env.deps).Execute(t.Context(), unitShareVault, "Food", reader1.Root().Fingerprint().String())
		if err == nil {
			t.Fatal("expected error for corrupt remaining reader chain")
		}
	})

	t.Run("seal to remaining reader random error", func(t *testing.T) {
		env := newShareEnv(t)
		readers := []domainshare.Reader{
			{Root: reader1.Root().Sign, Chain: reader1.Bytes(), Label: "A", Fingerprint: reader1.Root().Fingerprint().String(), AddedAt: addedAt},
			{Root: reader2.Root().Sign, Chain: reader2.Bytes(), Label: "B", Fingerprint: reader2.Root().Fingerprint().String(), AddedAt: addedAt},
		}
		addActiveShareFixture(t, env, shareID, "Food", 0, domainshare.Keys{}.Add(0, shareKey), readers, domainshare.PhaseActive)
		randErr := errors.New("seal to reader failed")
		env.deps.Random = &limitRandom{remaining: 32 + 24, err: randErr}

		err := NewRemoveReader(env.deps).Execute(t.Context(), unitShareVault, "Food", reader1.Root().Fingerprint().String())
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
	readers := []domainshare.Reader{
		{Root: reader1.Root().Sign, Chain: reader1.Bytes(), Label: "Anna", Fingerprint: reader1.Root().Fingerprint().String(), AddedAt: addedAt},
		{Root: reader2.Root().Sign, Chain: reader2.Bytes(), Label: "Boris", Fingerprint: reader2.Root().Fingerprint().String(), AddedAt: addedAt},
		{Root: reader3.Root().Sign, Chain: reader3.Bytes(), Label: "Clara", Fingerprint: reader3.Root().Fingerprint().String(), AddedAt: addedAt, RemovedAt: earlierRemoved},
	}
	addActiveShareFixture(t, env, shareID, "Food", 0, domainshare.Keys{}.Add(0, oldKey), readers, domainshare.PhaseActive)

	if err := NewRemoveReader(env.deps).Execute(t.Context(), unitShareVault, "Food", reader1.Root().Fingerprint().String()); err != nil {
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
	if entry.Epoch != 1 {
		t.Errorf("Epoch = %d, want 1", entry.Epoch)
	}
	if len(entry.Seals) != 1 || !bytes.Equal(entry.Seals[0].ReaderKey, reader2.Root().Sign) {
		t.Fatalf("Seals = %+v, want single seal for reader2", entry.Seals)
	}

	body := openAppendedOwnerBody(t, env, entry)
	freshKey, ok := body.Keys.Get(1)
	if !ok {
		t.Fatal("missing epoch 1 key in owner body")
	}
	if freshKey == oldKey {
		t.Fatal("epoch 1 key must differ from epoch 0 key")
	}
	openedPrev, err := domainshare.OpenPreviousKey(freshKey, shareID, 1, entry.PrevKeySeal)
	if err != nil {
		t.Fatalf("OpenPreviousKey err = %v", err)
	}
	if openedPrev != oldKey {
		t.Fatalf("opened previous key mismatch")
	}
	if len(body.Readers) != 3 {
		t.Fatalf("Readers len = %d, want 3", len(body.Readers))
	}
	if body.Readers[0].IsActive() || !body.Readers[0].RemovedAt.Equal(env.deps.Clock.Now().UTC()) {
		t.Errorf("reader1 RemovedAt = %v, want %v", body.Readers[0].RemovedAt, env.deps.Clock.Now().UTC())
	}
	if !body.Readers[1].IsActive() {
		t.Errorf("reader2 should remain active")
	}
	if !body.Readers[2].RemovedAt.Equal(earlierRemoved) {
		t.Errorf("reader3 RemovedAt = %v, want %v", body.Readers[2].RemovedAt, earlierRemoved)
	}
}

func TestBaseNewRotation_EmptySubjectUsesLogRotate(t *testing.T) {
	env := newShareEnv(t)
	shareID := bytes.Repeat([]byte{0x34}, 16)
	oldKey := [32]byte(bytes.Repeat([]byte{0x54}, 32))
	root := domainshare.Root{
		ID:     shareID,
		Folder: "Food",
		Epoch:  2,
		Keys:   domainshare.Keys{}.Add(2, oldKey),
	}

	d, err := (base{deps: env.deps}).newRotation(root, nil, nil)
	if err != nil {
		t.Fatalf("newRotation err = %v", err)
	}
	if d.kind != domainshare.LogRotate {
		t.Errorf("kind = %v, want LogRotate", d.kind)
	}
	if d.epoch != 3 {
		t.Errorf("epoch = %d, want 3", d.epoch)
	}
	if d.subject != nil {
		t.Errorf("subject = %x, want nil", d.subject)
	}
}

func TestStopShare_MissingShareReturnsNotShared(t *testing.T) {
	env := newShareEnv(t)
	err := NewStopShare(env.deps).Execute(t.Context(), unitShareVault, "Food")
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
	readers := []domainshare.Reader{
		{Root: reader1.Root().Sign, Chain: reader1.Bytes(), Label: "Anna", Fingerprint: reader1.Root().Fingerprint().String(), AddedAt: addedAt},
		{Root: reader2.Root().Sign, Chain: reader2.Bytes(), Label: "Boris", Fingerprint: reader2.Root().Fingerprint().String(), AddedAt: addedAt, RemovedAt: earlierRemoved},
	}
	addActiveShareFixture(t, env, shareID, "Food", 1, domainshare.Keys{}.Add(1, oldKey), readers, domainshare.PhaseActive)

	if err := NewStopShare(env.deps).Execute(t.Context(), unitShareVault, "Food"); err != nil {
		t.Fatalf("Execute err = %v", err)
	}
	if len(env.shares.appended) != 1 {
		t.Fatalf("appended count = %d, want 1", len(env.shares.appended))
	}
	entry := env.shares.appended[0]
	if entry.Kind != domainshare.LogClose {
		t.Errorf("Kind = %v, want LogClose", entry.Kind)
	}
	if entry.SubjectKey != nil || entry.VaultID != nil || entry.Seals != nil || entry.PrevKeySeal != nil {
		t.Errorf("unexpected fields on close entry: %+v", entry)
	}
	if entry.Epoch != 1 {
		t.Errorf("Epoch = %d, want 1", entry.Epoch)
	}
	body := openAppendedOwnerBody(t, env, entry)
	if body.Folder != "Food" {
		t.Errorf("Folder = %q, want Food", body.Folder)
	}
	if _, ok := body.Keys.Get(1); !ok {
		t.Errorf("keys should be preserved on close")
	}
	if body.Readers[0].IsActive() || !body.Readers[0].RemovedAt.Equal(env.deps.Clock.Now().UTC()) {
		t.Errorf("reader1 RemovedAt = %v, want %v", body.Readers[0].RemovedAt, env.deps.Clock.Now().UTC())
	}
	if !body.Readers[1].RemovedAt.Equal(earlierRemoved) {
		t.Errorf("reader2 RemovedAt = %v, want %v", body.Readers[1].RemovedAt, earlierRemoved)
	}
}

func TestShareFolder_GetShareError(t *testing.T) {
	env := newShareEnv(t)
	_, code := makeReaderAccount(t)
	readErr := errors.New("link read failed")
	env.links.readErr = readErr

	_, err := NewShareFolder(env.deps).Execute(t.Context(), AddReaderInput{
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

	_, err := NewShareFolder(env.deps).Execute(t.Context(), AddReaderInput{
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

	inv, err := NewShareFolder(env.deps).Execute(t.Context(), AddReaderInput{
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
	keys := domainshare.Keys{}.Add(0, [32]byte(bytes.Repeat([]byte{0x56}, 32)))
	addActiveShareFixture(t, env, shareID, "Food", 0, keys, nil, domainshare.PhaseRewrapped)

	inv, err := NewShareFolder(env.deps).Execute(t.Context(), AddReaderInput{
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
