package provision

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"
)

// ErrPrivateAddress is a download from a host on a loopback, private, link-local or otherwise non-public network.
var ErrPrivateAddress = errors.New("the address is not on a public network")

// ErrTooLarge is a download above the size limit.
var ErrTooLarge = errors.New("the download exceeds the size limit")

const (
	defaultMaxBytes     = int64(16) << 30
	dialTimeout         = 30 * time.Second
	headerTimeout       = 60 * time.Second
	tlsHandshakeTimeout = 30 * time.Second
)

func refusePrivateAddress(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return err
	}
	if isPrivateAddress(ip) {
		return fmt.Errorf("%w: %s", ErrPrivateAddress, ip)
	}
	return nil
}

func isPrivateAddress(ip netip.Addr) bool {
	ip = ip.Unmap()
	return !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() || ip.IsMulticast()
}

func refuseLiteralHost(host string) error {
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return fmt.Errorf("%w: %s", ErrPrivateAddress, host)
	}
	if ip, err := netip.ParseAddr(host); err == nil && isPrivateAddress(ip) {
		return fmt.Errorf("%w: %s", ErrPrivateAddress, ip)
	}
	return nil
}

// downloadTransport is the transport of the download client. The proxy settings of the
// environment (HTTP_PROXY, HTTPS_PROXY, NO_PROXY) apply, so a person behind a mandatory
// proxy or using a mirror can download.
//
// A request that goes direct is checked at dial time on the resolved address, redirects
// included: a loopback, private, link-local, unspecified or multicast address is refused
// with ErrPrivateAddress. A request that goes through a proxy is not, since the proxy the
// person configured resolves the target and may itself be on loopback; but a host that is
// localhost or a literal forbidden IP address is refused before anything is sent, for
// every request and redirect.
type downloadTransport struct {
	getProxy func(*http.Request) (*url.URL, error)
	direct   *http.Transport
	proxied  *http.Transport
}

func newTransport(getProxy func(*http.Request) (*url.URL, error)) *downloadTransport {
	build := func(dialer *net.Dialer, getProxy func(*http.Request) (*url.URL, error)) *http.Transport {
		return &http.Transport{
			Proxy:                 getProxy,
			DialContext:           dialer.DialContext,
			TLSHandshakeTimeout:   tlsHandshakeTimeout,
			ResponseHeaderTimeout: headerTimeout,
			ForceAttemptHTTP2:     true,
		}
	}
	return &downloadTransport{
		getProxy: getProxy,
		direct:   build(&net.Dialer{Timeout: dialTimeout, Control: refusePrivateAddress}, nil),
		proxied:  build(&net.Dialer{Timeout: dialTimeout}, getProxy),
	}
}

func (t *downloadTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	proxyURL, err := t.getProxy(request)
	if err != nil {
		return nil, err
	}
	if proxyURL == nil {
		return t.direct.RoundTrip(request)
	}
	if err := refuseLiteralHost(request.URL.Hostname()); err != nil {
		return nil, err
	}
	return t.proxied.RoundTrip(request)
}

type limitReader struct {
	body  io.Reader
	left  int64
	limit int64
}

func (r *limitReader) Read(p []byte) (int, error) {
	if r.left <= 0 {
		var one [1]byte
		n, err := r.body.Read(one[:])
		if n > 0 {
			return 0, fmt.Errorf("%w of %d bytes", ErrTooLarge, r.limit)
		}
		return 0, err
	}
	if int64(len(p)) > r.left {
		p = p[:r.left]
	}
	n, err := r.body.Read(p)
	r.left -= int64(n)
	return n, err
}

func (t transfer) limitBody(body io.Reader, offset, total int64) (io.Reader, error) {
	limit := t.maxBytes
	if limit <= 0 {
		limit = defaultMaxBytes
	}
	if total > limit {
		return nil, fmt.Errorf("fetching %s: %w of %d bytes", t.address, ErrTooLarge, limit)
	}
	return &limitReader{body: body, left: limit - offset, limit: limit}, nil
}

// HTTPClient is the client a Config downloads with.
type HTTPClient = http.Client
