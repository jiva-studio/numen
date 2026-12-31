// Package webpage fetches web pages over the network.
package webpage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"syscall"
	"time"

	readability "github.com/go-shiori/go-readability"
	"golang.org/x/net/http/httpproxy"

	"github.com/jiva-studio/numen/libs/shared/netaddr"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/fetch"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/usecase/download"
)

const maxPageBytes = 8 << 20

const browserUserAgent = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 " +
	"(KHTML, like Gecko) Chrome/141.0.0.0 Safari/537.36"

// ErrAddressNotPublic is returned when a fetch resolves to a non-public IP address.
var ErrAddressNotPublic = fetch.ErrNotPublic

// Client fetches the pages that web servers publish.
type Client struct {
	client *http.Client
}

// New returns a client that reaches public IP addresses directly and through the proxy the environment names.
func New() *Client {
	return newClient(net.DefaultResolver.LookupNetIP)
}

func newClient(lookupNetIP lookupNetIPFunc) *Client {
	dialer := new(net.Dialer)
	// gomutants:disable-next-line STATEMENT_REMOVE,INTEGER_DECREMENT,INTEGER_INCREMENT,ARITHMETIC_BASE reason="net.Dialer fields are captured in closure and not observable without waiting 30s"
	dialer.Timeout = 30 * time.Second
	// gomutants:disable-next-line STATEMENT_REMOVE,INTEGER_DECREMENT,INTEGER_INCREMENT,ARITHMETIC_BASE reason="net.Dialer fields are captured in closure and not observable without waiting 30s"
	dialer.KeepAlive = 30 * time.Second
	publicDialer := *dialer
	publicDialer.Control = rejectNonPublicAddress
	routes := newProxyRoutes(httpproxy.FromEnvironment(), lookupNetIP)

	transport := new(http.Transport)
	transport.Proxy = routes.getProxy
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		if routes.isProxy(address) {
			return dialer.DialContext(ctx, network, address)
		}
		return publicDialer.DialContext(ctx, network, address)
	}
	transport.ForceAttemptHTTP2 = true
	transport.MaxIdleConns = 100
	transport.MaxIdleConnsPerHost = 20
	transport.IdleConnTimeout = 90 * time.Second
	transport.TLSHandshakeTimeout = 10 * time.Second
	transport.ExpectContinueTimeout = 1 * time.Second

	client := new(http.Client)
	client.Transport = transport
	client.Timeout = 30 * time.Second
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errors.New("this address sends the fetch on and on")
		}
		if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
			return fmt.Errorf("unsupported redirect scheme %q", req.URL.Scheme)
		}
		return nil
	}
	return &Client{client: client}
}

// proxyRoutes picks the environment proxy for each request and knows the addresses of the proxies the environment names.
// The dial to a proxy address skips the public-address check, so a request that goes direct to a proxy address
// is refused unless that address is a public IP.
// A proxied host name is refused if it is a loopback, metadata, or non-public literal host, or if local resolution
// returns a non-public address. A name that does not resolve here goes to the proxy, which may be the only resolver on the network.
type proxyRoutes struct {
	getEnvironmentProxy func(*url.URL) (*url.URL, error)
	lookupNetIP         lookupNetIPFunc
	addresses           map[string]struct{}
}

type lookupNetIPFunc func(ctx context.Context, network, host string) ([]netip.Addr, error)

func newProxyRoutes(config *httpproxy.Config, lookupNetIP lookupNetIPFunc) *proxyRoutes {
	routes := &proxyRoutes{getEnvironmentProxy: config.ProxyFunc(), lookupNetIP: lookupNetIP, addresses: map[string]struct{}{}}
	for _, raw := range []string{config.HTTPProxy, config.HTTPSProxy} {
		if proxy := parseProxy(raw); proxy != nil {
			routes.addresses[getDialAddress(proxy)] = struct{}{}
		}
	}
	return routes
}

func parseProxy(raw string) *url.URL {
	if raw == "" {
		return nil
	}
	proxy, err := url.Parse(raw)
	if err != nil || proxy.Scheme == "" || proxy.Host == "" {
		proxy, err = url.Parse("http://" + raw)
	}
	// gomutants:disable-next-line BRANCH_IF reason="url.Parse returns a nil URL on every error."
	if err != nil {
		return nil
	}
	return proxy
}

func (r *proxyRoutes) getProxy(req *http.Request) (*url.URL, error) {
	proxy, err := r.getEnvironmentProxy(req.URL)
	if err != nil {
		return nil, err
	}
	addr, parseErr := netip.ParseAddr(req.URL.Hostname())
	isPublic := parseErr == nil && isPublicAddr(addr)
	if proxy == nil {
		if r.isProxy(getDialAddress(req.URL)) && !isPublic {
			return nil, fmt.Errorf("%w: %s", ErrAddressNotPublic, req.URL.Host)
		}
		return nil, nil
	}
	if parseErr == nil && !isPublic {
		return nil, fmt.Errorf("%w: %s", ErrAddressNotPublic, addr)
	}
	if parseErr != nil {
		if err := r.rejectNonPublicName(req.Context(), req.URL.Hostname()); err != nil {
			return nil, err
		}
	}
	return proxy, nil
}

func (r *proxyRoutes) rejectNonPublicName(ctx context.Context, host string) error {
	if netaddr.IsLoopbackHost(host) || netaddr.IsPrivateIP(host) || netaddr.IsMetadataHost(host) {
		return fmt.Errorf("%w: %s", ErrAddressNotPublic, host)
	}
	if addrs, err := r.lookupNetIP(ctx, "ip", host); err == nil {
		for _, addr := range addrs {
			if !isPublicAddr(addr) {
				return fmt.Errorf("%w: %s resolves to %s", ErrAddressNotPublic, host, addr)
			}
		}
	}
	return nil
}

func (r *proxyRoutes) isProxy(address string) bool {
	_, ok := r.addresses[address]
	return ok
}

func getDialAddress(target *url.URL) string {
	port := target.Port()
	if port == "" {
		port = getDefaultPort(target.Scheme)
	}
	return net.JoinHostPort(target.Hostname(), port)
}

func getDefaultPort(scheme string) string {
	switch scheme {
	case "https":
		return "443"
	case "socks5", "socks5h":
		return "1080"
	default:
		return "80"
	}
}

func rejectNonPublicAddress(_ string, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrAddressNotPublic, err)
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrAddressNotPublic, err)
	}
	if !isPublicAddr(addr) {
		return fmt.Errorf("%w: %s", ErrAddressNotPublic, addr)
	}
	return nil
}

func isPublicAddr(addr netip.Addr) bool {
	return !netaddr.IsPrivateIP(addr.String())
}

type limitedBody struct {
	io.Reader
	io.Closer
}

// Fetch requests the page at target. The reader it returns ends after 8 MiB, and closing it closes the answer.
func (c *Client) Fetch(ctx context.Context, target string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", browserUserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	answer, err := c.client.Do(req)
	if err != nil {
		if isConnectionFailure(err) {
			return nil, &fetch.ConnectionError{Address: target, Err: err}
		}
		return nil, err
	}
	if answer.StatusCode != http.StatusOK {
		return nil, errors.Join(&fetch.StatusError{Address: target, Status: answer.Status}, answer.Body.Close())
	}
	return limitedBody{Reader: io.LimitReader(answer.Body, maxPageBytes), Closer: answer.Body}, nil
}

func isConnectionFailure(err error) bool {
	if errors.Is(err, context.Canceled) {
		return false
	}
	if errors.Is(err, ErrAddressNotPublic) || errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	_, isNetwork := errors.AsType[*net.OpError](err)
	return isNetwork
}

// ReadArticle returns the title and the text of the article in a page published at address.
func (*Client) ReadArticle(page io.Reader, address *url.URL) (download.Article, error) {
	read, err := readability.FromReader(page, address)
	if err != nil {
		return download.Article{}, err
	}
	return download.Article{Title: read.Title, Text: read.TextContent}, nil
}
