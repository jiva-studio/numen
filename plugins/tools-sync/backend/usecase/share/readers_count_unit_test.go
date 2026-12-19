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

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	domainshare "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/syncformat"
)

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
	if len(seals) != 1 || !bytes.Equal(seals[0].ReaderKey, cy.root) {
		t.Fatalf("seals = %+v, want one seal, for Cy", seals)
	}
	body := openAppendedOwnerBody(t, env, entry)
	if len(body.Key) != 32 || body.Reader != nil {
		t.Fatalf("owner body = %+v, want only the new key", body)
	}
	fresh := [32]byte(body.Key)
	if got := l.openSeal(t, cy, 2, seals[0].Sealed); got != fresh {
		t.Errorf("the seal of Cy opens to %x, want the new key %x", got, fresh)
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
