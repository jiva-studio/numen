package stacktest

import (
	"bytes"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/bucketedge"
)

type PartLogEntry struct {
	Blob      string
	Part      uint32
	Direction string
	From      int64
	Bytes     int64
}

// blobEdge is the network edge of the computers towards the bucket that holds the blobs: the signed addresses of the real server lead there,
// not to the server, so the faults of the blob transfers are made on the side of the plugin, in the link of each computer.
type blobEdge struct {
	mu          sync.Mutex
	breakOffset int64
	hasBreak    bool
	log         []PartLogEntry
}

// BreakDownloadsAt makes every download of a blob break at the stored byte offset, until RestoreDownloads. The bytes
// below the offset arrive whatever the order of the requests.
func (s *Server) BreakDownloadsAt(t *testing.T, offset int64) {
	t.Helper()
	s.blob.mu.Lock()
	defer s.blob.mu.Unlock()
	s.blob.hasBreak, s.blob.breakOffset = true, offset
}

// RestoreDownloads ends the break of BreakDownloadsAt.
func (s *Server) RestoreDownloads(t *testing.T) {
	t.Helper()
	s.blob.mu.Lock()
	defer s.blob.mu.Unlock()
	s.blob.hasBreak = false
}

func (s *Server) GetPartLog(t *testing.T) []PartLogEntry {
	t.Helper()
	s.blob.mu.Lock()
	defer s.blob.mu.Unlock()
	return append([]PartLogEntry(nil), s.blob.log...)
}

func (s *Server) roundTripBlob(r *http.Request) (*http.Response, error) {
	if s.isUnreachable() {
		return bucketedge.AnswerError(r, http.StatusServiceUnavailable), nil
	}
	if r.Method == http.MethodPut {
		return s.putBlob(r)
	}
	response, err := http.DefaultTransport.RoundTrip(r)
	if err != nil || r.Method != http.MethodGet {
		return response, err
	}
	return s.readBlob(r, response)
}

func (s *Server) isUnreachable() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.isDown
}

func (s *Server) putBlob(r *http.Request) (*http.Response, error) {
	r, body, err := bucketedge.ReadUpload(r)
	if err != nil {
		return nil, err
	}
	// The bucket of the sync storage has Object Lock, which refuses a write without the Content-MD5 of its body.
	if !bucketedge.HasContentMD5(r, body) {
		return bucketedge.AnswerError(r, http.StatusBadRequest), nil
	}
	response, err := http.DefaultTransport.RoundTrip(r)
	if err != nil {
		return nil, err
	}
	size := max(r.ContentLength, 0)
	part, err := strconv.ParseUint(r.URL.Query().Get("partNumber"), 10, 32)
	if err != nil {
		part = 0
	}
	s.blob.mu.Lock()
	s.blob.log = append(s.blob.log, PartLogEntry{Blob: getBlobName(r), Part: uint32(part), Direction: "put", From: 0, Bytes: size})
	s.blob.mu.Unlock()
	return response, nil
}

func (s *Server) readBlob(r *http.Request, response *http.Response) (*http.Response, error) {
	body, err := io.ReadAll(response.Body)
	if closeErr := response.Body.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return nil, err
	}
	s.blob.mu.Lock()
	from := int64(0)
	if _, after, isRange := strings.Cut(r.Header.Get("Range"), "="); isRange {
		first, _, _ := strings.Cut(after, "-")
		parsed, err := strconv.ParseInt(first, 10, 64)
		if err == nil {
			from = parsed
		}
	}
	direction := "get"
	if r.Header.Get("Range") != "" {
		direction = "get-range"
	}
	s.blob.log = append(s.blob.log, PartLogEntry{Blob: getBlobName(r), Part: 0, Direction: direction, From: from, Bytes: int64(len(body))})
	delivered := body
	if s.blob.hasBreak && from+int64(len(body)) > s.blob.breakOffset {
		delivered = body[:max(s.blob.breakOffset-from, 0)]
	}
	s.blob.mu.Unlock()
	if len(delivered) < len(body) {
		response.Body = io.NopCloser(io.MultiReader(bytes.NewReader(delivered), errReader{io.ErrUnexpectedEOF}))
		return response, nil
	}
	response.Body = io.NopCloser(bytes.NewReader(body))
	response.ContentLength = int64(len(body))
	response.Header.Del("Content-Length")
	return response, nil
}

func getBlobName(r *http.Request) string {
	return strings.TrimPrefix(r.URL.Path, "/")
}

type errReader struct{ err error }

func (r errReader) Read([]byte) (int, error) { return 0, r.err }
