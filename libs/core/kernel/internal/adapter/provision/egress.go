package provision

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"
)

// ErrPrivateAddress is a download from a host on a loopback, private, link-local or otherwise non-public network. The check runs on the resolved address of every connection, redirects included, and the client reads no proxy variable.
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

func newTransport() *http.Transport {
	dialer := &net.Dialer{Timeout: dialTimeout, Control: refusePrivateAddress}
	return &http.Transport{
		DialContext:           dialer.DialContext,
		TLSHandshakeTimeout:   tlsHandshakeTimeout,
		ResponseHeaderTimeout: headerTimeout,
		ForceAttemptHTTP2:     true,
	}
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
