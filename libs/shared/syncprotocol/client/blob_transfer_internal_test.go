package client

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
)

type countingZeroReader struct {
	remaining int64
	readTotal int64
}

func (r *countingZeroReader) Read(p []byte) (int, error) {
	if r.remaining <= 0 {
		return 0, io.EOF
	}
	n := int(min(int64(len(p)), r.remaining))
	clear(p[:n])
	r.remaining -= int64(n)
	r.readTotal += int64(n)
	return n, nil
}

func (r *countingZeroReader) Close() error { return nil }

func newStubClient(fn func(*http.Request) (*http.Response, error)) *http.Client {
	return &http.Client{Transport: roundTripFunc(fn)}
}

func TestUploadBlobErrors(t *testing.T) {
	t.Parallel()

	// Invalid URL wraps *url.Error.
	var urlErr *url.Error
	if err := PutBlob(t.Context(), http.DefaultClient, "://bad", []byte("x")); !errors.As(err, &urlErr) {
		t.Errorf("invalid url: err = %v, want wrapped *url.Error", err)
	}

	// Transport error is wrapped.
	boom := errors.New("transport failed")
	if err := PutBlob(t.Context(), newStubClient(func(*http.Request) (*http.Response, error) {
		return nil, boom
	}), "https://storage.example.org/blob", []byte("x")); !errors.Is(err, boom) {
		t.Errorf("transport err: err = %v, want wrapped %v", err, boom)
	}

	// Body close error is joined.
	closeErr := errors.New("body close failed")
	if err := PutBlob(t.Context(), newStubClient(func(*http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Body:       stubReadCloser{closeFn: func() error { return closeErr }},
		}, nil
	}), "https://storage.example.org/blob", []byte("x")); !errors.Is(err, closeErr) {
		t.Errorf("close err: err = %v, want wrapped %v", err, closeErr)
	}
}

func TestGetBlobPart_PrepareReadAndSizeLimitBoundaries(t *testing.T) {
	t.Parallel()

	client := newStubClient(func(*http.Request) (*http.Response, error) {
		t.Error("an invalid range reached storage")
		return nil, errors.New("unexpected request")
	})
	for _, one := range []struct{ from, size int64 }{{-1, 1}, {0, 0}, {0, -1}, {0, syncprotocol.MaxBlobSize + 1}} {
		if _, err := GetBlobPart(t.Context(), client, "https://storage.example.org/blob", one.from, one.size); !errors.Is(err, ErrPartRange) {
			t.Errorf("from %d, size %d: %v, want ErrPartRange", one.from, one.size, err)
		}
	}

	// Invalid URL wraps *url.Error.
	var urlErr *url.Error
	if _, err := GetBlobPart(t.Context(), http.DefaultClient, "://bad", 0, 1); !errors.As(err, &urlErr) {
		t.Errorf("invalid url: err = %v, want wrapped *url.Error", err)
	}

	// Body read error is wrapped.
	readErr := errors.New("body read failed")
	if _, err := GetBlobPart(t.Context(), newStubClient(func(*http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Body: stubReadCloser{
				readFn: func([]byte) (int, error) { return 0, readErr },
			},
		}, nil
	}), "https://storage.example.org/blob", 0, 1); !errors.Is(err, readErr) {
		t.Errorf("body read err: err = %v, want wrapped %v", err, readErr)
	}

	// Exact MaxBlobSize succeeds and returns all bytes.
	exactReader := &countingZeroReader{remaining: syncprotocol.MaxBlobSize}
	got, err := GetBlobPart(t.Context(), newStubClient(func(*http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Body:       exactReader,
		}, nil
	}), "https://storage.example.org/blob", 0, syncprotocol.MaxBlobSize)
	if err != nil || len(got) != syncprotocol.MaxBlobSize {
		t.Errorf("exact MaxBlobSize: len=%d err=%v, want %d and nil", len(got), err, syncprotocol.MaxBlobSize)
	}

	// A body over the size fails, and at most size+1 bytes of it are read.
	overReader := &countingZeroReader{remaining: syncprotocol.MaxBlobSize + 10}
	if _, err := GetBlobPart(t.Context(), newStubClient(func(*http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Body:       overReader,
		}, nil
	}), "https://storage.example.org/blob", 0, syncprotocol.MaxBlobSize); err == nil {
		t.Error("over MaxBlobSize: err = nil, want error")
	}
	if overReader.readTotal != syncprotocol.MaxBlobSize+1 {
		t.Errorf("over MaxBlobSize read %d bytes, want %d", overReader.readTotal, syncprotocol.MaxBlobSize+1)
	}
}

func TestCheckTransferStatus_Boundaries(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		code    int
		wantErr bool
	}{
		{199, true},
		{200, false},
		{299, false},
		{300, true},
	} {
		err := checkTransferStatus("upload a blob", &http.Response{StatusCode: tc.code, Status: http.StatusText(tc.code)})
		if (err != nil) != tc.wantErr {
			t.Errorf("status %d: err = %v, wantErr = %v", tc.code, err, tc.wantErr)
		}
	}
}

func TestUploadPartErrorsAndStatus(t *testing.T) {
	t.Parallel()

	// Invalid URL wraps *url.Error.
	var urlErr *url.Error
	if err := PutPart(t.Context(), http.DefaultClient, "://bad", []byte("x")); !errors.As(err, &urlErr) {
		t.Errorf("invalid url: err = %v, want wrapped *url.Error", err)
	}

	// Transport error is wrapped.
	boom := errors.New("part transport failed")
	if err := PutPart(t.Context(), newStubClient(func(*http.Request) (*http.Response, error) {
		return nil, boom
	}), "https://storage.example.org/part", []byte("x")); !errors.Is(err, boom) {
		t.Errorf("transport err: err = %v, want wrapped %v", err, boom)
	}

	if err := PutPart(t.Context(), newStubClient(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusMultipleChoices, Status: "300 Multiple Choices", Body: http.NoBody}, nil
	}), "https://storage.example.org/part", []byte("x")); err == nil {
		t.Error("status 300: err = nil, want error")
	}
}

func TestGetBlobRange_PrepareHeaderTransportAndTakeRangeBody(t *testing.T) {
	t.Parallel()

	// Invalid URL wraps *url.Error.
	var urlErr *url.Error
	if _, err := GetBlobRange(t.Context(), http.DefaultClient, "://bad", 0); !errors.As(err, &urlErr) {
		t.Errorf("invalid url: err = %v, want wrapped *url.Error", err)
	}

	// Transport error is wrapped and Range header is set.
	boom := errors.New("range transport failed")
	var gotRange string
	if _, err := GetBlobRange(t.Context(), newStubClient(func(r *http.Request) (*http.Response, error) {
		gotRange = r.Header.Get("Range")
		return nil, boom
	}), "https://storage.example.org/blob", 123); !errors.Is(err, boom) {
		t.Errorf("transport err: err = %v, want wrapped %v", err, boom)
	}
	if gotRange != "bytes=123-" {
		t.Errorf("Range header = %q, want %q", gotRange, "bytes=123-")
	}

	// 206 Partial Content with non-zero from succeeds.
	body, err := takeRangeBody(&http.Response{StatusCode: http.StatusPartialContent, Body: http.NoBody}, 50)
	if err != nil || body == nil {
		t.Errorf("206 from=50: body=%v err=%v, want non-nil and nil", body, err)
	}

	// 200 OK with from=0 succeeds, with from=50 fails.
	body, err = takeRangeBody(&http.Response{StatusCode: http.StatusOK, Body: http.NoBody}, 0)
	if err != nil || body == nil {
		t.Errorf("200 from=0: body=%v err=%v, want non-nil and nil", body, err)
	}
	if _, err := takeRangeBody(&http.Response{StatusCode: http.StatusOK, Status: "200 OK", Body: http.NoBody}, 50); err == nil {
		t.Error("200 from=50: err = nil, want error")
	}

	// Non-OK status wraps close error when body.Close fails, and still fails when body.Close succeeds.
	closeErr := errors.New("range close failed")
	if _, err := takeRangeBody(&http.Response{
		StatusCode: http.StatusInternalServerError,
		Status:     "500 Internal Server Error",
		Body:       stubReadCloser{closeFn: func() error { return closeErr }},
	}, 0); !errors.Is(err, closeErr) || !errors.As(err, new(StorageError)) {
		t.Errorf("500 with closeErr: err = %v, want both StorageError and %v", err, closeErr)
	}
	if _, err := takeRangeBody(&http.Response{
		StatusCode: http.StatusInternalServerError,
		Status:     "500 Internal Server Error",
		Body:       http.NoBody,
	}, 0); err == nil {
		t.Error("500 with nil closeErr: err = nil, want error")
	}
}

func TestStorageErrorReadsOnlyTheFirstSixtyFourKiB(t *testing.T) {
	t.Parallel()
	empty := describeTransferError("download", &http.Response{StatusCode: http.StatusServiceUnavailable})
	if empty.Status != http.StatusServiceUnavailable || empty.Operation != "download" {
		t.Errorf("missing body: got %v, want the operation and status", empty)
	}
	const document = "<Error><Code>Busy</Code></Error>"
	for _, size := range []int{64 << 10, (64 << 10) + 1} {
		body := strings.Repeat(" ", size-len(document)) + document
		response := &http.Response{StatusCode: http.StatusServiceUnavailable, Body: io.NopCloser(strings.NewReader(body))}
		failure := describeTransferError("download", response)
		if failure.Status != http.StatusServiceUnavailable || (failure.Code == "Busy") != (size == 64<<10) {
			t.Errorf("%d bytes: got %v, want status 503 and a code only for a complete document", size, failure)
		}
	}
}
