package provision

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type steppedChunk struct {
	data    []byte
	advance time.Duration
	err     error
}

type steppedReader struct {
	clock  *testsupport.ManualClock
	chunks []steppedChunk
	index  int
}

func (r *steppedReader) Read(p []byte) (int, error) {
	if r.index >= len(r.chunks) {
		return 0, io.EOF
	}
	c := r.chunks[r.index]
	r.index++
	if c.advance != 0 {
		r.clock.Advance(c.advance)
	}
	n := copy(p, c.data)
	return n, c.err
}

type failingWriter struct {
	err error
}

func (w failingWriter) Write(_ []byte) (int, error) { return 0, w.err }

type nonEmptyWriter struct {
	buf      bytes.Buffer
	sawEmpty bool
}

func (w *nonEmptyWriter) Write(p []byte) (int, error) {
	if len(p) == 0 {
		w.sawEmpty = true
	}
	return w.buf.Write(p)
}

func makeHTTPSRequest(t *testing.T, raw string) *http.Request {
	t.Helper()
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return &http.Request{URL: parsed}
}

func TestNewClientCheckRedirect(t *testing.T) {
	client := newClient()
	if client == nil {
		t.Fatal("newClient returned nil")
	}

	t.Run("rejects non-https redirect and names previous hop", func(t *testing.T) {
		via := []*http.Request{
			makeHTTPSRequest(t, "https://first.example/a"),
			makeHTTPSRequest(t, "https://second.example/b"),
		}
		err := client.CheckRedirect(makeHTTPSRequest(t, "http://plain.example/c"), via)
		if err == nil {
			t.Fatal("expected error for http redirect")
		}
		if !strings.Contains(err.Error(), "https://second.example/b") {
			t.Fatalf("error %q does not name previous hop", err.Error())
		}
	})

	t.Run("allows nine redirects and rejects ten", func(t *testing.T) {
		via := make([]*http.Request, 0, 10)
		for range 9 {
			via = append(via, makeHTTPSRequest(t, "https://hop.example/start"))
		}
		if err := client.CheckRedirect(makeHTTPSRequest(t, "https://hop.example/next"), via); err != nil {
			t.Fatalf("expected 9 redirects to be allowed, got %v", err)
		}

		via = append(via, makeHTTPSRequest(t, "https://hop.example/tenth"))
		err := client.CheckRedirect(makeHTTPSRequest(t, "https://hop.example/eleventh"), via)
		if err == nil {
			t.Fatal("expected error at 10 redirects")
		}
		if !strings.Contains(err.Error(), "https://hop.example/start") {
			t.Fatalf("error %q does not name initial URL", err.Error())
		}
	})
}

func TestClaimPartial(t *testing.T) {
	t.Run("returns error when folder does not exist", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "missing")
		if _, err := claimPartial(missing); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("got %v, want os.ErrNotExist", err)
		}
	})

	t.Run("keeps non-temp files, claims first temp file, and removes extras", func(t *testing.T) {
		dir := t.TempDir()
		keepPath := filepath.Join(dir, "!keep.txt")
		firstTmp := filepath.Join(dir, tempPrefix+"aaa")
		secondTmp := filepath.Join(dir, tempPrefix+"bbb")
		for _, p := range []string{keepPath, firstTmp, secondTmp} {
			if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
		}

		got, err := claimPartial(dir)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != firstTmp {
			t.Fatalf("got %s, want %s", got, firstTmp)
		}
		if _, err := os.Stat(keepPath); err != nil {
			t.Fatalf("non-temp file was removed: %v", err)
		}
		if _, err := os.Stat(secondTmp); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("extra temp file still exists: %v", err)
		}
	})

	t.Run("returns error when removing extra temp entry fails", func(t *testing.T) {
		dir := t.TempDir()
		firstTmp := filepath.Join(dir, tempPrefix+"aaa")
		if err := os.WriteFile(firstTmp, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		nonEmptyDir := filepath.Join(dir, tempPrefix+"bbb")
		if err := os.Mkdir(nonEmptyDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(nonEmptyDir, "child"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}

		if _, err := claimPartial(dir); err == nil {
			t.Fatal("expected error removing non-empty directory")
		}
	})
}

func TestTransferFetchAndAppendEdgeCases(t *testing.T) {
	t.Run("fetch returns error when destination directory does not exist", func(t *testing.T) {
		tr := transfer{
			dest:  filepath.Join(t.TempDir(), "missing", "file.bin"),
			clock: testsupport.NewClockAt(time.Date(2026, 3, 2, 12, 0, 0, 0, time.UTC)),
		}
		if err := tr.fetch(t.Context()); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("got %v, want os.ErrNotExist", err)
		}
	})

	t.Run("append handles 416 when partial file already holds complete bytes", func(t *testing.T) {
		data := []byte("complete-payload")
		server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
		}))
		defer server.Close()

		dir := t.TempDir()
		part := filepath.Join(dir, tempPrefix+"done")
		if err := os.WriteFile(part, data, 0o644); err != nil {
			t.Fatal(err)
		}

		var gotDigest string
		var gotCount, gotTotal int64
		tr := transfer{
			client:         server.Client(),
			address:        server.URL + "/file.bin",
			dest:           filepath.Join(dir, "file.bin"),
			sum:            sumOf(data),
			clock:          testsupport.NewClockAt(time.Date(2026, 3, 2, 12, 0, 0, 0, time.UTC)),
			handleDigest:   func(s string) { gotDigest = s },
			handleProgress: func(c, tot int64) { gotCount, gotTotal = c, tot },
		}
		if err := tr.append(t.Context(), part); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if gotDigest != sumOf(data) {
			t.Fatalf("digest = %s, want %s", gotDigest, sumOf(data))
		}
		if gotCount != int64(len(data)) || gotTotal != int64(len(data)) {
			t.Fatalf("progress = (%d, %d), want (%d, %d)", gotCount, gotTotal, len(data), len(data))
		}
	})

	t.Run("append rejects 416 on checksum mismatch and on zero offset", func(t *testing.T) {
		server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
		}))
		defer server.Close()

		dir := t.TempDir()
		part := filepath.Join(dir, tempPrefix+"bad")
		if err := os.WriteFile(part, []byte("wrong-bytes"), 0o644); err != nil {
			t.Fatal(err)
		}

		tr := transfer{
			client:  server.Client(),
			address: server.URL + "/file.bin",
			dest:    filepath.Join(dir, "file.bin"),
			sum:     sumOf([]byte("expected-bytes")),
			clock:   testsupport.NewClockAt(time.Date(2026, 3, 2, 12, 0, 0, 0, time.UTC)),
		}
		if err := tr.append(t.Context(), part); !errors.Is(err, ErrChecksum) {
			t.Fatalf("got %v, want ErrChecksum", err)
		}

		emptyPart := filepath.Join(dir, tempPrefix+"empty")
		err := tr.append(t.Context(), emptyPart)
		statusErr, ok := errors.AsType[*statusError](err)
		if !ok || statusErr == nil || statusErr.code != http.StatusRequestedRangeNotSatisfiable {
			t.Fatalf("got %v, want *statusError(416)", err)
		}
	})

	t.Run("append rejects 206 when offset is zero", func(t *testing.T) {
		server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusPartialContent)
		}))
		defer server.Close()

		dir := t.TempDir()
		tr := transfer{
			client:  server.Client(),
			address: server.URL + "/file.bin",
			dest:    filepath.Join(dir, "file.bin"),
			sum:     sumOf([]byte("data")),
			clock:   testsupport.NewClockAt(time.Date(2026, 3, 2, 12, 0, 0, 0, time.UTC)),
		}
		err := tr.append(t.Context(), filepath.Join(dir, tempPrefix+"new"))
		statusErr, ok := errors.AsType[*statusError](err)
		if !ok || statusErr == nil || statusErr.code != http.StatusPartialContent {
			t.Fatalf("got %v, want *statusError(206)", err)
		}
	})

	t.Run("append resets offset and hasher when server replies 200 to ranged request", func(t *testing.T) {
		data := []byte("fresh-full-content")
		server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
			if _, err := w.Write(data); err != nil {
				t.Error(err)
			}
		}))
		defer server.Close()

		dir := t.TempDir()
		part := filepath.Join(dir, tempPrefix+"stale")
		if err := os.WriteFile(part, []byte("old-stale-bytes-that-must-be-truncated"), 0o644); err != nil {
			t.Fatal(err)
		}

		tr := transfer{
			client:  server.Client(),
			address: server.URL + "/file.bin",
			dest:    filepath.Join(dir, "file.bin"),
			sum:     sumOf(data),
			clock:   testsupport.NewClockAt(time.Date(2026, 3, 2, 12, 0, 0, 0, time.UTC)),
		}
		if err := tr.append(t.Context(), part); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		got, err := os.ReadFile(part)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, data) {
			t.Fatalf("got %q, want %q", got, data)
		}
	})

	t.Run("append reports combined total on 206 resume and handles unknown content length", func(t *testing.T) {
		clock := testsupport.NewClockAt(time.Date(2026, 3, 2, 12, 0, 0, 0, time.UTC))
		prefix := []byte("0123456789")
		suffix := []byte("abcdefghij0123456789")
		full := append(append([]byte(nil), prefix...), suffix...)

		dir := t.TempDir()
		part := filepath.Join(dir, tempPrefix+"resume")
		if err := os.WriteFile(part, prefix, 0o644); err != nil {
			t.Fatal(err)
		}

		var mu sync.Mutex
		var events [][2]int64
		client := &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				if req.Header.Get("Range") != "bytes=10-" {
					t.Errorf("Range = %q, want bytes=10-", req.Header.Get("Range"))
				}
				body := io.NopCloser(&steppedReader{
					clock: clock,
					chunks: []steppedChunk{
						{data: suffix[:10], advance: progressInterval},
						{data: suffix[10:], advance: progressInterval},
					},
				})
				return &http.Response{
					StatusCode:    http.StatusPartialContent,
					Status:        "206 Partial Content",
					ContentLength: int64(len(suffix)),
					Body:          body,
				}, nil
			}),
		}

		tr := transfer{
			client:  client,
			address: "https://example.invalid/file.bin",
			dest:    filepath.Join(dir, "file.bin"),
			sum:     sumOf(full),
			clock:   clock,
			handleProgress: func(c, tot int64) {
				mu.Lock()
				events = append(events, [2]int64{c, tot})
				mu.Unlock()
			},
		}
		if err := tr.append(t.Context(), part); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(events) < 2 {
			t.Fatalf("expected at least 2 progress events, got %v", events)
		}
		if events[0] != [2]int64{20, 30} {
			t.Fatalf("first progress = %v, want [20 30]", events[0])
		}
		if events[len(events)-1] != [2]int64{30, 30} {
			t.Fatalf("final progress = %v, want [30 30]", events[len(events)-1])
		}
	})

	t.Run("append keeps negative content length as unknown when resuming", func(t *testing.T) {
		clock := testsupport.NewClockAt(time.Date(2026, 3, 2, 12, 0, 0, 0, time.UTC))
		prefix := []byte("0123456789")
		suffix := []byte("abcdefghij")
		full := append(append([]byte(nil), prefix...), suffix...)

		dir := t.TempDir()
		part := filepath.Join(dir, tempPrefix+"chunked")
		if err := os.WriteFile(part, prefix, 0o644); err != nil {
			t.Fatal(err)
		}

		var gotTotals []int64
		client := &http.Client{
			Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
				body := io.NopCloser(&steppedReader{
					clock:  clock,
					chunks: []steppedChunk{{data: suffix, advance: progressInterval}},
				})
				return &http.Response{
					StatusCode:    http.StatusPartialContent,
					Status:        "206 Partial Content",
					ContentLength: -1,
					Body:          body,
				}, nil
			}),
		}

		tr := transfer{
			client:         client,
			address:        "https://example.invalid/file.bin",
			dest:           filepath.Join(dir, "file.bin"),
			sum:            sumOf(full),
			clock:          clock,
			handleProgress: func(_, tot int64) { gotTotals = append(gotTotals, tot) },
		}
		if err := tr.append(t.Context(), part); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(gotTotals) < 2 || gotTotals[0] != -1 {
			t.Fatalf("gotTotals = %v, want first total -1", gotTotals)
		}
	})

	t.Run("append wraps client and body errors and fails on bad URL or directory part", func(t *testing.T) {
		clock := testsupport.NewClockAt(time.Date(2026, 3, 2, 12, 0, 0, 0, time.UTC))
		dir := t.TempDir()

		// Directory as partial path causes hashExisting to fail.
		partDir := filepath.Join(dir, tempPrefix+"dir")
		if err := os.Mkdir(partDir, 0o755); err != nil {
			t.Fatal(err)
		}
		trDir := transfer{address: "https://example.invalid/f", sum: "abc", clock: clock}
		if err := trDir.append(t.Context(), partDir); err == nil {
			t.Fatal("expected error hashing directory partial")
		}

		// Invalid URL causes newRequest to fail.
		trBadURL := transfer{address: "://bad-url", clock: clock}
		if err := trBadURL.append(t.Context(), filepath.Join(dir, tempPrefix+"u")); err == nil {
			t.Fatal("expected error for invalid URL")
		}

		// Client transport error is wrapped.
		sentinelDo := errors.New("dial failed")
		trDo := transfer{
			client:  &http.Client{Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) { return nil, sentinelDo })},
			address: "https://example.invalid/f",
			clock:   clock,
		}
		if err := trDo.append(t.Context(), filepath.Join(dir, tempPrefix+"d")); !errors.Is(err, sentinelDo) {
			t.Fatalf("got %v, want wrapped sentinelDo", err)
		}

		// Body read error is wrapped.
		sentinelRead := errors.New("connection reset")
		trRead := transfer{
			client: &http.Client{Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode:    http.StatusOK,
					Status:        "200 OK",
					ContentLength: 10,
					Body:          io.NopCloser(&steppedReader{clock: clock, chunks: []steppedChunk{{err: sentinelRead}}}),
				}, nil
			})},
			address: "https://example.invalid/f",
			clock:   clock,
		}
		if err := trRead.append(t.Context(), filepath.Join(dir, tempPrefix+"r")); !errors.Is(err, sentinelRead) {
			t.Fatalf("got %v, want wrapped sentinelRead", err)
		}
	})
}

func TestGetPartialHashAndStore(t *testing.T) {
	dir := t.TempDir()
	part := filepath.Join(dir, tempPrefix+"p")
	if err := os.WriteFile(part, []byte("existing"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Empty pinned sum does not resume from existing partial bytes.
	tr := transfer{clock: testsupport.NewClockAt(time.Date(2026, 3, 2, 12, 0, 0, 0, time.UTC))}
	_, offset, err := tr.getPartialHash(part)
	if err != nil || offset != 0 {
		t.Fatalf("getPartialHash with empty sum = (%d, %v), want (0, nil)", offset, err)
	}

	// Missing partial file returns offset 0 and nil error.
	n, err := hashExisting(filepath.Join(dir, "missing"), sha256.New())
	if err != nil || n != 0 {
		t.Fatalf("hashExisting(missing) = (%d, %v), want (0, nil)", n, err)
	}

	// Store fails when target is a directory.
	subDir := filepath.Join(dir, "asdir")
	if err := os.Mkdir(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := tr.store(subDir, strings.NewReader("x"), sha256.New(), 0, 1); err == nil {
		t.Fatal("expected store error on directory target")
	}

	// Store creates a non-executable regular file (0o644).
	outFile := filepath.Join(dir, "stored.bin")
	if _, err := tr.store(outFile, strings.NewReader("hello"), sha256.New(), 0, 5); err != nil {
		t.Fatalf("unexpected store error: %v", err)
	}
	info, err := os.Stat(outFile)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != windowsOS && info.Mode().Perm()&0o111 != 0 {
		t.Fatalf("stored file mode %o has execute bits", info.Mode().Perm())
	}
}

func TestCopyProgressBoundaries(t *testing.T) {
	clock := testsupport.NewClockAt(time.Date(2026, 3, 2, 12, 0, 0, 0, time.UTC))
	src := &steppedReader{
		clock: clock,
		chunks: []steppedChunk{
			{data: nil, advance: 0},
			{data: []byte("aa"), advance: 99 * time.Millisecond},
			{data: []byte("bbb"), advance: 1 * time.Millisecond},
			{data: []byte("cc"), advance: 50 * time.Millisecond},
			{data: []byte("dddd"), advance: 50 * time.Millisecond},
		},
	}
	dst := &nonEmptyWriter{}
	var reports [][2]int64
	gotCount, err := copyProgress(clock, dst, src, 10, 100, func(c, tot int64) {
		reports = append(reports, [2]int64{c, tot})
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotCount != 11 {
		t.Fatalf("byteCount = %d, want 11", gotCount)
	}
	if dst.sawEmpty {
		t.Fatal("writer received empty slice")
	}
	if dst.buf.String() != "aabbbccdddd" {
		t.Fatalf("written = %q", dst.buf.String())
	}
	wantReports := [][2]int64{{15, 100}, {21, 100}}
	if len(reports) != len(wantReports) || reports[0] != wantReports[0] || reports[1] != wantReports[1] {
		t.Fatalf("reports = %v, want %v", reports, wantReports)
	}

	// Nil callback does not panic.
	if n, err := copyProgress(clock, &bytes.Buffer{}, strings.NewReader("ok"), 0, 2, nil); err != nil || n != 2 {
		t.Fatalf("nil callback copyProgress = (%d, %v), want (2, nil)", n, err)
	}

	// Write error returns bytes written before failure and the error.
	writeErr := errors.New("disk full")
	if n, err := copyProgress(clock, failingWriter{err: writeErr}, strings.NewReader("abc"), 0, 3, nil); !errors.Is(err, writeErr) || n != 0 {
		t.Fatalf("write error = (%d, %v), want (0, writeErr)", n, err)
	}

	// Read error with partial data returns bytes written and read error.
	readErr := errors.New("stream broken")
	errSrc := &steppedReader{
		clock:  clock,
		chunks: []steppedChunk{{data: []byte("abcd"), err: readErr}},
	}
	if n, err := copyProgress(clock, &bytes.Buffer{}, errSrc, 0, 10, nil); !errors.Is(err, readErr) || n != 4 {
		t.Fatalf("read error = (%d, %v), want (4, readErr)", n, err)
	}
}

func TestIsTransient(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{name: "checksum mismatch", err: ErrChecksum, want: false},
		{name: "context canceled", err: context.Canceled, want: false},
		{name: "context deadline", err: context.DeadlineExceeded, want: false},
		{name: "http 500", err: &statusError{code: 500}, want: true},
		{name: "http 503", err: &statusError{code: 503}, want: true},
		{name: "http 499", err: &statusError{code: 499}, want: false},
		{name: "http 429", err: &statusError{code: http.StatusTooManyRequests}, want: true},
		{name: "http 404", err: &statusError{code: http.StatusNotFound}, want: false},
		{name: "generic network error", err: errors.New("temporary reset"), want: true},
		{name: "permission error", err: os.ErrPermission, want: runtime.GOOS != windowsOS},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isTransient(tc.err); got != tc.want {
				t.Fatalf("isTransient(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}

func TestFileProvisionerFetchFallbackAndUnknownLengthProgress(t *testing.T) {
	t.Run("falls back to req.SizeBytes when response ContentLength is unknown", func(t *testing.T) {
		clock := testsupport.NewClockAt(time.Date(2026, 3, 2, 12, 0, 0, 0, time.UTC))
		data := []byte("0123456789")
		p := newTestProvisioner(t, false)
		p.cfg.Clock = clock
		p.cfg.Client = &http.Client{
			Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
				body := io.NopCloser(&steppedReader{
					clock: clock,
					chunks: []steppedChunk{
						{data: data[:5], advance: progressInterval},
						{data: data[5:], advance: progressInterval},
					},
				})
				return &http.Response{
					StatusCode:    http.StatusOK,
					Status:        "200 OK",
					ContentLength: -1,
					Body:          body,
				}, nil
			}),
		}

		req := manifest.DependencyRequirement{
			ID:             "sized",
			Kind:           manifest.DependencyKindModel,
			Version:        "1",
			SourceURL:      "https://example.invalid/sized.bin",
			ChecksumSHA256: sumOf(data),
			SizeBytes:      20,
		}
		var mu sync.Mutex
		var seen []plugin.DependencyStatus
		if _, err := p.Provision(t.Context(), req, func(st plugin.DependencyStatus) {
			mu.Lock()
			seen = append(seen, st)
			mu.Unlock()
		}); err != nil {
			t.Fatal(err)
		}

		foundFallback := false
		for _, st := range seen {
			if st.BytesDownloaded == 5 && st.BytesTotal == 20 && st.ProgressPercent == 25 {
				foundFallback = true
			}
		}
		if !foundFallback {
			t.Fatalf("expected progress with fallback SizeBytes=20 and 25%%, got %+v", seen)
		}
	})

	t.Run("stops trying mirror URLs when context is canceled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		var calls atomic.Int32
		p := newTestProvisioner(t, false)
		p.cfg.Client = &http.Client{
			Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
				calls.Add(1)
				cancel()
				return nil, context.Canceled
			}),
		}

		req := manifest.DependencyRequirement{
			ID:             "mirror",
			Kind:           manifest.DependencyKindModel,
			Version:        "1",
			SourceURLs:     []string{"https://mirror1.invalid/a.bin", "https://mirror2.invalid/a.bin"},
			ChecksumSHA256: sumOf([]byte("x")),
		}
		if _, err := p.Provision(ctx, req, nil); !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v, want context.Canceled", err)
		}
		if calls.Load() != 1 {
			t.Fatalf("tried %d mirrors after cancellation, want 1", calls.Load())
		}
	})
}

func TestGetPercentOfAnUnknownTotalIsZero(t *testing.T) {
	if got := getPercent(50, 0); got != 0 {
		t.Fatalf("getPercent(50, 0) = %v, want 0", got)
	}
	if got := getPercent(50, -10); got != 0 {
		t.Fatalf("getPercent(50, -10) = %v, want 0", got)
	}
	if got := getPercent(1, 4); got != 25 {
		t.Fatalf("getPercent(1, 4) = %v, want 25", got)
	}
}
