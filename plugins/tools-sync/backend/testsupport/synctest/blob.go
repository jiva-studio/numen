package synctest

import (
	"bytes"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/bucketedge"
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
	mu           sync.Mutex
	gets         int
	budget       int
	hasBudget    bool
	isCorrupted  bool
	uploadLimit  int64
	hasUpLimit   bool
	downLimit    int64
	hasDownLimit bool
	log          []PartLogEntry
	putStatuses  []int
	refusedPart  uint32
	gather       *putGather
	putsRunning  int
	mostPuts     int
}

// putGather holds the uploads that arrive until want of them wait together.
type putGather struct {
	want    int
	arrived int
	open    chan struct{}
}

func (s *Server) CountBlobGets() int {
	s.blob.mu.Lock()
	defer s.blob.mu.Unlock()
	return s.blob.gets
}

// FailBlobGetsAfter makes every download of a blob answer 503 once n more have been started, as a connection that
// drops in the middle of a file does. A negative n lifts the limit.
func (s *Server) FailBlobGetsAfter(n int) {
	s.blob.mu.Lock()
	defer s.blob.mu.Unlock()
	s.blob.hasBudget, s.blob.budget = n >= 0, n
}

func (s *Server) SetBlobCorruption(isOn bool) {
	s.blob.mu.Lock()
	defer s.blob.mu.Unlock()
	s.blob.isCorrupted = isOn
}

func (s *Server) StopAfterUploadBytes(t *testing.T, n int64) {
	t.Helper()
	s.blob.mu.Lock()
	defer s.blob.mu.Unlock()
	s.blob.hasUpLimit, s.blob.uploadLimit = true, n
}

func (s *Server) StopAfterDownloadBytes(t *testing.T, n int64) {
	t.Helper()
	s.blob.mu.Lock()
	defer s.blob.mu.Unlock()
	s.blob.hasDownLimit, s.blob.downLimit = true, n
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
	if r.Method == http.MethodGet && s.blob.takeGet() {
		return bucketedge.AnswerError(r, http.StatusServiceUnavailable), nil
	}
	if r.Method == http.MethodPut {
		if status := s.blob.takePutStatus(); status != 0 {
			return bucketedge.AnswerError(r, status), nil
		}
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

func (e *blobEdge) takeGet() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.gets++
	if !e.hasBudget {
		return false
	}
	if e.budget <= 0 {
		return true
	}
	e.budget--
	return false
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
	part, err := strconv.ParseUint(r.URL.Query().Get("partNumber"), 10, 32)
	if err != nil {
		part = 0
	}
	if s.blob.isRefused(uint32(part)) {
		return bucketedge.AnswerError(r, http.StatusServiceUnavailable), nil
	}
	s.blob.enterPut()
	defer s.blob.leavePut()
	size := max(r.ContentLength, 0)
	if !s.takeUploadBudget(size) {
		return bucketedge.AnswerError(r, http.StatusServiceUnavailable), nil
	}
	response, err := http.DefaultTransport.RoundTrip(r)
	if err != nil {
		return nil, err
	}
	s.blob.mu.Lock()
	s.blob.log = append(s.blob.log, PartLogEntry{Blob: getBlobName(r), Part: uint32(part), Direction: "put", From: 0, Bytes: size})
	s.blob.mu.Unlock()
	return response, nil
}

// takeUploadBudget counts an upload against the bytes StopAfterUploadBytes lets through, as it arrives, and stops the
// server once they are spent; an upload that arrives at a stopped server is refused. Uploads that run at once are
// decided in the order they arrive.
func (s *Server) takeUploadBudget(size int64) bool {
	s.blob.mu.Lock()
	defer s.blob.mu.Unlock()
	if s.isUnreachable() {
		return false
	}
	if !s.blob.hasUpLimit {
		return true
	}
	s.blob.uploadLimit -= size
	if s.blob.uploadLimit <= 0 {
		s.blob.hasUpLimit = false
		s.SetDown(true)
	}
	return true
}

// RefuseBlobPart makes the bucket answer 503 to every upload of the part with the number; 0 lifts it.
func (s *Server) RefuseBlobPart(part uint32) {
	s.blob.mu.Lock()
	defer s.blob.mu.Unlock()
	s.blob.refusedPart = part
}

func (e *blobEdge) isRefused(part uint32) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return part != 0 && part == e.refusedPart
}

// GatherBlobPuts holds the next uploads until n of them wait together, or a second has passed, and then lets them all
// go on, so that uploads a computer runs at once reach the bucket at once.
func (s *Server) GatherBlobPuts(n int) {
	s.blob.mu.Lock()
	defer s.blob.mu.Unlock()
	s.blob.gather = &putGather{want: n, arrived: 0, open: make(chan struct{})}
}

// GetMostBlobPutsAtOnce returns the most uploads the bucket was receiving at one time.
func (s *Server) GetMostBlobPutsAtOnce() int {
	s.blob.mu.Lock()
	defer s.blob.mu.Unlock()
	return s.blob.mostPuts
}

func (e *blobEdge) enterPut() {
	e.mu.Lock()
	e.putsRunning++
	e.mostPuts = max(e.mostPuts, e.putsRunning)
	gather := e.gather
	if gather != nil {
		gather.arrived++
		if gather.arrived >= gather.want {
			e.openGather(gather)
		}
	}
	e.mu.Unlock()
	if gather == nil {
		return
	}
	select {
	case <-gather.open:
	case <-time.After(time.Second):
		e.mu.Lock()
		e.openGather(gather)
		e.mu.Unlock()
	}
}

func (e *blobEdge) openGather(gather *putGather) {
	if e.gather == gather {
		close(gather.open)
		e.gather = nil
	}
}

func (e *blobEdge) leavePut() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.putsRunning--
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
	if s.blob.isCorrupted && len(body) > 0 {
		body[0] ^= 0xff
	}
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
	isStopped := false
	delivered := body
	if s.blob.hasDownLimit {
		if s.blob.downLimit < int64(len(body)) {
			delivered = body[:max(s.blob.downLimit, 0)]
		}
		s.blob.downLimit -= int64(len(body))
		isStopped = s.blob.downLimit <= 0
		s.blob.hasDownLimit = !isStopped
	}
	s.blob.mu.Unlock()
	if isStopped {
		s.SetDown(true)
	}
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

// AnswerBlobPuts makes the bucket answer the next uploads with the statuses in turn, each with an S3 error document;
// a status of 0 lets that upload through.
func (s *Server) AnswerBlobPuts(statuses ...int) {
	s.blob.mu.Lock()
	defer s.blob.mu.Unlock()
	s.blob.putStatuses = append(s.blob.putStatuses, statuses...)
}

func (e *blobEdge) takePutStatus() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.putStatuses) == 0 {
		return 0
	}
	status := e.putStatuses[0]
	e.putStatuses = e.putStatuses[1:]
	return status
}
