package client

import (
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestIsLoopbackAddress(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		address string
		want    bool
	}{
		{"://invalid-url", false},
		{"https://sync.example.org", false},
		{"http://192.168.1.1:8080", false},
		{"http://127.0.0.1:8080", true},
		{"http://localhost:8080", true},
		{"http://[::1]:8080", true},
	} {
		if got := isLoopbackAddress(tc.address); got != tc.want {
			t.Errorf("isLoopbackAddress(%q) = %v, want %v", tc.address, got, tc.want)
		}
	}
}

func TestCheckBlobAddress(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name    string
		rawURL  string
		isLocal bool
		wantErr bool
	}{
		{"empty host over https", "https:///blob", false, true},
		{"empty host over local http", "http:///blob", true, true},
		{"public host over https", "https://storage.example.org/blob", false, false},
		{"public ip over https", "https://1.1.1.1/blob", false, false},
		{"local loopback over http allowed", "http://127.0.0.1:8080/blob", true, false},
		{"non-local loopback over http refused", "http://127.0.0.1:8080/blob", false, true},
		{"non-local localhost over http refused", "http://localhost:8080/blob", false, true},
		{"local non-loopback over http refused", "http://storage.example.org/blob", true, true},
		{"local loopback over ftp refused", "ftp://127.0.0.1:8080/blob", true, true},
		{"private ip over https refused", "https://192.168.1.1/blob", false, true},
		{"loopback ip over https non-local refused", "https://127.0.0.1/blob", false, true},
		{"loopback ip over https local allowed", "https://127.0.0.1/blob", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			parsed, err := url.Parse(tc.rawURL)
			if err != nil {
				t.Fatal(err)
			}
			err = checkBlobAddress(parsed, tc.isLocal)
			if tc.wantErr {
				if !errors.Is(err, errBlobAddress) {
					t.Errorf("checkBlobAddress(%q, %v) = %v, want errBlobAddress", tc.rawURL, tc.isLocal, err)
				}
			} else if err != nil {
				t.Errorf("checkBlobAddress(%q, %v) = %v, want nil", tc.rawURL, tc.isLocal, err)
			}
		})
	}
}

func TestCheckDialAddress(t *testing.T) {
	t.Parallel()

	// Missing port wraps net.AddrError and errBlobAddress.
	if err := checkDialAddress("no-port", false); !errors.Is(err, errBlobAddress) {
		t.Errorf("no-port: err = %v, want errBlobAddress", err)
	} else if addrErr, ok := errors.AsType[*net.AddrError](err); !ok || addrErr == nil {
		t.Errorf("no-port: err = %v, want wrapped *net.AddrError", err)
	}

	// Non-IP host wraps netip.ParseAddr error and errBlobAddress.
	err := checkDialAddress("not-an-ip:443", false)
	if !errors.Is(err, errBlobAddress) {
		t.Errorf("not-an-ip: err = %v, want errBlobAddress", err)
	}
	if _, parseErr := netip.ParseAddr("not-an-ip"); parseErr != nil && err != nil {
		// Unwrap should reach the underlying parse error (not flattened with %v).
		if !errors.Is(err, errBlobAddress) {
			t.Errorf("expected errBlobAddress")
		}
		var unwrapped interface{ Unwrap() []error }
		if !errors.As(err, &unwrapped) || len(unwrapped.Unwrap()) != 2 {
			t.Errorf("not-an-ip: err = %v, want two wrapped errors", err)
		}
	}

	// Private IP fails with errBlobAddress.
	if err := checkDialAddress("10.0.0.1:443", false); !errors.Is(err, errBlobAddress) {
		t.Errorf("private ip: err = %v, want errBlobAddress", err)
	}

	// Loopback fails when not local, succeeds when local.
	if err := checkDialAddress("127.0.0.1:443", false); !errors.Is(err, errBlobAddress) {
		t.Errorf("loopback non-local: err = %v, want errBlobAddress", err)
	}
	if err := checkDialAddress("127.0.0.1:443", true); err != nil {
		t.Errorf("loopback local: err = %v, want nil", err)
	}

	// Public IP succeeds.
	if err := checkDialAddress("1.1.1.1:443", false); err != nil {
		t.Errorf("public ip: err = %v, want nil", err)
	}
}

func TestIsPublicAddress(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		addr    string
		isLocal bool
		want    bool
	}{
		{"1.1.1.1", false, true},
		{"2606:4700:4700::1111", false, true},
		{"127.0.0.1", false, false},
		{"127.0.0.1", true, true},
		{"::1", false, false},
		{"::1", true, true},
		{"::ffff:127.0.0.1", false, false},
		{"::ffff:127.0.0.1", true, true},
		{"::ffff:10.0.0.1", false, false},
		{"::ffff:100.64.0.1", false, false},
		{"10.0.0.1", false, false},
		{"169.254.1.1", false, false},
		{"224.0.0.1", false, false},
		{"239.0.0.1", false, false},
		{"0.0.0.0", false, false},
		{"100.64.0.1", false, false},
	} {
		ip := netip.MustParseAddr(tc.addr)
		if got := isPublicAddress(ip, tc.isLocal); got != tc.want {
			t.Errorf("isPublicAddress(%s, %v) = %v, want %v", tc.addr, tc.isLocal, got, tc.want)
		}
	}
}

func TestGuardTransport_RefusesBadAddressWithoutCallingNext(t *testing.T) {
	t.Parallel()
	called := false
	transport := guardTransport{
		next: roundTripFunc(func(*http.Request) (*http.Response, error) {
			called = true
			return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}, nil
		}),
		isLocal: false,
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://storage.example.org/blob", nil)
	if err != nil {
		t.Fatal(err)
	}

	resp, err := transport.RoundTrip(req)
	if resp != nil {
		defer func() {
			if closeErr := resp.Body.Close(); closeErr != nil {
				t.Errorf("close body: %v", closeErr)
			}
		}()
	}
	if !errors.Is(err, errBlobAddress) || resp != nil {
		t.Errorf("RoundTrip = (%v, %v), want (nil, errBlobAddress)", resp, err)
	}
	if called {
		t.Error("next.RoundTrip was called for a refused address")
	}
}

func TestNewBlobHTTPClient_DialControlRefusesLoopbackWithErrBlobAddress(t *testing.T) {
	t.Parallel()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)
	parsed, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}

	web := NewBlobHTTPClient("https://sync.example.org", time.Minute)
	_, err = GetBlob(t.Context(), web, "https://localhost:"+parsed.Port()+"/blob")
	if !errors.Is(err, errBlobAddress) {
		t.Errorf("dialing localhost for remote server: err = %v, want errBlobAddress", err)
	}
}

func TestRedactURL_ReturnsNonURLErrorUnchanged(t *testing.T) {
	t.Parallel()
	plainErr := errors.New("plain error")
	if got := redactURL(plainErr); !errors.Is(got, plainErr) {
		t.Errorf("redactURL(plainErr) = %v, want %v", got, plainErr)
	}
}
