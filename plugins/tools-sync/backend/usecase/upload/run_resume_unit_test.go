package upload

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
)

// partsRun is an upload of a file of 250 bytes in parts of 100, 100 and 50 through a sealer that stores the plain
// bytes as they are.
type partsRun struct {
	run     *run
	stored  []byte
	stat    domain.FileStat
	uploads *fakeUploads
	entries *fakeUploadEntries
	crypto  *fakeCrypto
	sent    *flightLog
}

func newPartsRun(t *testing.T) *partsRun {
	t.Helper()
	stored := make([]byte, 250)
	for i := range stored {
		stored[i] = byte(i%251 + 1)
	}
	stat := domain.FileStat{Path: "Videos/Trip.mp4", Hash: note.Hash(stored), Size: int64(len(stored)), ModTime: fixedTime()}
	p := &partsRun{
		stored: stored, stat: stat, entries: &fakeUploadEntries{}, crypto: &fakeCrypto{}, sent: &flightLog{},
		uploads: &fakeUploads{startOut: transfer.Upload{Vault: unitRemoteID(), Blob: []byte("blob-1"), PartSize: 100, PartCount: 3}},
	}
	in := transfer.UploadInput{Vault: unitVaultID, RemoteID: unitRemoteID(), Path: stat.Path, Stat: stat, FileID: unitFileID(50)}
	transfers := memoryTransfers(stored, stat)
	sealer := &fakeStoredBlob{storedSize: int64(len(stored)), readFn: func(b []byte, offset int64, plain io.ReaderAt) (int, error) {
		return plain.ReadAt(b, offset)
	}}
	p.run = &run{
		deps: Deps{
			Uploads: p.uploads, Cipher: &fakeBlobEncoder{sealer: sealer}, Entries: p.entries, Crypto: p.crypto,
			Host: &fakeHost{transfers: transfers}, Random: &seqRandom{}, Digests: &fakeDigests{}, Sent: p.sent,
		},
		in: in,
		plain: &plainReader{
			read: func(start, length int64) (host.ByteRange, error) {
				return transfers.ReadBytes(t.Context(), in.Path, start, length)
			},
			stat: stat, size: stat.Size,
		},
	}
	return p
}

func (p *partsRun) keep(t *testing.T, partsDone int) transfer.UploadEntry {
	t.Helper()
	sealedKey, err := p.crypto.SealData(t.Context(), getKeyContext(p.run.in), bytes.Repeat([]byte{7}, 32))
	if err != nil {
		t.Fatal(err)
	}
	done := min(int64(partsDone)*100, int64(len(p.stored)))
	tail := sha256.Sum256(p.stored[done-50 : done])
	return transfer.UploadEntry{
		Version: 2, FileID: p.run.in.FileID, Path: p.stat.Path, PlainSize: p.stat.Size, PlainHash: p.stat.Hash, MTime: p.stat.ModTime.UnixNano(),
		BlobID: []byte("blob-stored"), PartSize: 100, PartCount: 3, StoredSize: 250, Salt: make([]byte, 16), SealedKey: sealedKey,
		PartsDone: partsDone, StoredHashState: slices.Clone(p.stored[:done]),
		Plain: transfer.PlainProgress{HashState: slices.Clone(p.stored[:done]), Hashed: done, TailHash: tail[:]},
	}
}

func (p *partsRun) countEntriesOfTheFile() int {
	count := 0
	for _, e := range p.entries.entries {
		if bytes.Equal(e.FileID, p.run.in.FileID) {
			count++
		}
	}
	return count
}

func (p *partsRun) getPutNumbers() []int {
	numbers := make([]int, 0, len(p.uploads.puts))
	for _, put := range p.uploads.puts {
		numbers = append(numbers, put.number)
	}
	slices.Sort(numbers)
	return numbers
}

func TestSendParts_KeepsAnUploadOfFormatVersionTwo(t *testing.T) {
	t.Parallel()
	p := newPartsRun(t)

	if _, err := p.run.sendParts(t.Context(), [32]byte{1}, [16]byte{2}); err != nil {
		t.Fatal(err)
	}

	if len(p.entries.entries) != 1 || p.entries.entries[0].Version != 2 {
		t.Errorf("stored entries = %+v, want one of format version 2", p.entries.entries)
	}
}

func TestSendParts_GoesOnFromAnUploadOfFormatVersionTwo(t *testing.T) {
	t.Parallel()
	p := newPartsRun(t)
	p.entries.entries = []transfer.UploadEntry{p.keep(t, 2)}
	p.uploads.resumeOut = transfer.Upload{Vault: unitRemoteID(), Blob: []byte("blob-stored"), Done: []int{1, 2}}

	result, err := p.run.sendParts(t.Context(), [32]byte{1}, [16]byte{2})

	if err != nil || !bytes.Equal(result.BlobID, []byte("blob-stored")) {
		t.Fatalf("sendParts = %+v, %v, want the stored blob", result, err)
	}
	if p.uploads.startCalls != 0 || !slices.Equal(p.getPutNumbers(), []int{3}) {
		t.Errorf("reservations = %d and parts sent %v, want none and part 3", p.uploads.startCalls, p.getPutNumbers())
	}
	if p.sent.sent != 250 {
		t.Errorf("bytes counted as sent = %d, want the 200 stored and the 50 of part 3", p.sent.sent)
	}
}

func TestSendParts_SendsTheFirstPartAgainWhenTheServerHasOnlyALaterOne(t *testing.T) {
	t.Parallel()
	p := newPartsRun(t)
	p.entries.entries = []transfer.UploadEntry{p.keep(t, 2)}
	p.uploads.resumeOut = transfer.Upload{Vault: unitRemoteID(), Blob: []byte("blob-stored"), Done: []int{2}}

	if _, err := p.run.sendParts(t.Context(), [32]byte{1}, [16]byte{2}); err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(p.getPutNumbers(), []int{1, 3}) {
		t.Errorf("parts sent = %v, want 1 and 3: the server holds only part 2", p.getPutNumbers())
	}
}

func TestSendParts_ReturnsTheFailureToReadAPartTheServerLost(t *testing.T) {
	t.Parallel()
	p := newPartsRun(t)
	p.entries.entries = []transfer.UploadEntry{p.keep(t, 2)}
	p.uploads.resumeOut = transfer.Upload{Vault: unitRemoteID(), Blob: []byte("blob-stored"), Done: []int{1}}
	rejected := errors.New("the file cannot be read")
	read := p.run.plain.read
	p.run.plain.read = func(start, length int64) (host.ByteRange, error) {
		if start < 100 {
			return host.ByteRange{}, rejected
		}
		return read(start, length)
	}

	_, err := p.run.sendParts(t.Context(), [32]byte{1}, [16]byte{2})

	if !errors.Is(err, rejected) {
		t.Errorf("sendParts = %v, want the failure to read part 1 again", err)
	}
}

func TestSendParts_ReturnsTheFailureToAbortTheUploadOfAChangedFile(t *testing.T) {
	t.Parallel()
	p := newPartsRun(t)
	stored := p.keep(t, 2)
	stored.PlainHash = note.Hash([]byte("the file before"))
	p.entries.entries = []transfer.UploadEntry{stored}
	p.uploads.abortErr = errors.New("the server rejected the abort")

	_, err := p.run.sendParts(t.Context(), [32]byte{1}, [16]byte{2})

	if !errors.Is(err, p.uploads.abortErr) || p.uploads.startCalls != 0 {
		t.Errorf("sendParts = %v after %d reservations, want the rejected abort and no reservation", err, p.uploads.startCalls)
	}
}

func TestSendParts_KeepsOneEntryOfAFileAfterItsStoredUploadIsDropped(t *testing.T) {
	t.Parallel()
	p := newPartsRun(t)
	stored := p.keep(t, 2)
	stored.PlainHash = note.Hash([]byte("the file before"))
	p.entries.entries = []transfer.UploadEntry{stored}
	p.uploads.putErr = errors.New("the bucket rejected the part")

	if _, err := p.run.sendParts(t.Context(), [32]byte{1}, [16]byte{2}); !errors.Is(err, p.uploads.putErr) {
		t.Fatalf("sendParts = %v, want the rejected part", err)
	}

	if got := p.countEntriesOfTheFile(); got != 1 {
		t.Errorf("entries of the file = %d, want the one of the new upload", got)
	}
}

func TestSendParts_ReturnsTheFailureToReadTheEntriesWhenAPartIsSent(t *testing.T) {
	t.Parallel()
	p := newPartsRun(t)
	p.entries.readErr, p.entries.readErrAt = errors.New("the entries cannot be read"), 3

	_, err := p.run.sendParts(t.Context(), [32]byte{1}, [16]byte{2})

	if !errors.Is(err, p.entries.readErr) {
		t.Errorf("sendParts = %v, want the failure to read the entries", err)
	}
}

func TestSendParts_FinishesAnUploadWhoseCompletionAnswerWasLost(t *testing.T) {
	t.Parallel()
	p := newPartsRun(t)
	p.entries.entries = []transfer.UploadEntry{p.keep(t, 3)}
	p.uploads.resumeErr = transfer.ErrUploadGone

	result, err := p.run.sendParts(t.Context(), [32]byte{1}, [16]byte{2})

	if err != nil || !bytes.Equal(result.BlobID, []byte("blob-stored")) {
		t.Fatalf("sendParts = %+v, %v, want the stored blob", result, err)
	}
	if p.uploads.startCalls != 0 || len(p.uploads.puts) != 0 {
		t.Errorf("reservations = %d and parts sent = %d, want none", p.uploads.startCalls, len(p.uploads.puts))
	}
}

func TestExecute_NamesTheFailureToMakeTheKeyOfAFile(t *testing.T) {
	t.Parallel()
	p := newPartsRun(t)
	p.run.deps.Random = &seqRandom{err: errors.New("no random bytes")}

	_, err := (&UploadFile{deps: p.run.deps}).Execute(t.Context(), p.run.in)

	if err == nil || !strings.Contains(err.Error(), "make the key of a file") {
		t.Errorf("Execute = %v, want the failure to make the key named", err)
	}
}

func TestExecute_CountsTheBytesOfAFileSentWhole(t *testing.T) {
	t.Parallel()
	p := newPartsRun(t)
	p.run.deps.Cipher = &fakeBlobEncoder{}

	if _, err := (&UploadFile{deps: p.run.deps}).Execute(t.Context(), p.run.in); err != nil {
		t.Fatal(err)
	}

	if want := int64(len("sealed:") + 250); p.sent.sent != want {
		t.Errorf("bytes counted as sent = %d, want the %d of the sealed body", p.sent.sent, want)
	}
}

func TestUploadFile_CountsOnlyAPositiveCountOfSentBytes(t *testing.T) {
	t.Parallel()
	sent := &flightLog{}
	use := NewUploadFile(Deps{Sent: sent})

	use.AddSentBytes(unitVaultID, 1)
	use.AddSentBytes(unitVaultID, 0)
	use.AddSentBytes(unitVaultID, -5)
	NewUploadFile(Deps{}).AddSentBytes(unitVaultID, 3)

	if sent.sent != 1 || len(sent.events) != 1 {
		t.Errorf("counted bytes = %d in %d counts, want 1 in one count", sent.sent, len(sent.events))
	}
}
