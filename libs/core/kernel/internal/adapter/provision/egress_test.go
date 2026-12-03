package provision

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

func TestRefusePrivateAddress(t *testing.T) {
	for _, address := range []string{
		"127.0.0.1", "10.1.2.3", "172.16.0.9", "192.168.1.1", "169.254.169.254", "0.0.0.0", "::1", "fe80::1", "fd00::1", "::ffff:127.0.0.1", "224.0.0.1",
	} {
		ip := netip.MustParseAddr(address)
		if !isPrivateAddress(ip) {
			t.Errorf("%s was taken for a public address", address)
		}
	}
	for _, address := range []string{"93.184.216.34", "8.8.8.8", "2606:4700:4700::1111"} {
		if isPrivateAddress(netip.MustParseAddr(address)) {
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
