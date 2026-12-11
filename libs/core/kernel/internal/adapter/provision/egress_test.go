package provision

import (
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
)

func TestRefusePrivateAddress(t *testing.T) {
	for _, address := range []string{
		"127.0.0.1", "10.1.2.3", "172.16.0.9", "192.168.1.1", "169.254.169.254", "0.0.0.0", "::1", "fe80::1", "fd00::1", "::ffff:127.0.0.1", "224.0.0.1",
	} {
		if refusePrivateAddress("", net.JoinHostPort(address, "443"), nil) == nil {
			t.Errorf("%s was taken for a public address", address)
		}
	}
	for _, address := range []string{"93.184.216.34", "8.8.8.8", "2606:4700:4700::1111"} {
		if refusePrivateAddress("", net.JoinHostPort(address, "443"), nil) != nil {
			t.Errorf("%s was taken for a private address", address)
		}
	}
}

func TestTheClientDoesNotConnectToALoopbackServer(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if _, err := w.Write([]byte("secret")); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()

	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	answer, err := newClient().Do(request)
	if err == nil {
		if closeErr := answer.Body.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	}

	if !errors.Is(err, ErrPrivateAddress) {
		t.Fatalf("error = %v, want %v", err, ErrPrivateAddress)
	}
}

func TestADownloadAboveTheLimitIsRefused(t *testing.T) {
	data := []byte(strings.Repeat("w", 100))
	for name, serve := range map[string]http.HandlerFunc{
		"a known length": func(w http.ResponseWriter, _ *http.Request) {
			if _, err := w.Write(data); err != nil {
				t.Error(err)
			}
		},
		"an unknown length": func(w http.ResponseWriter, _ *http.Request) {
			for _, chunk := range [][]byte{data[:40], data[40:]} {
				if _, err := w.Write(chunk); err != nil {
					t.Error(err)
				}
				if err := http.NewResponseController(w).Flush(); err != nil {
					t.Error(err)
				}
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewTLSServer(serve)
			defer server.Close()
			provisioner := newTestProvisioner(t, false)
			provisioner.cfg.Client = server.Client()
			provisioner.cfg.MaxBytes = 50
			req := newModelRequirement(server.URL+"/w.bin", data)

			_, err := provisioner.Provision(t.Context(), req, nil)

			if !errors.Is(err, ErrTooLarge) {
				t.Fatalf("error = %v, want %v", err, ErrTooLarge)
			}
		})
	}
}

func TestALimitReaderPassesWhatFitsAndFailsTheRest(t *testing.T) {
	fits, err := io.ReadAll(&limitReader{body: strings.NewReader("abcd"), left: 4, limit: 4})
	if err != nil || string(fits) != "abcd" {
		t.Fatalf("read %q, %v", fits, err)
	}
	_, err = io.ReadAll(&limitReader{body: strings.NewReader("abcde"), left: 4, limit: 4})
	if !errors.Is(err, ErrTooLarge) {
		t.Fatalf("error = %v, want %v", err, ErrTooLarge)
	}
}

func newFakeProxy(t *testing.T, handle http.HandlerFunc) *url.URL {
	t.Helper()
	server := httptest.NewServer(handle)
	t.Cleanup(server.Close)
	address, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	return address
}

func proxyForNames(proxy *url.URL, names ...string) func(*http.Request) (*url.URL, error) {
	return func(request *http.Request) (*url.URL, error) {
		if slices.Contains(names, request.URL.Hostname()) {
			return proxy, nil
		}
		return nil, nil
	}
}

func doGet(t *testing.T, client *http.Client, address string) error {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, address, nil)
	if err != nil {
		t.Fatal(err)
	}
	answer, err := client.Do(request)
	if err == nil {
		if closeErr := answer.Body.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	}
	return err
}

func TestADownloadGoesThroughTheConfiguredProxy(t *testing.T) {
	var method, host string
	proxy := newFakeProxy(t, func(w http.ResponseWriter, r *http.Request) {
		method, host = r.Method, r.Host
		w.WriteHeader(http.StatusBadGateway)
	})
	client := newClientWithProxy(proxyForNames(proxy, "models.example.test"))

	err := doGet(t, client, "https://models.example.test/m.bin")

	if err == nil || errors.Is(err, ErrPrivateAddress) {
		t.Fatalf("error = %v, want a proxy failure", err)
	}
	if method != http.MethodConnect || host != "models.example.test:443" {
		t.Errorf("the proxy saw %s %s, want CONNECT models.example.test:443", method, host)
	}
}

func TestAProxyOnLoopbackIsReachedButALiteralPrivateTargetIsRefused(t *testing.T) {
	var seen int
	proxy := newFakeProxy(t, func(w http.ResponseWriter, _ *http.Request) {
		seen++
		w.WriteHeader(http.StatusBadGateway)
	})
	client := newClientWithProxy(proxyForNames(proxy, "models.example.test", "10.0.0.5", "localhost", "metadata", "metadata.google.internal"))

	for _, target := range []string{
		"https://10.0.0.5/m.bin",
		"https://localhost/m.bin",
		"https://metadata/m.bin",
		"https://metadata.google.internal/m.bin",
	} {
		if err := doGet(t, client, target); !errors.Is(err, ErrPrivateAddress) {
			t.Errorf("%s: error = %v, want %v", target, err, ErrPrivateAddress)
		}
	}
	if seen != 0 {
		t.Fatalf("the proxy got %d requests for a forbidden host", seen)
	}
	if err := doGet(t, client, "https://models.example.test/m.bin"); err == nil || errors.Is(err, ErrPrivateAddress) {
		t.Errorf("error = %v, want a proxy failure", err)
	}
	if seen != 1 {
		t.Errorf("the proxy got %d requests for the public host, want 1", seen)
	}
}

func TestRefuseLiteralHost(t *testing.T) {
	tests := []struct {
		target  string
		refused bool
	}{
		{"https://localhost/", true},
		{"https://LOCALHOST/", true},
		{"https://localhost./", true},
		{"https://LocalHost./", true},
		{"https://foo.localhost/", true},
		{"https://foo.LOCALHOST./", true},
		{"https://127.0.0.1/", true},
		{"https://[::1]/", true},
		{"https://[fe80::1%25eth0]/", true},
		{"https://[::ffff:10.0.0.5]/", true},
		{"https://10.0.0.5/", true},
		{"https://metadata/", true},
		{"https://metadata./", true},
		{"https://metadata.google.internal/", true},
		{"https://metadata.google.internal./", true},
		{"https://100.100.100.200/", true},
		{"https://[fd00:ec2::254]/", true},
		{"https://[64:ff9b::127.0.0.1]/", true},
		{"https://0.1.2.3/", true},
		{"https://192.0.0.1/", true},
		{"https://198.18.0.1/", true},
		{"https://240.0.0.1/", true},
		{"https://example.test/", false},
		{"https://metadata.example.test/", false},
		{"https://notlocalhost/", false},
		{"https://localhost.example.test/", false},
		{"https://[2001:4860:4860::8888]/", false},
	}
	for _, test := range tests {
		u, err := url.Parse(test.target)
		if err != nil {
			t.Fatalf("%s: %v", test.target, err)
		}
		err = refuseLiteralHost(u.Hostname())
		if test.refused != errors.Is(err, ErrPrivateAddress) {
			t.Errorf("%s: error = %v, refused want %v", test.target, err, test.refused)
		}
	}
}

func TestADirectConnectionToALoopbackServerIsStillRefused(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer server.Close()
	client := newClientWithProxy(func(*http.Request) (*url.URL, error) { return nil, nil })

	if err := doGet(t, client, server.URL); !errors.Is(err, ErrPrivateAddress) {
		t.Fatalf("error = %v, want %v", err, ErrPrivateAddress)
	}
}

func TestARedirectToAPrivateAddressIsRefused(t *testing.T) {
	proxy := newFakeProxy(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://127.0.0.1:9/m.bin", http.StatusFound)
	})
	client := newClientWithProxy(proxyForNames(proxy, "models.example.test"))

	err := doGet(t, client, "http://models.example.test/m.bin")

	if !errors.Is(err, ErrPrivateAddress) {
		t.Fatalf("error = %v, want %v", err, ErrPrivateAddress)
	}
}

func TestARedirectThroughAProxyToALiteralPrivateAddressIsRefused(t *testing.T) {
	var seen int
	proxy := newFakeProxy(t, func(w http.ResponseWriter, r *http.Request) {
		seen++
		http.Redirect(w, r, "https://192.168.1.1/m.bin", http.StatusFound)
	})
	client := newClientWithProxy(proxyForNames(proxy, "models.example.test", "192.168.1.1"))

	err := doGet(t, client, "http://models.example.test/m.bin")

	if !errors.Is(err, ErrPrivateAddress) || seen != 1 {
		t.Fatalf("error = %v after %d proxy requests, want %v after 1", err, seen, ErrPrivateAddress)
	}
}
