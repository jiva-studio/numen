package synctest

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"net/http/httputil"
	"net/url"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"
)

const (
	// EnvURL is the public address of the real sync server of the test stack (tests/server).
	EnvURL = "NUMEN_SYNC_TEST_URL"
	// EnvRootKey is the root public key of that stack, 64 hex digits, as `make sync_stack_env` prints it.
	EnvRootKey = "NUMEN_SYNC_TEST_ROOT_KEY"
	// EnvPaymentURL is the control API of the payment stand-in of that stack; a test that buys a plan needs it.
	EnvPaymentURL = "NUMEN_SYNC_TEST_PAYMENT_URL"
	// EnvBucketURL is the address of the bucket of that stack, which the signed addresses of the blobs lead to.
	EnvBucketURL = "NUMEN_SYNC_TEST_BUCKET_URL"
	// EnvRequired set to 1 makes a test of the real server fail, not skip, when the stack is not set. The job that runs the stack sets it; a job without the stack, such as the one of a pull request from a fork, does not.
	EnvRequired = "NUMEN_SYNC_TEST_REQUIRED"
)

type Stack struct {
	URL        string
	PaymentURL string
	BucketURL  string
	Roots      []ed25519.PublicKey
}

func GetStack(t *testing.T) *Stack {
	t.Helper()
	address, rootHex := os.Getenv(EnvURL), os.Getenv(EnvRootKey)
	if address == "" || rootHex == "" {
		if os.Getenv(EnvRequired) != "1" {
			t.Skip("no real sync server: make sync_stack_up, then eval \"$(make -s sync_stack_env)\"")
		}
		t.Fatalf("no real sync server: run `make sync_stack_up` and then eval \"$(make -s sync_stack_env)\" to set %s and %s", EnvURL, EnvRootKey)
	}
	root, err := hex.DecodeString(rootHex)
	if err != nil || len(root) != ed25519.PublicKeySize {
		t.Fatalf("%s is not 64 hex digits of an ed25519 public key", EnvRootKey)
	}
	return &Stack{URL: address, PaymentURL: os.Getenv(EnvPaymentURL), BucketURL: os.Getenv(EnvBucketURL), Roots: []ed25519.PublicKey{root}}
}

// NewRealServer puts a proxy of the test in front of the real sync server of the stack. The computers keep the public address
// of the server, which the server names as its own in a challenge, and their requests for it go to the proxy, which runs the
// switches, the lost responses, the hooks and the counters before and after the server. A link call the server refuses for its limit of new channels (6 a minute
// for one source, which every test of a run is) waits and goes again, and the channels a test opened are closed when it ends.
func NewRealServer(t *testing.T, stack *Stack) *Server {
	t.Helper()
	target, err := url.Parse(stack.URL)
	if err != nil {
		t.Fatal(err)
	}
	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.FlushInterval = -1
	stream := http.DefaultTransport.(*http.Transport).Clone()
	stream.DisableKeepAlives = true
	dial := stream.DialContext
	stream.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		conn, err := dial(ctx, network, address)
		if err != nil {
			return nil, err
		}
		return &watchTestConn{Conn: conn, t: t}, nil
	}
	proxy.Transport = watchTestTransport{stream: stream, t: t}
	t.Cleanup(stream.CloseIdleConnections)
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, failure error) {
		if strings.HasSuffix(r.URL.Path, "/WatchChanges") {
			t.Logf("watch relay error: %T: %v", failure, failure)
		}
		w.WriteHeader(http.StatusBadGateway)
	}
	proxy.ModifyResponse = func(response *http.Response) error {
		if strings.HasSuffix(response.Request.URL.Path, "/WatchChanges") {
			t.Logf("watch relay response: HTTP %d, protocol %s, length %d, request id %q", response.StatusCode, response.Proto, response.ContentLength, response.Header.Get("X-Request-ID"))
			response.Body = &watchTestBody{ReadCloser: response.Body, ctx: response.Request.Context(), t: t}
		}
		return nil
	}
	s := NewProxy(t, proxy)
	s.URL, s.roots, s.origin, s.Stack = stack.URL, stack.Roots, target.Host, stack
	t.Cleanup(func() { s.closeChannels(t) })
	if bucket, err := url.Parse(stack.BucketURL); err == nil {
		s.bucketHost = bucket.Host
	}
	return s
}

type watchTestTransport struct {
	stream *http.Transport
	t      *testing.T
}

func (t watchTestTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if strings.HasSuffix(request.URL.Path, "/WatchChanges") {
		trace := &httptrace.ClientTrace{
			GotConn: func(info httptrace.GotConnInfo) {
				t.t.Logf("watch upstream dial: local=%s reused=%v", info.Conn.LocalAddr(), info.Reused)
			},
			WroteRequest: func(info httptrace.WroteRequestInfo) {
				t.t.Logf("watch upstream wrote request: %v", info.Err)
			},
		}
		return t.stream.RoundTrip(request.WithContext(httptrace.WithClientTrace(request.Context(), trace)))
	}
	return http.DefaultTransport.RoundTrip(request)
}

type watchTestConn struct {
	net.Conn
	t *testing.T
}

func (c *watchTestConn) Close() error {
	stack := make([]byte, 4096)
	read := runtime.Stack(stack, false)
	c.t.Logf("watch upstream socket close: local=%s\n%s", c.LocalAddr(), stack[:read])
	return c.Conn.Close()
}

type watchTestBody struct {
	io.ReadCloser
	ctx context.Context
	t   *testing.T
}

func (b *watchTestBody) Read(contents []byte) (int, error) {
	read, err := b.ReadCloser.Read(contents)
	if err != nil {
		b.t.Logf("watch upstream close: read=%d error=%v request=%v cause=%v", read, err, b.ctx.Err(), context.Cause(b.ctx))
	}
	return read, err
}

func NewProxy(t *testing.T, backend http.Handler) *Server {
	t.Helper()
	s := newServer()
	s.backend = backend
	served := httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(served.Close)
	s.URL = served.URL
	if parsed, err := url.Parse(served.URL); err == nil {
		s.dial, s.origin = parsed.Host, parsed.Host
	}
	return s
}

func (s *Server) getRoots() []ed25519.PublicKey { return s.roots }

// NewServer puts the proxy in front of the real sync server of the stack, which the test skips without, and sets the clock to the time of the machine, as the
// server reads it.
func NewServer(t *testing.T, clock *Clock) *Server {
	t.Helper()
	server := NewRealServer(t, GetStack(t))
	clock.Set(GetNow())
	return server
}

// NewRealWorld returns the real server of the stack behind a proxy, a clock that reads the time of the machine, as the server does, and
// the recovery words of an account that only this test of this run has.
func NewRealWorld(t *testing.T) (*Server, *Clock, []string) {
	t.Helper()
	clock := NewClock(GetNow())
	return NewServer(t, clock), clock, NewWords(t)
}

type machineClock struct{}

func (machineClock) Now() time.Time { return time.Now() }

func GetNow() time.Time { return machineClock{}.Now() }

func GetConflictCopy(stem string, number int) string {
	suffix := ""
	if number > 1 {
		suffix = fmt.Sprintf(" %d", number)
	}
	return fmt.Sprintf("%s (conflict %s%s).md", stem, GetNow().Format(time.DateOnly), suffix)
}
