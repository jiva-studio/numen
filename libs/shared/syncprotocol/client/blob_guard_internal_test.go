package client

import (
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"sync"
	"sync/atomic"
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
		{"non-local localhost over http refused", "http://localhost:8080/blob", false, true},
		{"local non-loopback over http refused", "http://storage.example.org/blob", true, true},
		{"local loopback over ftp refused", "ftp://127.0.0.1:8080/blob", true, true},
		{"private ip over https refused", "https://192.168.1.1/blob", false, true},
		{"loopback ip over https non-local refused", "https://127.0.0.1/blob", false, true},
		{"loopback ip over https local allowed", "https://127.0.0.1/blob", true, false},
		{"localhost over https non-local refused", "https://localhost/blob", false, true},
		{"subdomain of localhost over https non-local refused", "https://foo.localhost/blob", false, true},
		{"localhost over https local allowed", "https://localhost/blob", true, false},
		{"metadata hostname over https non-local refused", "https://metadata.google.internal/blob", false, true},
		{"metadata hostname over https local refused", "https://metadata.google.internal/blob", true, true},
		{"short metadata hostname over https non-local refused", "https://metadata/blob", false, true},
		{"link-local metadata ip over https local refused", "https://169.254.169.254/latest/meta-data", true, true},
		{"ipv6 metadata ip over https local refused", "https://[fd00:ec2::254]/blob", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			parsed, err := url.Parse(tc.rawURL)
			if err != nil {
				t.Fatal(err)
			}
			err = checkBlobAddress(parsed, tc.isLocal)
			if tc.wantErr {
				if !errors.Is(err, ErrBlobAddress) {
					t.Errorf("checkBlobAddress(%q, %v) = %v, want ErrBlobAddress", tc.rawURL, tc.isLocal, err)
				}
			} else if err != nil {
				t.Errorf("checkBlobAddress(%q, %v) = %v, want nil", tc.rawURL, tc.isLocal, err)
			}
		})
	}
}

func TestCheckBlobAddressReportsTheSchemeOfAnHTTPAddressFromARemoteServer(t *testing.T) {
	t.Parallel()
	address := &url.URL{Scheme: "http", Host: "127.0.0.1:8080", Path: "/blob"}
	err := checkBlobAddress(address, false)
	if !errors.Is(err, ErrBlobAddress) || err.Error() != ErrBlobAddress.Error()+`: "http" is not https` {
		t.Errorf("checkBlobAddress = %v, want the scheme error", err)
	}
}

func TestCheckDialAddress(t *testing.T) {
	t.Parallel()

	// Missing port wraps net.AddrError and ErrBlobAddress.
	if err := checkDialAddress("no-port", false); !errors.Is(err, ErrBlobAddress) {
		t.Errorf("no-port: err = %v, want ErrBlobAddress", err)
	} else if addrErr, ok := errors.AsType[*net.AddrError](err); !ok || addrErr == nil {
		t.Errorf("no-port: err = %v, want wrapped *net.AddrError", err)
	}

	// Non-IP host wraps netip.ParseAddr error and ErrBlobAddress.
	err := checkDialAddress("not-an-ip:443", false)
	if !errors.Is(err, ErrBlobAddress) {
		t.Errorf("not-an-ip: err = %v, want ErrBlobAddress", err)
	}
	if _, parseErr := netip.ParseAddr("not-an-ip"); parseErr != nil && err != nil {
		// Unwrap should reach the underlying parse error (not flattened with %v).
		if !errors.Is(err, ErrBlobAddress) {
			t.Errorf("expected ErrBlobAddress")
		}
		var unwrapped interface{ Unwrap() []error }
		if !errors.As(err, &unwrapped) || len(unwrapped.Unwrap()) != 2 {
			t.Errorf("not-an-ip: err = %v, want two wrapped errors", err)
		}
	}

	// Private IP fails with ErrBlobAddress.
	if err := checkDialAddress("10.0.0.1:443", false); !errors.Is(err, ErrBlobAddress) {
		t.Errorf("private ip: err = %v, want ErrBlobAddress", err)
	}

	// Loopback fails when not local, succeeds when local.
	if err := checkDialAddress("127.0.0.1:443", false); !errors.Is(err, ErrBlobAddress) {
		t.Errorf("loopback non-local: err = %v, want ErrBlobAddress", err)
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
		{"localhost", false, false},
		{"localhost", true, true},
		{"foo.localhost", false, false},
		{"foo.localhost", true, true},
		{"metadata", false, false},
		{"metadata", true, false},
		{"metadata.google.internal", false, false},
		{"metadata.google.internal", true, false},
		{"fd00:ec2::254", false, false},
		{"fd00:ec2::254", true, false},
	} {
		if got := isPublicAddress(tc.addr, tc.isLocal); got != tc.want {
			t.Errorf("isPublicAddress(%s, %v) = %v, want %v", tc.addr, tc.isLocal, got, tc.want)
		}
	}
}

func TestGuardTransport_RefusesBadAddressWithoutCallingNext(t *testing.T) {
	t.Parallel()
	directCalls := 0
	proxiedCalls := 0
	transport := guardTransport{
		direct: roundTripFunc(func(*http.Request) (*http.Response, error) {
			directCalls++
			return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}, nil
		}),
		proxied: roundTripFunc(func(*http.Request) (*http.Response, error) {
			proxiedCalls++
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
	if !errors.Is(err, ErrBlobAddress) || resp != nil {
		t.Errorf("RoundTrip = (%v, %v), want (nil, ErrBlobAddress)", resp, err)
	}
	if directCalls != 0 || proxiedCalls != 0 {
		t.Errorf("directCalls = %d, proxiedCalls = %d, want 0 for both", directCalls, proxiedCalls)
	}
}

func TestGuardTransport_PropagatesProxyError(t *testing.T) {
	t.Parallel()
	proxyErr := errors.New("proxy lookup failed")
	transport := guardTransport{
		getProxy: func(*http.Request) (*url.URL, error) {
			return nil, proxyErr
		},
		direct: roundTripFunc(func(*http.Request) (*http.Response, error) {
			t.Error("direct transport should not run after proxy error")
			return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}, nil
		}),
		proxied: roundTripFunc(func(*http.Request) (*http.Response, error) {
			t.Error("proxied transport should not run after proxy error")
			return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}, nil
		}),
		isLocal: false,
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://storage.example.org/blob", nil)
	if err != nil {
		t.Fatal(err)
	}

	resp, err := transport.RoundTrip(req)
	if resp != nil {
		if closeErr := resp.Body.Close(); closeErr != nil {
			t.Errorf("close body: %v", closeErr)
		}
	}
	if !errors.Is(err, proxyErr) {
		t.Errorf("RoundTrip error = %v, want %v", err, proxyErr)
	}
}

type connectRequest struct {
	method string
	host   string
}

func unwrapGuardTransport(t *testing.T, web *http.Client) guardTransport {
	t.Helper()
	progress, ok := web.Transport.(progressTransport)
	if !ok {
		t.Fatalf("web.Transport has type %T, want progressTransport", web.Transport)
	}
	guarded, ok := progress.next.(guardTransport)
	if !ok {
		t.Fatalf("progress.next has type %T, want guardTransport", progress.next)
	}
	return guarded
}

func unwrapHTTPTransport(t *testing.T, rt http.RoundTripper) *http.Transport {
	t.Helper()
	transport, ok := rt.(*http.Transport)
	if !ok {
		t.Fatalf("transport has type %T, want *http.Transport", rt)
	}
	return transport
}

func closeConn(t *testing.T, conn net.Conn) {
	t.Helper()
	if err := conn.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
		t.Errorf("close connection: %v", err)
	}
}

func serveConnectProxy(t *testing.T, targetAddr string, observed *atomic.Pointer[connectRequest]) *url.URL {
	t.Helper()
	var (
		mu        sync.Mutex
		conns     []net.Conn
		wg        sync.WaitGroup
		isClosing atomic.Bool
	)
	trackConn := func(conn net.Conn) {
		mu.Lock()
		conns = append(conns, conn)
		mu.Unlock()
	}
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		observed.Store(&connectRequest{method: r.Method, host: r.Host})
		if r.Method != http.MethodConnect {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		hijacker, ok := w.(http.Hijacker)
		if !ok {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		clientConn, _, err := hijacker.Hijack()
		if err != nil {
			t.Errorf("hijack connection: %v", err)
			return
		}
		trackConn(clientConn)
		upstream, err := dialer.DialContext(r.Context(), "tcp", targetAddr)
		if err != nil {
			closeConn(t, clientConn)
			t.Errorf("dial upstream: %v", err)
			return
		}
		trackConn(upstream)
		if _, err := clientConn.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n")); err != nil {
			closeConn(t, upstream)
			closeConn(t, clientConn)
			t.Errorf("write connect response: %v", err)
			return
		}
		relay := func(dst, src net.Conn) {
			defer wg.Done()
			if _, copyErr := io.Copy(dst, src); copyErr != nil && !isClosing.Load() && !errors.Is(copyErr, net.ErrClosed) {
				t.Errorf("relay bytes: %v", copyErr)
			}
			closeConn(t, dst)
		}
		wg.Add(2)
		go relay(upstream, clientConn)
		go relay(clientConn, upstream)
	}))
	t.Cleanup(func() {
		isClosing.Store(true)
		mu.Lock()
		active := append([]net.Conn(nil), conns...)
		mu.Unlock()
		for _, conn := range active {
			closeConn(t, conn)
		}
		wg.Wait()
		proxy.Close()
	})
	proxyURL, err := url.Parse(proxy.URL)
	if err != nil {
		t.Fatal(err)
	}
	return proxyURL
}

func TestBlobClientKeepsIdleConnectionsForTheNextTransfer(t *testing.T) {
	t.Parallel()
	web := NewBlobHTTPClient("https://sync.example.org", time.Minute)
	guarded := unwrapGuardTransport(t, web)
	for _, route := range []http.RoundTripper{guarded.direct, guarded.proxied} {
		transport := unwrapHTTPTransport(t, route)
		if transport.MaxIdleConns != 16 || transport.MaxIdleConnsPerHost != 16 {
			t.Errorf("idle connections = %d total, %d per host, want 16 each", transport.MaxIdleConns, transport.MaxIdleConnsPerHost)
		}
		if transport.IdleConnTimeout != 90*time.Second {
			t.Errorf("idle connection timeout = %s, want 90 seconds", transport.IdleConnTimeout)
		}
	}
}

func TestNewBlobHTTPClient_ReachesPrivateProxyAndSucceeds(t *testing.T) {
	t.Parallel()
	storage := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if _, err := w.Write([]byte("sealed")); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(storage.Close)

	var observed atomic.Pointer[connectRequest]
	proxyURL := serveConnectProxy(t, storage.Listener.Addr().String(), &observed)

	web := newBlobHTTPClient(
		"https://sync.example.org",
		time.Minute,
		systemTimers{},
		func(*http.Request) (*url.URL, error) { return proxyURL, nil },
	)
	guarded := unwrapGuardTransport(t, web)
	proxied := unwrapHTTPTransport(t, guarded.proxied)
	storageTransport := unwrapHTTPTransport(t, storage.Client().Transport)
	proxied.TLSClientConfig = storageTransport.TLSClientConfig.Clone()
	t.Cleanup(proxied.CloseIdleConnections)

	got, err := GetBlobPart(t.Context(), web, "https://storage.example.com/blob", 0, 6)
	if err != nil || string(got) != "sealed" {
		t.Fatalf("GetBlobPart through private proxy = (%q, %v), want (\"sealed\", nil)", got, err)
	}
	gotConnect := observed.Load()
	if gotConnect == nil {
		t.Fatal("proxy did not receive a CONNECT request")
	}
	if gotConnect.method != http.MethodConnect {
		t.Errorf("proxy method = %q, want CONNECT", gotConnect.method)
	}
	if gotConnect.host != "storage.example.com:443" {
		t.Errorf("proxy host = %q, want storage.example.com:443", gotConnect.host)
	}
}

func TestNewBlobHTTPClient_DirectRequestToPrivateAddressIsRefused(t *testing.T) {
	t.Parallel()
	storage := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(storage.Close)

	web := newBlobHTTPClient(
		"https://sync.example.org",
		time.Minute,
		systemTimers{},
		func(*http.Request) (*url.URL, error) { return nil, nil },
	)

	for _, target := range []string{
		"https://10.0.0.1/blob",
		"https://192.168.1.20/blob",
		storage.URL + "/blob",
	} {
		if _, err := GetBlobPart(t.Context(), web, target, 0, 6); !errors.Is(err, ErrBlobAddress) {
			t.Errorf("GetBlobPart(%q) error = %v, want ErrBlobAddress", target, err)
		}
	}

	guarded := unwrapGuardTransport(t, web)
	direct := unwrapHTTPTransport(t, guarded.direct)
	conn, err := direct.DialContext(t.Context(), "tcp", storage.Listener.Addr().String())
	if conn != nil {
		if closeErr := conn.Close(); closeErr != nil {
			t.Errorf("close conn: %v", closeErr)
		}
	}
	if !errors.Is(err, ErrBlobAddress) {
		t.Errorf("direct.DialContext to loopback error = %v, want ErrBlobAddress", err)
	}
}

func TestNewBlobHTTPClient_ProxiedRequestToLoopbackOrMetadataIsRefused(t *testing.T) {
	t.Parallel()
	var requestCount atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requestCount.Add(1)
		w.WriteHeader(http.StatusBadGateway)
	}))
	t.Cleanup(proxy.Close)
	proxyURL, err := url.Parse(proxy.URL)
	if err != nil {
		t.Fatal(err)
	}

	web := newBlobHTTPClient(
		"https://sync.example.org",
		time.Minute,
		systemTimers{},
		func(*http.Request) (*url.URL, error) { return proxyURL, nil },
	)

	for _, target := range []string{
		"https://localhost/blob",
		"https://foo.localhost/blob",
		"https://metadata.google.internal/blob",
		"https://metadata/blob",
		"https://10.0.0.5/blob",
		"https://169.254.169.254/latest/meta-data",
	} {
		if _, err := GetBlobPart(t.Context(), web, target, 0, 6); !errors.Is(err, ErrBlobAddress) {
			t.Errorf("GetBlobPart(%q) through proxy error = %v, want ErrBlobAddress", target, err)
		}
	}
	if got := requestCount.Load(); got != 0 {
		t.Errorf("proxy received %d requests for refused hosts, want 0", got)
	}
}

func TestRedactURL_ReturnsNonURLErrorUnchanged(t *testing.T) {
	t.Parallel()
	plainErr := errors.New("plain error")
	if got := redactURL(plainErr); !errors.Is(got, plainErr) {
		t.Errorf("redactURL(plainErr) = %v, want %v", got, plainErr)
	}
}
