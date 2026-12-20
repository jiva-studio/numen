// Package feed fetches the release manifest from the endpoint that publishes it.
package feed

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"

	"github.com/jiva-studio/numen/plugins/tools-updater/backend/domain/release"
	"github.com/jiva-studio/numen/plugins/tools-updater/backend/usecase/updates"
)

// requestTimeout bounds one fetch of the manifest, connection and body included.
const requestTimeout = 10 * time.Second

// maxManifestBytes bounds the body read from the endpoint.
const maxManifestBytes = 1 << 20

// maxRedirects is the redirect limit of net/http, kept by the redirect check that replaces its default.
const maxRedirects = 10

// ErrNotWebAddress is an endpoint that is not an absolute https address, or http on the loopback host.
var ErrNotWebAddress = errors.New("the endpoint is not a web address")

// ErrStatus is an answer of the endpoint that is not 200.
var ErrStatus = errors.New("the endpoint did not answer 200")

// Client fetches release manifests.
type Client struct {
	http *http.Client
}

// New returns a client that fetches over the network with the proxy of the environment.
func New() *Client {
	return &Client{http: &http.Client{Timeout: requestTimeout, CheckRedirect: checkRedirect}}
}

// CheckEndpoint reports whether the endpoint is an absolute https address, or an http address on the
// loopback host for a feed served on the same machine.
func CheckEndpoint(endpoint string) error {
	parsed, err := url.Parse(endpoint)
	if err != nil || !isSecure(parsed) {
		return fmt.Errorf("%w: %q", ErrNotWebAddress, endpoint)
	}
	return nil
}

func isSecure(address *url.URL) bool {
	if address.Host == "" {
		return false
	}
	return address.Scheme == "https" || (address.Scheme == "http" && isLoopback(address.Hostname()))
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func checkRedirect(req *http.Request, via []*http.Request) error {
	if !isSecure(req.URL) {
		return fmt.Errorf("%w: redirect to %q", ErrNotWebAddress, req.URL.String())
	}
	if len(via) >= maxRedirects {
		return fmt.Errorf("stopped after %d redirects", maxRedirects)
	}
	return nil
}

// GetUserAgent returns what a request names the running build as, so the download host tells the checks of the
// application from any other client: `Numen/2026.12.0 (linux-amd64; stable)`.
func GetUserAgent(caller updates.Caller) string {
	return fmt.Sprintf("Numen/%s (%s-%s; %s)", caller.Version, caller.Platform, caller.Arch, caller.Channel)
}

// Fetch requests the manifest from the endpoint on behalf of caller. It fails for an endpoint that is no web
// address, for an answer other than 200 and for a body that is no manifest.
func (c *Client) Fetch(ctx context.Context, endpoint string, caller updates.Caller) (manifest release.Manifest, err error) {
	if err := CheckEndpoint(endpoint); err != nil {
		return release.Manifest{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	// gomutants:disable-next-line BRANCH_IF reason="CheckEndpoint already validates url.Parse for the endpoint."
	if err != nil {
		return release.Manifest{}, fmt.Errorf("create release request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", GetUserAgent(caller))
	resp, err := c.http.Do(req)
	if err != nil {
		return release.Manifest{}, fmt.Errorf("request release manifest: %w", err)
	}
	defer func() { err = errors.Join(err, resp.Body.Close()) }()
	if resp.StatusCode != http.StatusOK {
		return release.Manifest{}, fmt.Errorf("%w: %d", ErrStatus, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxManifestBytes))
	if err != nil {
		return release.Manifest{}, fmt.Errorf("read release manifest: %w", err)
	}
	return readManifest(body)
}
