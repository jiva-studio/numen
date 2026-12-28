package provision

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"syscall"
	"time"

	"github.com/jiva-studio/numen/libs/shared/netaddr"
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
	if _, err := netip.ParseAddr(host); err != nil {
		return err
	}
	if netaddr.IsPrivateIP(host) {
		return fmt.Errorf("%w: %s", ErrPrivateAddress, host)
	}
	return nil
}

func refuseLiteralHost(host string) error {
	if netaddr.IsLoopbackHost(host) || netaddr.IsPrivateIP(host) || netaddr.IsMetadataHost(host) {
		return fmt.Errorf("%w: %s", ErrPrivateAddress, host)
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
// localhost, a cloud metadata host or a literal forbidden IP address is refused before
// anything is sent, for every request and redirect.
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
	limited := newLimitReader(body, t.maxBytes)
	if total > limited.limit {
		return nil, fmt.Errorf("fetching %s: %w of %d bytes", t.address, ErrTooLarge, limited.limit)
	}
	limited.left -= offset
	return limited, nil
}

func newLimitReader(body io.Reader, limit int64) *limitReader {
	if limit <= 0 {
		limit = defaultMaxBytes
	}
	return &limitReader{body: body, left: limit, limit: limit}
}
