package stream

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
)

type scriptedReader struct {
	reads []struct {
		data []byte
		err  error
	}
	idx int
}

func (r *scriptedReader) Read(p []byte) (int, error) {
	if r.idx >= len(r.reads) {
		return 0, io.EOF
	}
	cur := r.reads[r.idx]
	r.idx++
	return copy(p, cur.data), cur.err
}

func TestByteCounter_TracksBytesAndEndedFlag(t *testing.T) {
	src := &scriptedReader{
		reads: []struct {
			data []byte
			err  error
		}{
			{data: []byte("abc"), err: nil},
			{data: []byte("de"), err: io.EOF},
			{data: []byte("f"), err: nil},
		},
	}
	counter := &byteCounter{source: src, want: 10}
	buf := make([]byte, 8)

	n, err := counter.Read(buf)
	if n != 3 || err != nil || counter.count != 3 || counter.isEnded {
		t.Fatalf("after read 1: n=%d err=%v count=%d ended=%v", n, err, counter.count, counter.isEnded)
	}
	n, err = counter.Read(buf)
	if n != 2 || !errors.Is(err, io.EOF) || counter.count != 5 || !counter.isEnded {
		t.Fatalf("after read 2: n=%d err=%v count=%d ended=%v", n, err, counter.count, counter.isEnded)
	}
	n, err = counter.Read(buf)
	if n != 1 || err != nil || counter.count != 6 || !counter.isEnded {
		t.Fatalf("after read 3: n=%d err=%v count=%d ended=%v (isEnded must stay true)", n, err, counter.count, counter.isEnded)
	}
}

func TestGetReadFailure_ReturnsIntegrityWhenTheWholeBodyCameAndDoesNotOpen(t *testing.T) {
	wantLen := int64(note.BigFileLimit + 1)
	body := &byteCounter{source: strings.NewReader(""), count: wantLen, want: wantLen, isEnded: true}
	err := (&run{}).getReadFailure(transfer.ErrCannotOpenBlob, body)
	if !errors.Is(err, transfer.ErrIntegrity) || !errors.Is(err, transfer.ErrCannotOpenBlob) {
		t.Fatalf("err = %v, want ErrIntegrity wrapping ErrCannotOpenBlob when count == want", err)
	}
}
