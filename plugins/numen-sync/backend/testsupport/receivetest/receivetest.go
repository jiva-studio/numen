// Package receivetest holds the fakes the tests of shares and of file heads have in common: the people of a share, the
// formats of the share log and of the revisions, and the ports of this device.
package receivetest

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	domainshare "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// Person is a person with an account chain of one device.
type Person struct {
	Device identity.DeviceKey
	Chain  identity.Chain
	Root   identity.RecoveryKey
	Keys   identity.AccountKeys
}

// NewPerson returns a person with a new account and one device.
func NewPerson(t *testing.T) Person {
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
	chain, err = chain.AppendDevice(root, device.Public(), "laptop", at)
	if err != nil {
		t.Fatal(err)
	}
	return Person{Device: device, Chain: chain, Root: root, Keys: keys}
}

// Sign returns the signature the formats of the fakes accept for the message under the key.
func Sign(key, msg []byte) []byte {
	h1 := sha256.Sum256(bytes.Join([][]byte{key, msg}, []byte{0}))
	h2 := sha256.Sum256(bytes.Join([][]byte{msg, key}, []byte{1}))
	return append(h1[:], h2[:]...)
}

// LogFormat is the format of the share log, with signatures made by Sign.
type LogFormat struct {
	CheckErr error
}

func (f *LogFormat) CheckEntry(entry *domainshare.LogEntry) error {
	if f.CheckErr != nil {
		return f.CheckErr
	}
	if entry == nil {
		return errors.New("nil entry")
	}
	return nil
}

func (f *LogFormat) GetEntryID(entry *domainshare.LogEntry) [32]byte {
	msg := f.GetEntryMessage(entry)
	return sha256.Sum256(append(msg, entry.Signature...))
}

func (f *LogFormat) GetEntryMessage(entry *domainshare.LogEntry) []byte {
	var buf []byte
	buf = append(buf, entry.ShareRootID...)
	buf = append(buf, entry.VaultID...)
	buf = append(buf, entry.PrevHash...)
	buf = append(buf, entry.SubjectKey...)
	buf = append(buf, entry.AuthorKey...)
	buf = binary.BigEndian.AppendUint64(buf, entry.Version)
	buf = binary.BigEndian.AppendUint32(buf, entry.Epoch)
	buf = binary.BigEndian.AppendUint32(buf, checkedint.ClampUint32(int(entry.Kind)))
	buf = append(buf, entry.ShareBody...)
	buf = append(buf, entry.PrevKeySeal...)
	return buf
}

func (f *LogFormat) VerifySignature(key, signature, message []byte) bool {
	return len(signature) == 64 && bytes.Equal(signature, Sign(key, message))
}

// ShareRevisionFormat is the format of the shared revisions, with signatures made by Sign; it records the pages it checks.
type ShareRevisionFormat struct {
	CheckRevErr  error
	CheckPageErr error
	CheckPages   []int
	CheckSinces  []uint64
	CheckNexts   []uint64
}

func (f *ShareRevisionFormat) CheckShareRevision(change *note.SharedRevision) error {
	if f.CheckRevErr != nil {
		return f.CheckRevErr
	}
	if change == nil || change.Stored == nil || change.Stored.Revision == nil {
		return errors.New("nil shared revision")
	}
	return nil
}

func (f *ShareRevisionFormat) GetShareRevisionID(rev *note.Revision, metaHash [32]byte) [32]byte {
	msg := f.GetShareRevisionMessage(rev, metaHash)
	return sha256.Sum256(append(msg, rev.AuthorKey...))
}

func (f *ShareRevisionFormat) GetShareRevisionMessage(rev *note.Revision, metaHash [32]byte) []byte {
	var buf []byte
	buf = append(buf, rev.VaultID...)
	buf = append(buf, rev.FileID...)
	buf = append(buf, rev.BlobID...)
	buf = append(buf, rev.BlobHash...)
	buf = append(buf, rev.ShareRootID...)
	buf = append(buf, metaHash[:]...)
	buf = binary.BigEndian.AppendUint32(buf, rev.Epoch)
	buf = binary.BigEndian.AppendUint64(buf, rev.FileVersion)
	if rev.IsDeleted {
		buf = append(buf, 1)
	} else {
		buf = append(buf, 0)
	}
	return buf
}

func (f *ShareRevisionFormat) CheckPage(pages int, since, next uint64, hasMore bool) error {
	f.CheckPages = append(f.CheckPages, pages)
	f.CheckSinces = append(f.CheckSinces, since)
	f.CheckNexts = append(f.CheckNexts, next)
	if f.CheckPageErr != nil {
		return f.CheckPageErr
	}
	if hasMore && next <= since {
		return note.ErrPageStuck
	}
	return nil
}

func (f *ShareRevisionFormat) VerifySignature(key, signature, message []byte) bool {
	return len(signature) == 64 && bytes.Equal(signature, Sign(key, message))
}

// BlobOpener returns the blob as it is, or Err.
type BlobOpener struct {
	Err error
}

func (f *BlobOpener) Open(_ [32]byte, _ [16]byte, blob []byte) ([]byte, error) {
	if f.Err != nil {
		return nil, f.Err
	}
	return blob, nil
}

// Crypto seals and opens data as it is and records the seals.
type Crypto struct {
	OpenErr   error
	SealErr   error
	SealCalls int
	LastCtx   []byte
}

func (f *Crypto) SealData(ctx context.Context, dataContext, plain []byte) ([]byte, error) {
	f.SealCalls++
	f.LastCtx = slices.Clone(dataContext)
	if f.SealErr != nil {
		return nil, f.SealErr
	}
	return slices.Clone(plain), nil
}

func (f *Crypto) OpenData(ctx context.Context, dataContext, sealed []byte) ([]byte, error) {
	f.LastCtx = slices.Clone(dataContext)
	if f.OpenErr != nil {
		return nil, f.OpenErr
	}
	return slices.Clone(sealed), nil
}

// Box opens a box as it is, or fails with Err.
type Box struct {
	Err error
}

func (f *Box) OpenBox(ctx context.Context, _, sealed []byte) ([]byte, error) {
	if f.Err != nil {
		return nil, f.Err
	}
	return slices.Clone(sealed), nil
}

// Identity is the identity of this device. It signs with Sign, or fails with SignErr.
type Identity struct {
	Pub     session.Identity
	Err     error
	SignErr error
}

func (f *Identity) GetPublicIdentity(ctx context.Context) (session.Identity, error) {
	if f.Err != nil {
		return session.Identity{}, f.Err
	}
	return f.Pub, nil
}

func (f *Identity) SignAsDevice(ctx context.Context, message []byte) ([]byte, error) {
	if f.SignErr != nil {
		return nil, f.SignErr
	}
	return Sign(f.Pub.DeviceSignKey, message), nil
}

// Files is the files of a vault in memory, with the errors each path fails with.
type Files struct {
	Data         map[string][]byte
	Stats        map[string]domain.FileStat
	ReadErr      map[string]error
	CreateErr    map[string]error
	WriteErr     map[string]error
	CreateCalls  []string
	WriteCalls   []string
	LastBaseline domain.FileStat
}

func (f *Files) StatFile(ctx context.Context, path string) (domain.FileStat, error) {
	if _, ok := f.Data[path]; !ok {
		return domain.FileStat{}, host.ErrNotExist
	}
	return f.Stats[path], nil
}

func (f *Files) Read(ctx context.Context, path string) ([]byte, domain.FileStat, error) {
	if err, ok := f.ReadErr[path]; ok {
		return nil, domain.FileStat{}, err
	}
	content, ok := f.Data[path]
	if !ok {
		return nil, domain.FileStat{}, host.ErrNotExist
	}
	return slices.Clone(content), f.Stats[path], nil
}

func (f *Files) Write(ctx context.Context, path string, content []byte, baseline domain.FileStat) (domain.FileStat, error) {
	f.WriteCalls = append(f.WriteCalls, path)
	f.LastBaseline = baseline
	if err, ok := f.WriteErr[path]; ok {
		return domain.FileStat{}, err
	}
	f.Data[path] = slices.Clone(content)
	return f.Stats[path], nil
}

func (f *Files) Create(ctx context.Context, path string, content []byte) error {
	f.CreateCalls = append(f.CreateCalls, path)
	if err, ok := f.CreateErr[path]; ok {
		return err
	}
	f.Data[path] = slices.Clone(content)
	return nil
}

func (f *Files) ListFileChanges(ctx context.Context, _ host.FileChangeQuery) (host.FileChangePage, error) {
	return host.FileChangePage{}, nil
}

// Notes removes notes from Files and records the removed paths.
type Notes struct {
	Files    *Files
	Err      error
	Removals []host.NoteRemoval
	Removed  []string
}

func (f *Notes) EnsureIndexed(ctx context.Context) (host.IndexState, error) {
	return host.IndexState{}, nil
}

func (f *Notes) RemoveNotes(ctx context.Context, paths []string) ([]host.NoteRemoval, error) {
	f.Removed = append(f.Removed, paths...)
	if f.Err != nil {
		return nil, f.Err
	}
	if len(f.Removals) > 0 {
		return f.Removals, nil
	}
	out := make([]host.NoteRemoval, len(paths))
	for i, p := range paths {
		delete(f.Files.Data, p)
		out[i] = host.NoteRemoval{Path: p}
	}
	return out, nil
}

// NoteHost returns Notes for every vault.
type NoteHost struct {
	Notes *Notes
}

func (f *NoteHost) GetNotes(_ domain.VaultID) ports.Notes { return f.Notes }

// Records keeps the records of one vault in memory, with the errors reading and writing fail with.
type Records struct {
	Records    []transfer.FileRecord
	ReadErr    error
	WriteErr   error
	WriteErrAt int
	WriteCalls int
}

func (f *Records) ReadRecords(ctx context.Context, _ domain.VaultID) ([]transfer.FileRecord, error) {
	if f.ReadErr != nil {
		return nil, f.ReadErr
	}
	return slices.Clone(f.Records), nil
}

func (f *Records) WriteRecords(ctx context.Context, _ domain.VaultID, records []transfer.FileRecord) error {
	f.WriteCalls++
	if f.WriteErr != nil && (f.WriteErrAt == 0 || f.WriteCalls == f.WriteErrAt) {
		return f.WriteErr
	}
	f.Records = slices.Clone(records)
	return nil
}
