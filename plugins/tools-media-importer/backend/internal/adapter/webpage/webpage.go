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

	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/usecase/download"
)

const maxPageBytes = 8 << 20

const browserUserAgent = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 " +
	"(KHTML, like Gecko) Chrome/141.0.0.0 Safari/537.36"

// ErrAddressNotPublic is returned when a fetch resolves to a non-public IP address.
var ErrAddressNotPublic = errors.New("address is not public")

var cgnatPrefix = netip.MustParsePrefix("100.64.0.0/10")

// Client fetches the pages that web servers publish.
type Client struct {
	client *http.Client
}

// New returns a client that uses the proxy of the environment and refuses non-public IP addresses.
func New() *Client {
	dialer := new(net.Dialer)
	// gomutants:disable-next-line STATEMENT_REMOVE,INTEGER_DECREMENT,INTEGER_INCREMENT,ARITHMETIC_BASE reason="net.Dialer fields are captured in closure and not observable without waiting 30s"
	dialer.Timeout = 30 * time.Second
	// gomutants:disable-next-line STATEMENT_REMOVE,INTEGER_DECREMENT,INTEGER_INCREMENT,ARITHMETIC_BASE reason="net.Dialer fields are captured in closure and not observable without waiting 30s"
	dialer.KeepAlive = 30 * time.Second
	dialer.Control = rejectNonPublicAddress

	transport := new(http.Transport)
	transport.Proxy = http.ProxyFromEnvironment
	transport.DialContext = dialer.DialContext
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
	addr = addr.Unmap()
	return addr.IsGlobalUnicast() && !addr.IsPrivate() && !cgnatPrefix.Contains(addr)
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
		return nil, err
	}
	if answer.StatusCode != http.StatusOK {
		return nil, errors.Join(fmt.Errorf("%s answered %s", target, answer.Status), answer.Body.Close())
	}
	return limitedBody{Reader: io.LimitReader(answer.Body, maxPageBytes), Closer: answer.Body}, nil
}

// ReadArticle returns the title and the text of the article in a page published at address.
func (*Client) ReadArticle(page io.Reader, address *url.URL) (download.Article, error) {
	read, err := readability.FromReader(page, address)
	if err != nil {
		return download.Article{}, err
	}
	return download.Article{Title: read.Title, Text: read.TextContent}, nil
}
