package webpage

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/net/http/httpproxy"

	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/fetch"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/usecase/download"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

type paddedHTMLReader struct {
	prefix string
	pos    int
	total  int
}

func (r *paddedHTMLReader) Read(p []byte) (int, error) {
	if r.pos >= r.total {
		return 0, io.EOF
	}
	limit := min(len(p), r.total-r.pos)
	for i := range limit {
		idx := r.pos + i
		if idx < len(r.prefix) {
			p[i] = r.prefix[idx]
		} else {
			p[i] = ' '
		}
	}
	r.pos += limit
	return limit, nil
}

func (r *paddedHTMLReader) Close() error { return nil }

func TestClientConfigurationAndBodyLimit(t *testing.T) {
	pages := New()
	if pages.client.Timeout != 30*time.Second {
		t.Errorf("client.Timeout = %v, want 30s", pages.client.Timeout)
	}
	tr, ok := pages.client.Transport.(*http.Transport)
	if !ok || tr == nil {
		t.Fatalf("client.Transport = %T, want *http.Transport", pages.client.Transport)
	}
	if tr.Proxy == nil || tr.DialContext == nil || !tr.ForceAttemptHTTP2 {
		t.Errorf("transport should take the environment proxy, DialContext and ForceAttemptHTTP2: %+v", tr)
	}
	if tr.MaxIdleConns != 100 || tr.MaxIdleConnsPerHost != 20 {
		t.Errorf("idle conns = (%d, %d), want (100, 20)", tr.MaxIdleConns, tr.MaxIdleConnsPerHost)
	}
	if tr.IdleConnTimeout != 90*time.Second || tr.TLSHandshakeTimeout != 10*time.Second || tr.ExpectContinueTimeout != 1*time.Second {
		t.Errorf("timeouts = (%v, %v, %v), want (90s, 10s, 1s)", tr.IdleConnTimeout, tr.TLSHandshakeTimeout, tr.ExpectContinueTimeout)
	}
	body := &paddedHTMLReader{prefix: "<html></html>", total: 9 << 20}
	var gotUA, gotAccept string
	pages.client = &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			gotUA = req.Header.Get("User-Agent")
			gotAccept = req.Header.Get("Accept")
			return &http.Response{StatusCode: http.StatusOK, Status: "200 OK", Body: body}, nil
		}),
	}
	page, err := pages.Fetch(t.Context(), "https://example.com/post")
	if err != nil {
		t.Fatal(err)
	}
	if gotUA != browserUserAgent {
		t.Errorf("User-Agent = %q, want %q", gotUA, browserUserAgent)
	}
	if gotAccept != "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8" {
		t.Errorf("Accept = %q, want html accept header", gotAccept)
	}
	if _, err := io.ReadAll(page); err != nil {
		t.Fatal(err)
	}
	if err := page.Close(); err != nil {
		t.Fatal(err)
	}
	if body.pos != 8<<20 {
		t.Errorf("Fetch read %d bytes, want %d", body.pos, 8<<20)
	}

	if _, err := pages.Fetch(t.Context(), "://bad-url"); err == nil {
		t.Error("Fetch with invalid URL succeeded")
	}
	netErr := errors.New("network down")
	pages.client = &http.Client{
		Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return nil, netErr
		}),
	}
	if _, err := pages.Fetch(t.Context(), "https://example.com/post"); !errors.Is(err, netErr) {
		t.Errorf("Fetch transport error = %v, want %v", err, netErr)
	}
}

func TestFetchRefusesAnAnswerOtherThanOK(t *testing.T) {
	pages := New()
	pages.client = &http.Client{
		Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusNotFound,
				Status:     "404 Not Found",
				Body:       http.NoBody,
			}, nil
		}),
	}
	_, err := pages.Fetch(t.Context(), "https://example.com/missing")
	refused, isRefused := errors.AsType[*fetch.StatusError](err)
	if !isRefused || refused.Address != "https://example.com/missing" || refused.Status != "404 Not Found" {
		t.Errorf("Fetch of a missing page = %v, want the address with 404 Not Found", err)
	}
}

func TestFetchTellsAFailedConnectionFromOtherFailures(t *testing.T) {
	for name, one := range map[string]struct {
		err  error
		want bool
	}{
		"no route":        {&net.OpError{Op: "dial", Net: "tcp", Err: errors.New("no route to host")}, true},
		"a timeout":       {context.DeadlineExceeded, true},
		"private address": {ErrAddressNotPublic, true},
		"a cancel":        {&net.OpError{Op: "dial", Net: "tcp", Err: context.Canceled}, false},
		"another kind":    {errors.New("malformed HTTP response"), false},
	} {
		t.Run(name, func(t *testing.T) {
			pages := New()
			pages.client = &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) { return nil, one.err })}

			_, err := pages.Fetch(t.Context(), "https://example.com/post")

			if _, isLost := errors.AsType[*fetch.ConnectionError](err); !errors.Is(err, one.err) || isLost != one.want {
				t.Errorf("Fetch = %v, want a failed connection: %v", err, one.want)
			}
		})
	}
}

func TestCheckRedirectAllowsHTTPAndHTTPSUpToNineHops(t *testing.T) {
	pages := New()
	via := make([]*http.Request, 9)
	for _, raw := range []string{"http://example.com/next", "https://example.com/next"} {
		target, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		if err := pages.client.CheckRedirect(&http.Request{URL: target}, via); err != nil {
			t.Errorf("CheckRedirect(%s) after 9 hops = %v, want nil", raw, err)
		}
		if err := pages.client.CheckRedirect(&http.Request{URL: target}, nil); err != nil {
			t.Errorf("CheckRedirect(%s) = %v, want nil", raw, err)
		}
	}
}

func TestCheckRedirectRefusesNonHTTPSchemes(t *testing.T) {
	pages := New()
	for _, raw := range []string{"file:///etc/passwd", "ftp://example.com/file", "gopher://example.com/"} {
		target, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		if err := pages.client.CheckRedirect(&http.Request{URL: target}, nil); err == nil {
			t.Errorf("CheckRedirect(%s) = nil, want an error", raw)
		}
	}
}

func TestStopAfterTenRedirects(t *testing.T) {
	target, err := url.Parse("https://example.com/next")
	if err != nil {
		t.Fatal(err)
	}
	if err := New().client.CheckRedirect(&http.Request{URL: target}, make([]*http.Request, 10)); err == nil {
		t.Error("CheckRedirect after 10 hops = nil, want an error")
	}
}

func TestRejectNonPublicAddress(t *testing.T) {
	blocked := []string{
		"127.0.0.1:80",
		"[::1]:443",
		"[::ffff:127.0.0.1]:80",
		"10.0.0.1:80",
		"172.16.0.1:80",
		"192.168.1.1:80",
		"[fc00::1]:443",
		"169.254.169.254:80",
		"[fe80::1]:443",
		"100.64.0.1:80",
		"100.100.100.200:80",
		"[fd00:ec2::254]:80",
		"0.0.0.0:80",
		"0.1.2.3:80",
		"192.0.0.1:80",
		"198.18.0.1:80",
		"240.0.0.1:80",
		"[64:ff9b::127.0.0.1]:80",
		"[64:ff9b::169.254.169.254]:80",
		"[::]:443",
		"224.0.0.1:80",
		"[ff02::1]:443",
		"255.255.255.255:80",
		"not-a-host-port",
		"not-an-ip:80",
	}
	for _, address := range blocked {
		if err := rejectNonPublicAddress("tcp", address, nil); !errors.Is(err, ErrAddressNotPublic) {
			t.Errorf("rejectNonPublicAddress(%q) = %v, want %v", address, err, ErrAddressNotPublic)
		}
	}

	allowed := []string{
		"93.184.216.34:443",
		"[2606:2800:220:1::1]:443",
		"[::ffff:93.184.216.34]:443",
	}
	for _, address := range allowed {
		if err := rejectNonPublicAddress("tcp", address, nil); err != nil {
			t.Errorf("rejectNonPublicAddress(%q) = %v, want nil", address, err)
		}
	}
}

func TestFetchRefusesDirectLoopback(t *testing.T) {
	var hits atomic.Int32
	inner := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer inner.Close()

	_, err := New().Fetch(t.Context(), inner.URL)
	if !errors.Is(err, ErrAddressNotPublic) {
		t.Fatalf("Fetch(%s) = %v, want %v", inner.URL, err, ErrAddressNotPublic)
	}
	if hits.Load() != 0 {
		t.Errorf("loopback server was hit %d times, want 0", hits.Load())
	}
}

func startProxy(t *testing.T, hits *atomic.Int32, hosts chan<- string) {
	t.Helper()
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if hosts != nil {
			hosts <- r.URL.Host
		}
		w.Header().Set("Content-Type", "text/html")
		if _, err := w.Write([]byte("<html><head><title>Bhakti</title></head></html>")); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(proxy.Close)
	for _, name := range []string{"HTTP_PROXY", "HTTPS_PROXY", "http_proxy", "https_proxy"} {
		t.Setenv(name, proxy.URL)
	}
	t.Setenv("NO_PROXY", "")
	t.Setenv("no_proxy", "")
}

func TestFetchReachesAPublicHostThroughTheEnvironmentProxy(t *testing.T) {
	var proxyHits atomic.Int32
	hosts := make(chan string, 1)
	startProxy(t, &proxyHits, hosts)

	page, err := newClient(resolveTo(map[string]string{"numen.example": "93.184.216.34"})).Fetch(t.Context(), "http://numen.example/talks/bhakti")
	if err != nil {
		t.Fatalf("Fetch through the proxy = %v, want nil", err)
	}
	body, err := io.ReadAll(page)
	if err != nil {
		t.Fatal(err)
	}
	if err := page.Close(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "Bhakti") {
		t.Errorf("Fetch body = %q, want the page the proxy served", body)
	}
	if proxyHits.Load() != 1 {
		t.Errorf("proxy was hit %d times, want 1", proxyHits.Load())
	}
	if host := <-hosts; host != "numen.example" {
		t.Errorf("proxy was asked for %q, want numen.example", host)
	}
}

func TestFetchRefusesANonPublicAddressThroughTheEnvironmentProxy(t *testing.T) {
	var proxyHits atomic.Int32
	startProxy(t, &proxyHits, nil)

	targets := []string{
		"http://10.0.0.1/secret",
		"http://169.254.169.254/latest/meta-data",
		"https://[fc00::1]/secret",
		"http://[64:ff9b::127.0.0.1]/secret",
		"http://0.1.2.3/secret",
		"http://192.0.0.1/secret",
		"http://198.18.0.1/secret",
		"http://240.0.0.1/secret",
		"http://100.100.100.200/latest/meta-data",
		"http://[fd00:ec2::254]/latest/meta-data",
	}
	for _, target := range targets {
		_, err := New().Fetch(t.Context(), target)
		if !errors.Is(err, ErrAddressNotPublic) {
			t.Errorf("Fetch(%s) through the proxy = %v, want %v", target, err, ErrAddressNotPublic)
		}
	}
	if proxyHits.Load() != 0 {
		t.Errorf("proxy was hit %d times, want 0", proxyHits.Load())
	}
}

func TestFetchRefusesLoopbackWhenAProxyIsSet(t *testing.T) {
	var proxyHits, innerHits atomic.Int32
	startProxy(t, &proxyHits, nil)
	inner := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		innerHits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer inner.Close()

	_, err := New().Fetch(t.Context(), inner.URL)
	if !errors.Is(err, ErrAddressNotPublic) {
		t.Fatalf("Fetch(%s) = %v, want %v", inner.URL, err, ErrAddressNotPublic)
	}
	if proxyHits.Load() != 0 || innerHits.Load() != 0 {
		t.Errorf("proxy hits = %d, loopback hits = %d, want 0 and 0", proxyHits.Load(), innerHits.Load())
	}
}

func TestGetProxyAddress(t *testing.T) {
	cases := map[string]string{
		"http://proxy.example":      "proxy.example:80",
		"https://proxy.example":     "proxy.example:443",
		"socks5://proxy.example":    "proxy.example:1080",
		"socks5h://proxy.example":   "proxy.example:1080",
		"http://proxy.example:3128": "proxy.example:3128",
		"http://[fd00::1]:3128":     "[fd00::1]:3128",
	}
	for raw, want := range cases {
		proxy, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		if got := getDialAddress(proxy); got != want {
			t.Errorf("getDialAddress(%s) = %q, want %q", raw, got, want)
		}
	}
}

func TestPageFetchRefusesARedirectToLoopback(t *testing.T) {
	var outerHits, innerHits atomic.Int32
	inner := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		innerHits.Add(1)
		w.Header().Set("Content-Type", "text/html")
		body := "<html><head><title>admin</title></head><body><article>" +
			"<p>internal secret token abc123 lives on this local service and should never leave the machine at all.</p>" +
			"</article></body></html>"
		if _, err := w.Write([]byte(body)); err != nil {
			t.Error(err)
		}
	}))
	defer inner.Close()

	pages := New()
	realTransport := pages.client.Transport
	pages.client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host == "public.example" {
			outerHits.Add(1)
			return &http.Response{
				StatusCode: http.StatusFound,
				Status:     "302 Found",
				Header:     http.Header{"Location": []string{inner.URL + "/admin"}},
				Body:       http.NoBody,
				Request:    req,
			}, nil
		}
		return realTransport.RoundTrip(req)
	})

	_, err := download.NewPages(pages).GetText(t.Context(), "https://public.example/x", fetch.PreferredCaptions{})
	if !errors.Is(err, ErrAddressNotPublic) {
		t.Fatalf("GetText through redirect to loopback = %v, want %v", err, ErrAddressNotPublic)
	}
	if outerHits.Load() != 1 {
		t.Errorf("outer redirect hop was hit %d times, want 1", outerHits.Load())
	}
	if innerHits.Load() != 0 {
		t.Errorf("inner loopback server was hit %d times, want 0", innerHits.Load())
	}
}

func startCountingProxy(t *testing.T, proxied, direct *atomic.Int32) *httptest.Server {
	t.Helper()
	var proxy *httptest.Server
	proxy = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Host == "" {
			direct.Add(1)
			w.WriteHeader(http.StatusOK)
			return
		}
		proxied.Add(1)
		http.Redirect(w, r, proxy.URL+"/admin", http.StatusFound)
	}))
	t.Cleanup(proxy.Close)
	return proxy
}

func setProxyEnvironment(t *testing.T, proxy string) {
	t.Helper()
	for _, name := range []string{"HTTP_PROXY", "HTTPS_PROXY", "http_proxy", "https_proxy"} {
		t.Setenv(name, proxy)
	}
	t.Setenv("NO_PROXY", "")
	t.Setenv("no_proxy", "")
}

func TestFetchRefusesTheProxyAddressFetchedDirectly(t *testing.T) {
	var proxied, direct atomic.Int32
	proxy := startCountingProxy(t, &proxied, &direct)
	port := strings.TrimPrefix(proxy.URL, "http://127.0.0.1:")
	cases := map[string]string{
		proxy.URL:           proxy.URL + "/admin",
		"localhost:" + port: "http://localhost:" + port + "/admin",
	}
	for setting, target := range cases {
		setProxyEnvironment(t, setting)
		_, err := New().Fetch(t.Context(), target)
		if !errors.Is(err, ErrAddressNotPublic) {
			t.Errorf("with proxy %s, Fetch(%s) = %v, want %v", setting, target, err, ErrAddressNotPublic)
		}
	}
	if proxied.Load() != 0 || direct.Load() != 0 {
		t.Errorf("proxy hits = %d proxied and %d direct, want 0 and 0", proxied.Load(), direct.Load())
	}
}

func TestFetchRefusesARedirectFromAProxiedPageToTheProxyAddress(t *testing.T) {
	var proxied, direct atomic.Int32
	proxy := startCountingProxy(t, &proxied, &direct)
	setProxyEnvironment(t, proxy.URL)

	_, err := newClient(resolveTo(map[string]string{"numen.example": "93.184.216.34"})).Fetch(t.Context(), "http://numen.example/talks/bhakti")
	if !errors.Is(err, ErrAddressNotPublic) {
		t.Fatalf("Fetch through a redirect to the proxy address = %v, want %v", err, ErrAddressNotPublic)
	}
	if proxied.Load() != 1 {
		t.Errorf("proxied page was asked %d times, want 1", proxied.Load())
	}
	if direct.Load() != 0 {
		t.Errorf("proxy address was reached directly %d times, want 0", direct.Load())
	}
}

func TestGetProxyLetsADirectRequestReachAPublicProxyAddress(t *testing.T) {
	routes := newProxyRoutes(&httpproxy.Config{HTTPProxy: "93.184.216.34:3128", NoProxy: "93.184.216.34"}, resolveTo(nil))
	target, err := url.Parse("http://93.184.216.34:3128/")
	if err != nil {
		t.Fatal(err)
	}
	proxy, err := routes.getProxy(&http.Request{URL: target})
	if proxy != nil || err != nil {
		t.Errorf("getProxy(%s) = (%v, %v), want a direct request", target, proxy, err)
	}
	if !routes.isProxy("93.184.216.34:3128") {
		t.Error("the proxy the environment names is not known as a proxy address")
	}
}

func TestGetProxyChecksTheDestinationAndPreservesProxyErrors(t *testing.T) {
	proxy := &url.URL{Scheme: "http", Host: "proxy.example:3128"}
	failure := errors.New("invalid proxy settings")
	routes := newProxyRoutes(&httpproxy.Config{}, resolveTo(nil))
	routes.getEnvironmentProxy = func(*url.URL) (*url.URL, error) { return nil, failure }
	req := &http.Request{URL: &url.URL{Scheme: "https", Host: "example.com"}}
	if _, err := routes.getProxy(req); !errors.Is(err, failure) {
		t.Errorf("getProxy = %v, want the proxy configuration error", err)
	}
	routes.getEnvironmentProxy = func(*url.URL) (*url.URL, error) { return nil, nil }
	if got, err := routes.getProxy(req); got != nil || err != nil || routes.isProxy("example.com:443") {
		t.Errorf("getProxy for a direct request = %v, %v", got, err)
	}
	routes.addresses[proxy.Host] = struct{}{}
	req.URL.Host = proxy.Host
	if got, err := routes.getProxy(req); got != nil || !errors.Is(err, ErrAddressNotPublic) {
		t.Errorf("getProxy for a direct request to the proxy = %v, %v, want ErrAddressNotPublic", got, err)
	}
	routes.getEnvironmentProxy = func(*url.URL) (*url.URL, error) { return proxy, nil }
	req.URL.Host = "93.184.216.34"
	if got, err := routes.getProxy(req); got != proxy || err != nil {
		t.Errorf("getProxy for a public IP = %v, %v, want %v", got, err, proxy)
	}
	req.URL.Host = "127.0.0.1"
	if got, err := routes.getProxy(req); got != nil || !errors.Is(err, ErrAddressNotPublic) {
		t.Errorf("getProxy for a loopback IP = %v, %v, want ErrAddressNotPublic", got, err)
	}
}

func TestRejectNonPublicAddressPreservesAddressErrors(t *testing.T) {
	err := rejectNonPublicAddress("tcp", "missing-port", nil)
	if _, ok := errors.AsType[*net.AddrError](err); !ok || !errors.Is(err, ErrAddressNotPublic) {
		t.Errorf("missing port = %v, want the address error", err)
	}
	err = rejectNonPublicAddress("tcp", "invalid-ip:443", nil)
	wrapped, ok := err.(interface{ Unwrap() []error })
	if !ok || len(wrapped.Unwrap()) != 2 || !errors.Is(err, ErrAddressNotPublic) {
		t.Errorf("invalid IP = %v, want the underlying parse error", err)
	}
}

func resolveTo(names map[string]string) lookupNetIPFunc {
	return func(_ context.Context, _, host string) ([]netip.Addr, error) {
		raw, ok := names[host]
		if !ok {
			return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
		}
		return []netip.Addr{netip.MustParseAddr(raw)}, nil
	}
}

func TestFetchRefusesAProxiedNameThatResolvesToAPrivateAddress(t *testing.T) {
	var proxyHits atomic.Int32
	startProxy(t, &proxyHits, nil)
	pages := newClient(resolveTo(map[string]string{
		"intranet.example": "10.0.0.5",
		"nat64.example":    "64:ff9b::127.0.0.1",
		"reserved.example": "198.18.0.1",
		"metadata.example": "100.100.100.200",
	}))

	for _, target := range []string{
		"http://intranet.example/admin",
		"http://nat64.example/admin",
		"http://reserved.example/admin",
		"http://metadata.example/latest/meta-data",
	} {
		_, err := pages.Fetch(t.Context(), target)
		if !errors.Is(err, ErrAddressNotPublic) {
			t.Errorf("Fetch(%s) = %v, want %v", target, err, ErrAddressNotPublic)
		}
	}
	if proxyHits.Load() != 0 {
		t.Errorf("proxy was hit %d times, want 0", proxyHits.Load())
	}
}

func TestFetchRefusesUnresolvedLoopbackAndMetadataHostsThroughTheEnvironmentProxy(t *testing.T) {
	var proxyHits atomic.Int32
	startProxy(t, &proxyHits, nil)
	pages := newClient(resolveTo(nil))

	targets := []string{
		"http://metadata/computeMetadata/v1/",
		"http://metadata.google.internal/computeMetadata/v1/",
		"http://METADATA.GOOGLE.INTERNAL./computeMetadata/v1/",
		"http://localhost/admin",
		"http://sub.localhost/admin",
		"http://10.0.0.1./secret",
	}
	for _, target := range targets {
		_, err := pages.Fetch(t.Context(), target)
		if !errors.Is(err, ErrAddressNotPublic) {
			t.Errorf("Fetch(%s) through the proxy = %v, want %v", target, err, ErrAddressNotPublic)
		}
	}
	if proxyHits.Load() != 0 {
		t.Errorf("proxy was hit %d times, want 0", proxyHits.Load())
	}
}

func TestFetchRefusesARedirectFromAProxiedPageToAnUnresolvedMetadataHost(t *testing.T) {
	var proxied atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxied.Add(1)
		http.Redirect(w, r, "http://metadata.google.internal/computeMetadata/v1/", http.StatusFound)
	}))
	t.Cleanup(proxy.Close)
	setProxyEnvironment(t, proxy.URL)
	pages := newClient(resolveTo(map[string]string{"numen.example": "93.184.216.34"}))

	_, err := pages.Fetch(t.Context(), "http://numen.example/talks/bhakti")
	if !errors.Is(err, ErrAddressNotPublic) {
		t.Fatalf("Fetch through a redirect to metadata host = %v, want %v", err, ErrAddressNotPublic)
	}
	if proxied.Load() != 1 {
		t.Errorf("proxy was asked %d times, want 1", proxied.Load())
	}
}

func TestFetchSendsANameThatDoesNotResolveToTheProxy(t *testing.T) {
	var proxyHits atomic.Int32
	hosts := make(chan string, 1)
	startProxy(t, &proxyHits, hosts)

	page, err := newClient(resolveTo(nil)).Fetch(t.Context(), "http://numen.example/talks/bhakti")
	if err != nil {
		t.Fatalf("Fetch of a name that does not resolve here = %v, want nil", err)
	}
	if err := page.Close(); err != nil {
		t.Fatal(err)
	}
	if proxyHits.Load() != 1 {
		t.Errorf("proxy was hit %d times, want 1", proxyHits.Load())
	}
	if host := <-hosts; host != "numen.example" {
		t.Errorf("proxy was asked for %q, want numen.example", host)
	}
}

func TestFetchRefusesARedirectFromAProxiedPageToANameThatResolvesToAPrivateAddress(t *testing.T) {
	var proxied atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxied.Add(1)
		http.Redirect(w, r, "http://intranet.example/admin", http.StatusFound)
	}))
	t.Cleanup(proxy.Close)
	setProxyEnvironment(t, proxy.URL)
	pages := newClient(resolveTo(map[string]string{"numen.example": "93.184.216.34", "intranet.example": "10.0.0.5"}))

	_, err := pages.Fetch(t.Context(), "http://numen.example/talks/bhakti")
	if !errors.Is(err, ErrAddressNotPublic) {
		t.Fatalf("Fetch through a redirect to a private name = %v, want %v", err, ErrAddressNotPublic)
	}
	if proxied.Load() != 1 {
		t.Errorf("proxy was asked %d times, want 1", proxied.Load())
	}
}

func TestParseProxy(t *testing.T) {
	cases := map[string]string{
		"":                          "",
		"%":                         "",
		"//proxy.example":           "http:////proxy.example",
		"proxy.example:3128":        "http://proxy.example:3128",
		"https://proxy.example":     "https://proxy.example",
		"socks5://proxy.example:99": "socks5://proxy.example:99",
	}
	for raw, want := range cases {
		got := ""
		if proxy := parseProxy(raw); proxy != nil {
			got = proxy.String()
		}
		if got != want {
			t.Errorf("parseProxy(%q) = %q, want %q", raw, got, want)
		}
	}
}
