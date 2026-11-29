package licensing

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

type stubHTTPDoer struct {
	do func(req *http.Request) (*http.Response, error)
}

func (s stubHTTPDoer) Do(req *http.Request) (*http.Response, error) {
	return s.do(req)
}

type failingReadCloser struct {
	readErr  error
	closeErr error
}

func (f failingReadCloser) Read(_ []byte) (int, error) {
	if f.readErr != nil {
		return 0, f.readErr
	}
	return 0, io.EOF
}

func (f failingReadCloser) Close() error {
	return f.closeErr
}

func TestGetDefaultHTTPClientSetsTimeout(t *testing.T) {
	t.Parallel()
	doer := getDefaultHTTPClient()
	client, ok := doer.(*http.Client)
	if !ok {
		t.Fatalf("getDefaultHTTPClient() = %T, want *http.Client", doer)
	}
	if client.Timeout != 10*time.Second {
		t.Fatalf("client.Timeout = %v, want 10s", client.Timeout)
	}
}

func TestSendJSONSetsHeadersAndLimitsResponseBody(t *testing.T) {
	t.Parallel()
	oversized := bytes.Repeat([]byte("a"), (1<<20)+10)
	var gotContentType, gotAccept, gotAPIKey, gotEmptyHeader string
	var hasEmptyHeader bool

	client := stubHTTPDoer{
		do: func(req *http.Request) (*http.Response, error) {
			gotContentType = req.Header.Get("Content-Type")
			gotAccept = req.Header.Get("Accept")
			gotAPIKey = req.Header.Get("X-Api-Key")
			_, hasEmptyHeader = req.Header["X-Empty"]
			gotEmptyHeader = req.Header.Get("X-Empty")
			return &http.Response{
				StatusCode: http.StatusCreated,
				Body:       io.NopCloser(bytes.NewReader(oversized)),
			}, nil
		},
	}

	code, raw, err := sendJSON(
		t.Context(),
		client,
		"https://example.com/v1/test",
		map[string]string{"X-Api-Key": "secret", "X-Empty": ""},
		map[string]string{"k": "v"},
	)
	if err != nil {
		t.Fatalf("sendJSON() error = %v", err)
	}
	if code != http.StatusCreated {
		t.Fatalf("sendJSON() code = %d, want %d", code, http.StatusCreated)
	}
	if len(raw) != 1<<20 {
		t.Fatalf("len(raw) = %d, want %d", len(raw), 1<<20)
	}
	if gotContentType != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", gotContentType)
	}
	if gotAccept != "application/json" {
		t.Fatalf("Accept = %q, want application/json", gotAccept)
	}
	if gotAPIKey != "secret" {
		t.Fatalf("X-Api-Key = %q, want secret", gotAPIKey)
	}
	if hasEmptyHeader || gotEmptyHeader != "" {
		t.Fatalf("X-Empty header should not be set, got present=%v val=%q", hasEmptyHeader, gotEmptyHeader)
	}
}

func TestSendJSONReturnsErrorsOnEncodeRequestTransportAndBodyFailures(t *testing.T) {
	t.Parallel()

	t.Run("unmarshalable payload", func(t *testing.T) {
		t.Parallel()
		client := stubHTTPDoer{
			do: func(_ *http.Request) (*http.Response, error) {
				t.Fatal("Do should not be called on marshal error")
				return nil, nil
			},
		}
		code, raw, err := sendJSON(t.Context(), client, "https://example.com", nil, make(chan int))
		if code != 0 || raw != nil {
			t.Fatalf("sendJSON() = (%d, %v), want (0, nil)", code, raw)
		}
		if typeErr, ok := errors.AsType[*json.UnsupportedTypeError](err); !ok || typeErr == nil {
			t.Fatalf("sendJSON() error = %v, want wrapped *json.UnsupportedTypeError", err)
		}
	})

	t.Run("invalid endpoint url", func(t *testing.T) {
		t.Parallel()
		client := stubHTTPDoer{
			do: func(_ *http.Request) (*http.Response, error) {
				t.Fatal("Do should not be called on invalid URL")
				return nil, nil
			},
		}
		code, raw, err := sendJSON(t.Context(), client, "://bad-url", nil, map[string]string{})
		if code != 0 || raw != nil {
			t.Fatalf("sendJSON() = (%d, %v), want (0, nil)", code, raw)
		}
		if !errors.Is(err, ErrInvalidArgument) {
			t.Fatalf("sendJSON() error = %v, want ErrInvalidArgument", err)
		}
		if urlErr, ok := errors.AsType[*url.Error](err); !ok || urlErr == nil {
			t.Fatalf("sendJSON() error = %v, want wrapped *url.Error", err)
		}
	})

	t.Run("context canceled passes through directly", func(t *testing.T) {
		t.Parallel()
		client := stubHTTPDoer{
			do: func(_ *http.Request) (*http.Response, error) {
				return nil, context.Canceled
			},
		}
		code, raw, err := sendJSON(t.Context(), client, "https://example.com", nil, map[string]string{})
		if code != 0 || raw != nil {
			t.Fatalf("sendJSON() = (%d, %v), want (0, nil)", code, raw)
		}
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("sendJSON() error = %v, want context.Canceled", err)
		}
		if errors.Is(err, ErrProviderUnavailable) {
			t.Fatalf("sendJSON() error = %v, should not wrap ErrProviderUnavailable", err)
		}
	})

	t.Run("transport error wraps provider unavailable", func(t *testing.T) {
		t.Parallel()
		transportErr := errors.New("connection refused")
		client := stubHTTPDoer{
			do: func(_ *http.Request) (*http.Response, error) {
				return nil, transportErr
			},
		}
		code, raw, err := sendJSON(t.Context(), client, "https://example.com", nil, map[string]string{})
		if code != 0 || raw != nil {
			t.Fatalf("sendJSON() = (%d, %v), want (0, nil)", code, raw)
		}
		if !errors.Is(err, ErrProviderUnavailable) || !errors.Is(err, transportErr) {
			t.Fatalf("sendJSON() error = %v, want ErrProviderUnavailable wrapping %v", err, transportErr)
		}
	})

	t.Run("response body read error", func(t *testing.T) {
		t.Parallel()
		readErr := errors.New("broken pipe")
		client := stubHTTPDoer{
			do: func(_ *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       failingReadCloser{readErr: readErr},
				}, nil
			},
		}
		code, raw, err := sendJSON(t.Context(), client, "https://example.com", nil, map[string]string{})
		if code != 0 || raw != nil {
			t.Fatalf("sendJSON() = (%d, %v), want (0, nil)", code, raw)
		}
		if !errors.Is(err, ErrProviderUnavailable) || !errors.Is(err, readErr) {
			t.Fatalf("sendJSON() error = %v, want ErrProviderUnavailable wrapping %v", err, readErr)
		}
	})

	t.Run("response body close error", func(t *testing.T) {
		t.Parallel()
		closeErr := errors.New("close failed")
		client := stubHTTPDoer{
			do: func(_ *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       failingReadCloser{closeErr: closeErr},
				}, nil
			},
		}
		code, raw, err := sendJSON(t.Context(), client, "https://example.com", nil, map[string]string{})
		if code != 0 || raw != nil {
			t.Fatalf("sendJSON() = (%d, %v), want (0, nil)", code, raw)
		}
		if !errors.Is(err, ErrProviderUnavailable) || !errors.Is(err, closeErr) {
			t.Fatalf("sendJSON() error = %v, want ErrProviderUnavailable wrapping %v", err, closeErr)
		}
	})
}

func TestParseOptionalTimeHandlesFormatsAndErrors(t *testing.T) {
	t.Parallel()

	got, err := parseOptionalTime("   ")
	if err != nil || got != nil {
		t.Fatalf("parseOptionalTime(empty) = (%v, %v), want (nil, nil)", got, err)
	}

	got, err = parseOptionalTime("2027-01-15T14:00:00+02:00")
	if err != nil {
		t.Fatalf("parseOptionalTime(RFC3339) error = %v", err)
	}
	want := time.Date(2027, 1, 15, 12, 0, 0, 0, time.UTC)
	if got == nil || !got.Equal(want) || got.Location() != time.UTC {
		t.Fatalf("parseOptionalTime(RFC3339) = %v, want %v UTC", got, want)
	}

	got, err = parseOptionalTime("2027-01-15T12:00:00.123456789Z")
	if err != nil {
		t.Fatalf("parseOptionalTime(RFC3339Nano) error = %v", err)
	}
	wantNano := time.Date(2027, 1, 15, 12, 0, 0, 123456789, time.UTC)
	if got == nil || !got.Equal(wantNano) {
		t.Fatalf("parseOptionalTime(RFC3339Nano) = %v, want %v", got, wantNano)
	}

	got, err = parseOptionalTime("not-a-timestamp")
	if err == nil || got != nil {
		t.Fatalf("parseOptionalTime(invalid) = (%v, %v), want (nil, error)", got, err)
	}
}

func TestMapStatusAndGetStatusError(t *testing.T) {
	t.Parallel()
	statusTests := []struct {
		raw  string
		want Status
	}{
		{"active", StatusActive},
		{" ACTIVE ", StatusActive},
		{"expired", StatusExpired},
		{"disabled", StatusDisabled},
		{"revoked", StatusDisabled},
		{"inactive", StatusInactive},
		{"unknown", StatusInactive},
		{"", StatusInactive},
	}
	for _, tc := range statusTests {
		if got := mapStatus(tc.raw); got != tc.want {
			t.Fatalf("mapStatus(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}

	if err := getStatusError(StatusActive); err != nil {
		t.Fatalf("getStatusError(active) = %v, want nil", err)
	}
	if err := getStatusError(StatusExpired); !errors.Is(err, ErrLicenseExpired) {
		t.Fatalf("getStatusError(expired) = %v, want ErrLicenseExpired", err)
	}
	if err := getStatusError(StatusDisabled); !errors.Is(err, ErrLicenseDisabled) {
		t.Fatalf("getStatusError(disabled) = %v, want ErrLicenseDisabled", err)
	}
	if err := getStatusError(StatusInactive); !errors.Is(err, ErrLicenseDisabled) {
		t.Fatalf("getStatusError(inactive) = %v, want ErrLicenseDisabled", err)
	}
	if err := getStatusError(Status("other")); !errors.Is(err, ErrLicenseDisabled) {
		t.Fatalf("getStatusError(other) = %v, want ErrLicenseDisabled", err)
	}
	if !strings.Contains(ErrLicenseDisabled.Error(), "not active") {
		t.Fatalf("unexpected ErrLicenseDisabled message: %v", ErrLicenseDisabled)
	}
}

func TestCreemGetHeadersReturnsNilWhenAPIKeyEmpty(t *testing.T) {
	t.Parallel()
	p := NewCreemProvider()
	if got := p.getHeaders(); got != nil {
		t.Fatalf("getHeaders() with empty key = %v, want nil", got)
	}
	p.Configure("", "creem_live_123", nil)
	got := p.getHeaders()
	if got == nil || got["x-api-key"] != "creem_live_123" {
		t.Fatalf("getHeaders() with key = %v, want x-api-key=creem_live_123", got)
	}
}
