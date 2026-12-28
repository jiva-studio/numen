package client

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"syscall"
	"time"

	"github.com/jiva-studio/numen/libs/shared/netaddr"
)

// ErrBlobAddress means the client refused a storage address that is not https or not public, before it sent anything.
var ErrBlobAddress = errors.New("the sync server sent a storage address that Numen does not use")

// blobIdleConnections is how many connections to the storage stay open between transfers: at least as many as the
// plugin runs at once, so a transfer does not start a new TLS handshake.
const blobIdleConnections = 16

// NewBlobHTTPClient returns the client that moves blobs over the presigned addresses of the server at
// serverAddress. It sends to https addresses only, and to http only on a loopback host when the server is
// on one; timeout is the time a transfer may stand still, and an upload may stand still for up to 20 seconds more by its size, since bytes the socket took may still be on their way; an upload also ends after a minute and the time its size takes at 64 KiB/s, at most an hour; it never connects to a loopback, private, link-local or carrier-grade address unless the server
// is on a loopback host; and it follows no redirect. The dial check runs on the resolved address, so a name
// that resolves to such an address is refused. A request through a proxy is checked by its address only.
func NewBlobHTTPClient(serverAddress string, timeout time.Duration) *http.Client {
	return NewBlobHTTPClientWithTimers(serverAddress, timeout, systemTimers{})
}

// NewBlobHTTPClientWithTimers is NewBlobHTTPClient with the timers that watch a transfer for standing still taken from timers.
func NewBlobHTTPClientWithTimers(serverAddress string, timeout time.Duration, timers Timers) *http.Client {
	return newBlobHTTPClient(serverAddress, timeout, timers, http.ProxyFromEnvironment)
}

func newBlobHTTPClient(
	serverAddress string,
	timeout time.Duration,
	timers Timers,
	getProxy func(*http.Request) (*url.URL, error),
) *http.Client {
	guarded := newGuardTransport(isLoopbackAddress(serverAddress), timeout, getProxy)
	return &http.Client{Transport: progressTransport{next: guarded, idle: timeout, timers: timers}, CheckRedirect: refuseRedirect}
}

func newGuardTransport(
	isLocal bool,
	timeout time.Duration,
	getProxy func(*http.Request) (*url.URL, error),
) guardTransport {
	createTransport := func(dialer *net.Dialer, proxy func(*http.Request) (*url.URL, error)) *http.Transport {
		return &http.Transport{
			Proxy:               proxy,
			DialContext:         dialer.DialContext,
			ForceAttemptHTTP2:   true,
			TLSHandshakeTimeout: timeout,
			MaxIdleConns:        blobIdleConnections,
			MaxIdleConnsPerHost: blobIdleConnections,
			IdleConnTimeout:     90 * time.Second,
		}
	}
	directDialer := &net.Dialer{Timeout: timeout, Control: func(_, address string, _ syscall.RawConn) error {
		return checkDialAddress(address, isLocal)
	}}
	return guardTransport{
		getProxy: getProxy,
		direct:   createTransport(directDialer, nil),
		proxied:  createTransport(&net.Dialer{Timeout: timeout}, getProxy),
		isLocal:  isLocal,
	}
}

type guardTransport struct {
	getProxy func(*http.Request) (*url.URL, error)
	direct   http.RoundTripper
	proxied  http.RoundTripper
	isLocal  bool
}

func (g guardTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if err := checkBlobAddress(request.URL, g.isLocal); err != nil {
		return nil, err
	}
	if g.getProxy != nil {
		proxyURL, err := g.getProxy(request)
		if err != nil {
			return nil, err
		}
		if proxyURL != nil {
			return g.proxied.RoundTrip(request)
		}
	}
	return g.direct.RoundTrip(request)
}

func isLoopbackAddress(address string) bool {
	parsed, err := url.Parse(address)
	return err == nil && netaddr.IsLoopbackHost(parsed.Hostname())
}

func checkBlobAddress(address *url.URL, isLocal bool) error {
	host := address.Hostname()
	if host == "" || (address.Scheme != "https" && !(address.Scheme == "http" && isLocal && netaddr.IsLoopbackHost(host))) {
		return fmt.Errorf("%w: %q is not https", ErrBlobAddress, address.Scheme)
	}
	if !isPublicAddress(host, isLocal) {
		return fmt.Errorf("%w: the host %q is not a public address", ErrBlobAddress, host)
	}
	return nil
}

func checkDialAddress(address string, isLocal bool) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrBlobAddress, err)
	}
	if _, err := netip.ParseAddr(host); err != nil {
		return fmt.Errorf("%w: %w", ErrBlobAddress, err)
	}
	if !isPublicAddress(host, isLocal) {
		return fmt.Errorf("%w: %q is not a public address", ErrBlobAddress, host)
	}
	return nil
}

func isPublicAddress(host string, isLocal bool) bool {
	if netaddr.IsMetadataHost(host) {
		return false
	}
	if netaddr.IsLoopbackHost(host) {
		return isLocal
	}
	return !netaddr.IsPrivateIP(host)
}

func refuseRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

func withoutRedirects(httpClient *http.Client) *http.Client {
	copied := *httpClient
	copied.CheckRedirect = refuseRedirect
	return &copied
}

func redactURL(err error) error {
	if urlErr, ok := errors.AsType[*url.Error](err); ok {
		return fmt.Errorf("%s: %w", urlErr.Op, urlErr.Err)
	}
	return err
}
