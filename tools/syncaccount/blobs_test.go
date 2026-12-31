package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type errReadCloser struct{ err error }

func (e errReadCloser) Read([]byte) (int, error) { return 0, e.err }
func (e errReadCloser) Close() error             { return nil }

type errWriter struct{ err error }

func (w errWriter) Write([]byte) (int, error) { return 0, w.err }

func TestBucketSign_ComputesAWSV4Signature(t *testing.T) {
	t.Parallel()
	b := bucket{
		endpoint: "http://example.test:9000",
		name:     "numen-sync",
		region:   "us-east-1",
		access:   "AKIAEXAMPLE",
		secret:   "SECRETEXAMPLE",
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://example.test:9000/numen-sync?list-type=2&max-keys=1000", nil)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 26, 12, 34, 56, 0, time.UTC)
	b.sign(req, now)

	const wantDate = "20261126T123456Z"
	if got := req.Header.Get("X-Amz-Date"); got != wantDate {
		t.Errorf("X-Amz-Date = %q, want %q", got, wantDate)
	}
	if got := req.Header.Get("X-Amz-Content-Sha256"); got != emptyBodyHash {
		t.Errorf("X-Amz-Content-Sha256 = %q, want %q", got, emptyBodyHash)
	}

	hmacSum := func(key []byte, msg string) []byte {
		m := hmac.New(sha256.New, key)
		m.Write([]byte(msg))
		return m.Sum(nil)
	}
	canonical := strings.Join([]string{
		"GET", "/numen-sync", "list-type=2&max-keys=1000",
		"host:example.test:9000\nx-amz-content-sha256:" + emptyBodyHash + "\nx-amz-date:" + wantDate + "\n",
		signedHeaders, emptyBodyHash,
	}, "\n")
	hash := sha256.Sum256([]byte(canonical))
	scope := "20261126/us-east-1/s3/aws4_request"
	toSign := strings.Join([]string{signatureLabel, wantDate, scope, hex.EncodeToString(hash[:])}, "\n")
	k := hmacSum([]byte("AWS4SECRETEXAMPLE"), "20261126")
	k = hmacSum(k, "us-east-1")
	k = hmacSum(k, "s3")
	k = hmacSum(k, "aws4_request")
	wantSig := hex.EncodeToString(hmacSum(k, toSign))
	wantAuth := signatureLabel + " Credential=AKIAEXAMPLE/" + scope + ", SignedHeaders=" + signedHeaders + ", Signature=" + wantSig
	if got := req.Header.Get("Authorization"); got != wantAuth {
		t.Errorf("Authorization = %q, want %q", got, wantAuth)
	}
}

func TestBucketFindText_PaginatesFiltersAndReportsErrors(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var listMode string
	var getMode string
	var sawToken bool
	var sawHeaders bool
	var listed int

	served := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		curListMode := listMode
		curGetMode := getMode
		if r.Header.Get("Authorization") != "" && r.Header.Get("X-Amz-Date") != "" && r.Header.Get("X-Amz-Content-Sha256") == emptyBodyHash {
			sawHeaders = true
		}
		mu.Unlock()
		if r.URL.Query().Get("list-type") == "2" {
			if r.URL.Path != "/numen-sync" {
				t.Errorf("list path = %q, want /numen-sync", r.URL.Path)
			}
			if r.URL.Query().Get("max-keys") != "1000" {
				t.Errorf("max-keys = %q, want 1000", r.URL.Query().Get("max-keys"))
			}
			token := r.URL.Query().Get("continuation-token")
			mu.Lock()
			listed++
			isRepeated := listed > 2
			mu.Unlock()
			if isRepeated {
				t.Errorf("unexpected third page request with token %q", token)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if token == "page2" {
				mu.Lock()
				sawToken = true
				mu.Unlock()
				switch curListMode {
				case "page2-err":
					w.WriteHeader(http.StatusInternalServerError)
					return
				case "page2-badxml":
					writeText(t, w, `<ListBucketResult><Broken`)
					return
				default:
					writeText(t, w, `<ListBucketResult><IsTruncated>false</IsTruncated><Contents><Key>second</Key><LastModified>2026-11-26T12:00:00Z</LastModified></Contents></ListBucketResult>`)
					return
				}
			}
			writeText(t, w,
				`<ListBucketResult><IsTruncated>true</IsTruncated><NextContinuationToken>page2</NextContinuationToken>`+
					`<Contents><Key>old</Key><LastModified>2020-01-01T00:00:00Z</LastModified></Contents>`+
					`<Contents><Key>first</Key><LastModified>2026-11-26T11:00:00Z</LastModified></Contents></ListBucketResult>`)
			return
		}
		if r.URL.Path == "/numen-sync/second" && curGetMode == "err" {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		if r.URL.Path == "/numen-sync/first" && curGetMode == "match" {
			writeText(t, w, "contains secret needle")
			return
		}
		if r.URL.Path != "/numen-sync/first" && r.URL.Path != "/numen-sync/second" {
			t.Errorf("unexpected get path %q", r.URL.Path)
		}
		writeText(t, w, "opaque ciphertext")
	}))
	defer served.Close()

	b := bucket{endpoint: served.URL, name: "numen-sync", region: "us-east-1", access: "a", secret: "s", client: served.Client()}
	since := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)

	find := func(after time.Time) (int, error) {
		mu.Lock()
		listed = 0
		mu.Unlock()
		return b.findText(t.Context(), []byte("needle"), after)
	}
	read, err := find(since)
	if err != nil || read != 2 {
		t.Fatalf("paginated findText = (%d, %v), want (2, nil)", read, err)
	}
	mu.Lock()
	gotToken, gotHeaders := sawToken, sawHeaders
	mu.Unlock()
	if !gotToken || !gotHeaders {
		t.Errorf("sawToken=%v sawHeaders=%v, want both true", gotToken, gotHeaders)
	}

	mu.Lock()
	getMode = "match"
	mu.Unlock()
	read, err = find(since)
	if err == nil || read != 1 {
		t.Errorf("match findText = (%d, %v), want (1, non-nil)", read, err)
	}

	mu.Lock()
	getMode = "err"
	mu.Unlock()
	read, err = find(since)
	if err == nil || read != 1 || !strings.Contains(err.Error(), "502") {
		t.Errorf("get error findText = (%d, %v), want (1, 502 error)", read, err)
	}
	mu.Lock()
	getMode = ""
	listMode = "page2-err"
	mu.Unlock()
	read, err = find(since)
	if err == nil || read != 1 || !strings.Contains(err.Error(), "500") {
		t.Errorf("page2 list error findText = (%d, %v), want (1, 500 error)", read, err)
	}

	mu.Lock()
	listMode = "page2-badxml"
	mu.Unlock()
	read, err = find(since)
	var xmlErr *xml.SyntaxError
	if !errors.As(err, &xmlErr) || read != 1 {
		t.Errorf("page2 bad xml findText = (%d, %v), want (1, *xml.SyntaxError)", read, err)
	}
	mu.Lock()
	listMode = ""
	mu.Unlock()

	read, err = find(time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC))
	if err == nil || read != 0 {
		t.Errorf("empty since findText = (%d, %v), want (0, non-nil)", read, err)
	}
}

func TestBucketReadCountsObjectsBeforeAnErrorOnTheSamePage(t *testing.T) {
	t.Parallel()
	failure := errors.New("second object unavailable")
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/bucket/second" {
			return nil, failure
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("opaque"))}, nil
	})}
	b := bucket{endpoint: "https://storage.test", name: "bucket", client: client}
	page := []object{{Key: "first"}, {Key: "second"}}
	read, err := b.findTextInPage(t.Context(), page, []byte("needle"), time.Time{})
	if read != 1 || !errors.Is(err, failure) {
		t.Errorf("read = (%d, %v), want one object and the second object's error", read, err)
	}
}

type emptyBytes struct{}

func (emptyBytes) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

func TestBucketFetchReadsAtMostSixtyFourMiB(t *testing.T) {
	const limit = 64 * 1024 * 1024
	client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		body := io.LimitReader(emptyBytes{}, limit+1)
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(body)}, nil
	})}
	b := bucket{endpoint: "https://storage.test", name: "bucket", client: client}
	body, err := b.get(t.Context(), "large")
	if err != nil || len(body) != limit {
		t.Errorf("read = (%d, %v), want 64 MiB", len(body), err)
	}
}

func TestBucketFetch_HandlesURLContextTransportAndReadErrors(t *testing.T) {
	t.Parallel()

	badURL := bucket{endpoint: "://invalid", name: "n", client: http.DefaultClient}
	if _, err := badURL.fetch(t.Context(), "/n", nil); err == nil {
		t.Error("fetch with invalid URL succeeded, want error")
	}

	valid := bucket{endpoint: "http://127.0.0.1:1", name: "n", client: http.DefaultClient}
	var nilCtx context.Context
	if _, err := valid.fetch(nilCtx, "/n", nil); err == nil {
		t.Error("fetch with nil context succeeded, want error")
	}

	doErr := errors.New("dial failed")
	failDo := bucket{
		endpoint: "http://example.test",
		name:     "n",
		client:   &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) { return nil, doErr })},
	}
	if _, err := failDo.fetch(t.Context(), "/n", nil); !errors.Is(err, doErr) {
		t.Errorf("fetch transport error = %v, want %v", err, doErr)
	}

	readErr := errors.New("body read failed")
	failRead := bucket{
		endpoint: "http://example.test",
		name:     "n",
		client: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusOK, Body: errReadCloser{err: readErr}}, nil
		})},
	}
	if _, err := failRead.fetch(t.Context(), "/n", nil); !errors.Is(err, readErr) {
		t.Errorf("fetch read error = %v, want %v", err, readErr)
	}
}

func TestRunFindText_ValidatesFlagsSinceBoundaryAndOutput(t *testing.T) {
	t.Parallel()
	served := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("list-type") == "2" {
			writeText(t, w, `<ListBucketResult><IsTruncated>false</IsTruncated>`+
				`<Contents><Key>before-sec</Key><LastModified>1969-12-31T23:59:59Z</LastModified></Contents>`+
				`<Contents><Key>before-ns</Key><LastModified>1969-12-31T23:59:59.999999999Z</LastModified></Contents>`+
				`<Contents><Key>at-epoch</Key><LastModified>1970-01-01T00:00:00Z</LastModified></Contents>`+
				`</ListBucketResult>`)
			return
		}
		if r.URL.Path == "/numen-sync/at-epoch" {
			writeText(t, w, "clean payload")
			return
		}
		writeText(t, w, "forbidden-token")
	}))
	defer served.Close()

	var out bytes.Buffer
	if err := runFindText(t.Context(), []string{"-unknown"}, &out); err == nil || !strings.Contains(err.Error(), "-unknown") {
		t.Errorf("runFindText -unknown = %v, want -unknown error", err)
	}
	if err := runFindText(t.Context(), []string{"-text", "x"}, &out); err == nil || !strings.Contains(err.Error(), "needs -bucket and -text") {
		t.Errorf("runFindText missing -bucket = %v, want missing flags error", err)
	}
	if err := runFindText(t.Context(), []string{"-bucket", served.URL}, &out); err == nil || !strings.Contains(err.Error(), "needs -bucket and -text") {
		t.Errorf("runFindText missing -text = %v, want missing flags error", err)
	}

	if err := runFindText(t.Context(), []string{"-bucket", served.URL + "/", "-text", "forbidden-token"}, &out); err != nil {
		t.Fatalf("runFindText ok = %v, want nil", err)
	}
	if got, want := out.String(), "1 objects read, the text is in none\n"; got != want {
		t.Errorf("runFindText output = %q, want %q", got, want)
	}

	if err := runFindText(t.Context(), []string{"-bucket", served.URL, "-text", "clean"}, &out); err == nil || !strings.Contains(err.Error(), "at-epoch") {
		t.Errorf("runFindText matching text = %v, want error naming at-epoch", err)
	}

	writeErr := errors.New("broken stdout")
	if err := runFindText(t.Context(), []string{"-bucket", served.URL, "-text", "forbidden-token"}, errWriter{err: writeErr}); !errors.Is(err, writeErr) {
		t.Errorf("runFindText failing writer = %v, want %v", err, writeErr)
	}
}
