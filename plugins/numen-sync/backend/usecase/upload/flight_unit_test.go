package upload

import (
	"bytes"
	"context"
	"errors"
	"io"
	"slices"
	"sync"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// flightLog is the order of the reads of the parts and of the counts of the bytes sent, which the flight does on the
// goroutine of the upload.
type flightLog struct {
	mu     sync.Mutex
	events []string
	sent   int64
}

func (l *flightLog) add(event string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.events = append(l.events, event)
}

func (l *flightLog) AddPendingBytes(domain.VaultID, int64) {}

func (l *flightLog) AddMovedBytes(_ domain.VaultID, n int64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.events = append(l.events, "sent")
	l.sent += n
}

func (l *flightLog) GetMovedBytes(domain.VaultID) (int64, int64) { return l.sent, 0 }

func (l *flightLog) countReadsBeforeFirstSent() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Index(l.events, "sent")
}

func newNumberedBlob(partSize int64, count int, log *flightLog) *fakeStoredBlob {
	return &fakeStoredBlob{
		storedSize: partSize*int64(count-1) + 1,
		readFn: func(p []byte, offset int64, _ io.ReaderAt) (int, error) {
			log.add("read")
			for i := range p {
				p[i] = []byte{1, 2, 3, 4, 5, 6, 7, 8}[offset/partSize]
			}
			return len(p), nil
		},
	}
}

func newFlightRun(uploads ports.Uploads, log *flightLog) *run {
	stat := domain.FileStat{Path: "Videos/Trip.bin", Size: 10, Hash: note.Hash([]byte("0123456789")), ModTime: fixedTime()}
	return &run{
		deps: Deps{Uploads: uploads, Entries: &fakeUploadEntries{}, Digests: &fakeDigests{}, Sent: log},
		in:   transfer.UploadInput{Vault: unitVaultID, RemoteID: unitRemoteID(), Path: stat.Path, Stat: stat, FileID: unitFileID(40)},
		plain: &plainReader{
			read: func(int64, int64) (host.ByteRange, error) { return host.ByteRange{Content: nil, Stat: stat}, nil },
			stat: stat, size: stat.Size,
		},
	}
}

func newFlightSession(r *run, sealer ports.StoredBlob, partSize int64, count int, done []int) *session {
	return &session{
		up:     transfer.Upload{Vault: unitRemoteID(), Blob: []byte("blob"), PartSize: partSize, PartCount: count, Done: done},
		entry:  transfer.UploadEntry{FileID: r.in.FileID, Path: r.in.Path, PartSize: partSize, PartCount: count},
		sealer: sealer, hasher: &fakeDigest{}, plain: newPlainSource(r.plain, &fakeDigest{}),
	}
}

func TestFlight_SendsAsManyPartsAtOnceAsItsLimitAllows(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		partSize int64
		count    int
		limit    int
	}{
		{name: "parts of 1 MiB", partSize: 1 << 20, count: 6, limit: 4},
		{name: "parts of 16 MiB and 1 byte", partSize: 16<<20 + 1, count: 4, limit: 3},
		{name: "parts of 32 MiB", partSize: 32 << 20, count: 3, limit: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			log := &flightLog{}
			r := newFlightRun(&fakeUploads{}, log)
			s := newFlightSession(r, newNumberedBlob(tc.partSize, tc.count, log), tc.partSize, tc.count, nil)

			if err := newFlight(s).send(t.Context(), r, s); err != nil {
				t.Fatal(err)
			}

			if got := log.countReadsBeforeFirstSent(); got != tc.limit {
				t.Errorf("parts read before the first was sent = %d, want %d (events %v)", got, tc.limit, log.events)
			}
		})
	}
}

// pairedUploads holds each put until a second put started, and keeps the bytes each put had then.
type pairedUploads struct {
	*fakeUploads
	mu      sync.Mutex
	started int
	both    chan struct{}
	bodies  map[int][]byte
}

func (u *pairedUploads) PutPart(_ context.Context, _ transfer.Upload, number int, body []byte) error {
	u.mu.Lock()
	u.started++
	if u.started == 2 {
		close(u.both)
	}
	u.mu.Unlock()
	<-u.both
	u.mu.Lock()
	defer u.mu.Unlock()
	u.bodies[number] = slices.Clone(body)
	return nil
}

func TestFlight_SendsEachPartWithItsOwnBytesWhenTheServerHasAnEarlierOne(t *testing.T) {
	t.Parallel()
	log := &flightLog{}
	uploads := &pairedUploads{fakeUploads: &fakeUploads{}, both: make(chan struct{}), bodies: map[int][]byte{}}
	r := newFlightRun(uploads, log)
	s := newFlightSession(r, &fakeStoredBlob{storedSize: 24, readFn: newNumberedBlob(8, 3, log).readFn}, 8, 3, []int{1})

	if err := newFlight(s).send(t.Context(), r, s); err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(uploads.bodies[2], bytes.Repeat([]byte{2}, 8)) || !bytes.Equal(uploads.bodies[3], bytes.Repeat([]byte{3}, 8)) {
		t.Errorf("bodies sent = %v, want part 2 of twos and part 3 of threes", uploads.bodies)
	}
}

func TestFlight_CountsTheBytesOfEachPartWithThePartsOnTheServer(t *testing.T) {
	t.Parallel()
	log := &flightLog{}
	r := newFlightRun(&fakeUploads{}, log)
	s := newFlightSession(r, &fakeStoredBlob{storedSize: 20, readFn: newNumberedBlob(8, 3, log).readFn}, 8, 3, []int{2})

	if err := newFlight(s).send(t.Context(), r, s); err != nil {
		t.Fatal(err)
	}

	if log.sent != 20 {
		t.Errorf("bytes counted as sent = %d, want the 20 of the three parts", log.sent)
	}
}

func TestFlight_CountsNoBytesOfAPartTheServerDidNotStore(t *testing.T) {
	t.Parallel()
	rejected := errors.New("the bucket answered 503")
	log := &flightLog{}
	r := newFlightRun(&fakeUploads{putErr: rejected, putErrPart: 3}, log)
	s := newFlightSession(r, &fakeStoredBlob{storedSize: 24, readFn: newNumberedBlob(8, 3, log).readFn}, 8, 3, nil)

	if err := newFlight(s).send(t.Context(), r, s); !errors.Is(err, rejected) {
		t.Fatalf("send = %v, want the answer of the bucket", err)
	}

	if log.sent != 16 {
		t.Errorf("bytes counted as sent = %d, want the 16 of the two parts the server stored", log.sent)
	}
}

func TestFlight_ReturnsTheFailureOfAReadOfAPart(t *testing.T) {
	t.Parallel()
	rejected := errors.New("the file cannot be read")
	log := &flightLog{}
	uploads := &fakeUploads{}
	r := newFlightRun(uploads, log)
	sealer := &fakeStoredBlob{storedSize: 24, readFn: func(p []byte, offset int64, _ io.ReaderAt) (int, error) {
		if offset >= 8 {
			return 0, rejected
		}
		return len(p), nil
	}}
	s := newFlightSession(r, sealer, 8, 3, nil)

	err := newFlight(s).send(t.Context(), r, s)

	if !errors.Is(err, rejected) {
		t.Errorf("send = %v, want the failure of the read", err)
	}
	if len(uploads.puts) != 1 {
		t.Errorf("parts sent = %d, want only the part read before the failure", len(uploads.puts))
	}
}

// failingSaves gives digests whose state cannot be stored for the plain bytes.
type failingSaves struct {
	err     error
	created int
}

func (d *failingSaves) Create() ports.Digest {
	d.created++
	return &fakeDigest{saveErr: d.err}
}

func TestFlight_ReturnsTheFailureToKeepTheHashOfThePlainBytes(t *testing.T) {
	t.Parallel()
	rejected := errors.New("the hash cannot be stored")
	log := &flightLog{}
	uploads := &fakeUploads{}
	r := newFlightRun(uploads, log)
	s := newFlightSession(r, &fakeStoredBlob{storedSize: 24, readFn: newNumberedBlob(8, 3, log).readFn}, 8, 3, nil)
	s.plain = newPlainSource(r.plain, (&failingSaves{err: rejected}).Create())

	err := newFlight(s).send(t.Context(), r, s)

	if !errors.Is(err, rejected) || len(uploads.puts) != 0 {
		t.Errorf("send = %v after %d parts, want the failure to keep the hash and no part sent", err, len(uploads.puts))
	}
}
