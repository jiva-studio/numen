package pulltest

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"math"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/syncformat"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/pull/adopt"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/pull/apply"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/pull/content"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/pull/fetch"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/pull/folder"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/pull/internalapply"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/pull/local"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/pull/removal"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/pull/renames"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/pull/report"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/pull/rollback"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/pull/verify"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/pull/write"
)

// Vault is the vault every world pulls into.
const Vault = domain.VaultID("v1")

// World is one pull of Vault over fakes: the fakes, and the pieces Build makes of them.
type World struct {
	Format    *Format
	Opener    *Opener
	Blobs     *Blobs
	Crypto    *Crypto
	Files     *Files
	Transfers *Transfers
	Absent    *Absent
	Host      *Host
	State     *State
	Downloads *Downloads
	Conflicts *Conflicts
	Clock     *Clock
	Health    *Health
	Revisions *Revisions
	Guard     *Guard
	Moves     *Moves
	Data      *Data

	Declared  transfer.MaskSet
	Remote    []byte
	VaultKey  [32]byte
	Input     ports.PullInput
	LazyHeavy bool
	Link      *vaultlink.Link

	Local    *local.Files
	Records  *transfer.Table
	Progress *restore.Progress
	Report   *report.Report
	Retries  apply.Waits
	Verifier *verify.Verifier
	Detector *rollback.Detector
	Removals *removal.Queue
}

// NewWorld returns a world with an empty vault, a link to the remote vault with one key, and its pieces built.
func NewWorld(t *testing.T) *World {
	t.Helper()
	remote := bytes.Repeat([]byte{0xde}, 16)
	key := MakeKey(0x33)
	files := &Files{
		Stats: map[string]domain.FileStat{}, StatErr: map[string]error{}, Created: map[string][]byte{}, Written: map[string][]byte{},
		CreateErr: nil, WriteErr: nil,
	}
	transfers := &Transfers{Moves: nil, Removals: nil, Placed: nil, MoveErr: nil, RemoveErr: nil, PlaceErr: nil}
	absent := &Absent{Listed: nil, Put: nil, PutCount: 0, ListErr: nil, PutErr: nil, EvictErr: nil, CompletedAt: nil}
	var link vaultlink.Link
	link.RemoteVaultID, link.SealedKey = hex.EncodeToString(remote), slices.Clone(key[:])
	w := &World{
		Format: &Format{CheckErr: nil, IsVerified: true, CheckPageErr: nil, PageChecks: nil},
		Opener: &Opener{Err: nil}, Blobs: &Blobs{
			Bodies: map[string][]byte{}, Err: nil, Gather: 0, MostAtOnce: 0, Located: nil, mu: sync.Mutex{}, inFlight: 0, gathered: nil,
		},
		Crypto: &Crypto{SealCalls: 0, SealErr: nil, OpenErr: nil}, Files: files, Transfers: transfers, Absent: absent,
		Host: &Host{Files: files, Transfers: transfers, Absent: absent},
		State: &State{
			Link: link, Records: nil, Unrestored: nil, ReadLinkErr: nil, ReadRecordsErr: nil, WriteRecordsErr: nil, UpdateLinkErr: nil,
			UpdateLinkCalls: 0, WriteRecordsCalls: 0,
		},
		Downloads: &Downloads{
			Inputs: nil, Staged: nil, Pending: 0, Moved: 0, mu: sync.Mutex{}, Forgot: nil, Discarded: nil, ExecuteErr: nil, ForgetErr: nil, DiscardErr: nil, SweepErr: nil, SweepCalls: 0,
		},
		Conflicts: &Conflicts{Inputs: nil, Outcome: ports.ConflictOutcome{Applied: nil, Copy: ""}, Err: nil},
		Clock:     &Clock{Time: time.Date(2026, time.February, 10, 12, 0, 0, 0, time.UTC)},
		Health:    &Health{Reported: map[string]health.Item{}, Cleared: nil, Warned: nil, ReportErr: nil, ClearErr: nil},
		Revisions: &Revisions{Pages: nil, Errs: map[int]error{}, Since: nil, Calls: 0},
		Guard:     &Guard{Verdict: transfer.Go, Err: nil, Inputs: nil},
		Moves:     &Moves{Paths: nil, Err: nil, Calls: 0},
		Data:      &Data{Entries: nil, Kept: vaultlink.DataEntries{Masks: nil, Sources: nil, IsListingNeeded: false}, Switches: nil, ListErr: nil},
		Declared:  nil,
		Remote:    remote, VaultKey: key,
		Input:     ports.PullInput{VaultID: Vault, IsAuthor: func([]byte) bool { return true }, Shares: nil},
		LazyHeavy: false, Link: &link,
		Local: nil, Records: nil, Progress: nil, Report: nil, Retries: apply.NewRetries(nil), Verifier: nil, Detector: nil, Removals: nil,
	}
	w.Build()
	return w
}

// Build makes the pieces of a pull again over the records of the state, the link, the input and LazyHeavy.
func (w *World) Build() {
	w.BuildOver(w.Link, transfer.NewTable(slices.Clone(w.State.Records)), restore.NewProgress())
}

// BuildOver makes again the verifier, the detector, the files, the report and the removals, over a link, records and
// progress a pull made.
func (w *World) BuildOver(link *vaultlink.Link, records *transfer.Table, progress *restore.Progress) {
	keys := []vaultlink.VaultKey{{Epoch: 0, Key: slices.Clone(w.VaultKey[:])}}
	w.Link, w.Records, w.Progress = link, records, progress
	w.Verifier = verify.New(w.Format, syncformat.New(), w.Remote, keys, w.Input)
	w.Detector = rollback.New(w.Link, w.State.Unrestored)
	w.Local = local.New(local.Source{Vaults: w.Host, IsLazyHeavy: w.LazyHeavy, Data: w.Data}, Vault)
	w.Report = report.New(w.Health, Vault)
	w.Removals = removal.New(w.Guard, w.Clock, Vault, w.Link, w.Local, w.Records)
}

// NewFetcher returns a fresh fetcher over the blobs and downloads of the world, so each applier starts and stops its own.
func (w *World) NewFetcher() *fetch.Fetcher {
	return fetch.New(fetch.Deps{Blobs: w.Blobs, Opener: w.Opener, Downloads: w.Downloads, Files: w.Local, Addresses: w.Blobs}, Vault, w.Remote)
}

// NewAdopter returns the adopter of the records of the pull.
func (w *World) NewAdopter() *adopt.Adopter {
	return adopt.New(w.Crypto, w.Remote, w.Records, w.Local)
}

// NewWriter returns the writer of the heads of the pull.
func (w *World) NewWriter() *write.Writer { return w.newWriter(w.NewFetcher()) }

func (w *World) newWriter(fetcher *fetch.Fetcher) *write.Writer {
	return write.New(
		write.Deps{Downloads: w.Downloads, Conflicts: w.Conflicts, Health: w.Health, Clock: w.Clock, Records: w.State},
		write.Parts{
			Vault: Vault, Fetcher: fetcher, Adopter: w.NewAdopter(),
			Files: w.Local, Table: w.Records, Progress: w.Progress,
		},
	)
}

// NewContent returns the applier of the heads of the pull.
func (w *World) NewContent() *content.Applier { return w.newContent(w.NewFetcher()) }

func (w *World) newContent(fetcher *fetch.Fetcher) *content.Applier {
	return content.New(content.Parts{
		Files: w.Local, AbsentFiles: w.Local, Adopter: w.NewAdopter(), Writer: w.newWriter(fetcher),
		Renames: renames.New(w.Moves, Vault, w.Records), Table: w.Records, Progress: w.Progress,
	})
}

// NewInternal returns the applier of the declared files of the pull.
func (w *World) NewInternal() *internalapply.Applier { return w.newInternal(w.NewFetcher()) }

func (w *World) newInternal(fetcher *fetch.Fetcher) *internalapply.Applier {
	return internalapply.New(internalapply.Parts{
		Declared: w.Declared, Files: w.Local, Writer: w.newWriter(fetcher), Adopter: w.NewAdopter(), Table: w.Records, Link: w.Link,
		Clock: w.Clock, Progress: w.Progress,
	})
}

// NewRemovals returns the removals of the pull, of notes and of declared files.
func (w *World) NewRemovals() *internalapply.RemovalRouter {
	return w.NewInternal().RouteRemovals(w.Removals)
}

// NewFolders returns the mover of the folders whose files a page all moves.
func (w *World) NewFolders() *folder.Mover {
	return folder.New(folder.Parts{Verifier: w.Verifier, Detector: w.Detector, Files: w.Local, Table: w.Records, Progress: w.Progress})
}

// NewApplier returns the applier of the pages of the pull.
func (w *World) NewApplier() *apply.Applier {
	fetcher := w.NewFetcher()
	return apply.New(apply.Parts{
		Verifier: w.Verifier, Detector: w.Detector, Folders: w.NewFolders(), Content: w.newInternal(fetcher).RouteContent(w.newContent(fetcher)), Fetches: fetcher, Removals: w.NewRemovals(),
		Records: w.Records, Report: w.Report, Progress: w.Progress, Retries: w.Retries, Clock: w.Clock, Vault: Vault,
	})
}

// SetRecords puts the records in the state and builds the pieces again over them.
func (w *World) SetRecords(list ...transfer.FileRecord) {
	w.State.Records = list
	w.Build()
}

// MakeRevision returns a signed revision of the file with the content, sealed with the key of the vault, and its
// metadata. Its blob is on the server.
func (w *World) MakeRevision(t *testing.T, seq uint64, fileID []byte, version uint64, filePath string, body []byte) (*note.StoredRevision, note.Meta) {
	t.Helper()
	key := MakeKey(0x55)
	meta := note.Meta{
		Path: filePath, Size: int64(len(body)), MTime: w.Clock.Time.UnixNano(), Hash: note.Hash(body), Key: key[:], Kind: note.KindMarkdown,
	}
	sealed, err := syncformat.New().SealVaultMeta(bytes.NewReader(bytes.Repeat([]byte{byte((seq + 1) & 0xff)}, 64)), w.VaultKey, w.Remote, fileID, meta)
	if err != nil {
		t.Fatalf("SealMeta: %v", err)
	}
	blobID := bytes.Repeat([]byte{byte((seq + 10) & 0xff)}, 16)
	sum := sha256.Sum256(body)
	w.Blobs.Bodies[string(blobID)] = slices.Clone(body)
	var rev note.Revision
	rev.VaultID, rev.FileID, rev.FileVersion, rev.EncryptedMeta = w.Remote, fileID, version, sealed
	rev.BlobID, rev.BlobHash, rev.BlobSize = blobID, sum[:], uint64(len(body))
	rev.AuthorKey, rev.Signature = bytes.Repeat([]byte{0x01}, 32), bytes.Repeat([]byte{0x02}, 64)
	return w.Store(seq, &rev), meta
}

// MakeRemoval returns a signed removal of the file.
func (w *World) MakeRemoval(seq uint64, fileID []byte, version uint64) *note.StoredRevision {
	var rev note.Revision
	rev.VaultID, rev.FileID, rev.IsDeleted, rev.FileVersion = w.Remote, fileID, true, version
	rev.AuthorKey, rev.Signature = bytes.Repeat([]byte{0x01}, 32), bytes.Repeat([]byte{0x02}, 64)
	return w.Store(seq, &rev)
}

// Store returns the revision as the server keeps it at the position.
func (w *World) Store(seq uint64, rev *note.Revision) *note.StoredRevision {
	id := w.Format.GetRevisionID(rev)
	return &note.StoredRevision{Revision: rev, ID: id[:], Seq: seq}
}

// MakeFileID returns a file id of sixteen bytes b.
func MakeFileID(b byte) []byte { return bytes.Repeat([]byte{b}, 16) }

// MakeKey returns a key of thirty-two bytes b.
func MakeKey(b byte) [32]byte { return [32]byte(bytes.Repeat([]byte{b}, 32)) }

// MakeRecord returns a record at recordPath and version that holds the blob and the content of the revision, with an
// old head and a cached key.
func MakeRecord(stored *note.StoredRevision, meta note.Meta, recordPath string, version uint64) transfer.FileRecord {
	return transfer.FileRecord{
		FileID: stored.Revision.FileID, Path: recordPath, BaseHash: meta.Hash, HeadRev: []byte("old-head"), Size: meta.Size,
		ModifiedAt: meta.MTime, Kind: meta.Kind, BlobID: stored.Revision.BlobID, BlobHash: stored.Revision.BlobHash,
		BlobSize: stored.Revision.BlobSize, SealedKey: []byte("cached-key"), Version: version, SentHash: "",
	}
}

// GetHold returns the change before the first held one, and whether the progress holds one. It moves the position
// to the end, so it is read last.
func GetHold(state *restore.Progress) (uint64, bool) {
	state.Advance(math.MaxUint64)
	at := state.GetPosition()
	return at, at != math.MaxUint64
}
