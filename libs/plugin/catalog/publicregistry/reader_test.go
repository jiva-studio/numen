package publicregistry_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/catalog/catalog"
	"github.com/jiva-studio/numen/libs/plugin/catalog/publicregistry"
)

const pdfReaderRevoked = `{
  "schema": 1,
  "generatedAt": "2026-12-06T00:00:00.000Z",
  "featured": [],
  "revoked": [
    { "id": "org.example.pdf", "version": "1.0.0", "reason": "Sends opened books to a third-party server" },
    { "id": "org.example.clipper", "version": "*", "reason": "Account of the author was taken over" }
  ],
  "plugins": [
    {
      "id": "org.example.pdf",
      "version": "2.0.0",
      "audit": { "version": "2.0.0", "status": "pass", "auditedAt": "2026-12-05T10:00:00Z" },
      "provenance": {
        "commit": "4f0c2a9",
        "commitUrl": "https://github.com/example/pdf/commit/4f0c2a9",
        "runUrl": "https://github.com/example/pdf/actions/runs/7",
        "signerUri": "https://github.com/jiva-studio/numen/.github/workflows/plugin-build.yml@refs/tags/plugin-builder-v1"
      },
      "isRevoked": false
    },
    { "id": "org.example.notes", "version": "1.2.0", "audit": null, "provenance": null, "isRevoked": false }
  ]
}`

const nothingRevoked = `{ "schema": 1, "featured": [], "revoked": [], "plugins": [] }`

type registryServer struct {
	server   *httptest.Server
	body     atomic.Pointer[string]
	status   atomic.Int32
	requests atomic.Int32
}

func newRegistryServer(t *testing.T, body string) *registryServer {
	t.Helper()
	r := &registryServer{}
	r.body.Store(&body)
	r.status.Store(http.StatusOK)
	r.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		r.requests.Add(1)
		w.WriteHeader(int(r.status.Load()))
		if _, err := w.Write([]byte(*r.body.Load())); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(r.server.Close)
	return r
}

type clock struct{ at time.Time }

func (c *clock) now() time.Time { return c.at }

func newReader(url, cachePath string, now *clock, onChange func()) *publicregistry.Reader {
	return publicregistry.New(publicregistry.Config{
		URL: url, CachePath: cachePath, TTL: time.Hour, RetryAfter: time.Minute, Timeout: 5 * time.Second,
		Now: now.now, OnRevocationsChange: onChange,
	})
}

func TestReadSecurityReturnsTheAuditProvenanceAndRevocationsOfTheRegistry(t *testing.T) {
	registry := newRegistryServer(t, pdfReaderRevoked)
	now := &clock{at: time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)}
	reader := newReader(registry.server.URL, filepath.Join(t.TempDir(), "registry.json"), now, nil)

	state, err := reader.ReadSecurity(t.Context())
	if err != nil {
		t.Fatalf("ReadSecurity: %v", err)
	}

	if len(state.Revocations) != 2 {
		t.Fatalf("revocations = %+v, want 2", state.Revocations)
	}
	pdf := state.ApplyTo(catalog.Entry{ID: "org.example.pdf", Version: "2.0.0"})
	if pdf.AuditStatus != catalog.AuditStatusPass || pdf.Revocation != nil {
		t.Errorf("PDF Reader 2.0.0 = audit %q, revocation %+v; want pass and none", pdf.AuditStatus, pdf.Revocation)
	}
	if pdf.Provenance == nil || pdf.Provenance.Commit != "4f0c2a9" || pdf.Provenance.RunURL != "https://github.com/example/pdf/actions/runs/7" {
		t.Errorf("PDF Reader 2.0.0 provenance = %+v", pdf.Provenance)
	}
	notes := state.ApplyTo(catalog.Entry{ID: "org.example.notes", Version: "1.2.0"})
	if notes.AuditStatus != catalog.AuditStatusNone || notes.Provenance != nil {
		t.Errorf("an unaudited plugin = audit %q, provenance %+v", notes.AuditStatus, notes.Provenance)
	}
}

func TestReadSecurityDoesNotRequestTheRegistryAgainWithinTheTTL(t *testing.T) {
	registry := newRegistryServer(t, pdfReaderRevoked)
	now := &clock{at: time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)}
	reader := newReader(registry.server.URL, filepath.Join(t.TempDir(), "registry.json"), now, nil)

	if _, err := reader.ReadSecurity(t.Context()); err != nil {
		t.Fatal(err)
	}
	now.at = now.at.Add(59 * time.Minute)
	if _, err := reader.ReadSecurity(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := registry.requests.Load(); got != 1 {
		t.Fatalf("%d requests within the TTL, want 1", got)
	}
	now.at = now.at.Add(2 * time.Minute)
	if _, err := reader.ReadSecurity(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := registry.requests.Load(); got != 2 {
		t.Errorf("%d requests after the TTL, want 2", got)
	}
}

func TestAReaderStartedOfflineKnowsTheRevocationsOfTheLastCopy(t *testing.T) {
	registry := newRegistryServer(t, pdfReaderRevoked)
	cachePath := filepath.Join(t.TempDir(), "registry.json")
	now := &clock{at: time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)}
	if _, err := newReader(registry.server.URL, cachePath, now, nil).ReadSecurity(t.Context()); err != nil {
		t.Fatal(err)
	}
	registry.server.Close()
	now.at = now.at.Add(48 * time.Hour)

	offline := newReader(registry.server.URL, cachePath, now, nil)
	if reason, ok := offline.FindRevocation("org.example.pdf", "1.0.0"); !ok || reason != "Sends opened books to a third-party server" {
		t.Errorf("FindRevocation before any request = %q, %v", reason, ok)
	}
	state, err := offline.ReadSecurity(t.Context())
	if err == nil {
		t.Fatal("an unreachable registry reported no error")
	}
	if len(state.Revocations) != 2 || len(state.Published) != 2 {
		t.Errorf("the last copy was not returned: %+v", state)
	}
}

func TestAFailedRequestIsNotRepeatedWithinTheRetryInterval(t *testing.T) {
	registry := newRegistryServer(t, nothingRevoked)
	registry.status.Store(http.StatusBadGateway)
	now := &clock{at: time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)}
	reader := newReader(registry.server.URL, filepath.Join(t.TempDir(), "registry.json"), now, nil)

	_, first := reader.ReadSecurity(t.Context())
	_, second := reader.ReadSecurity(t.Context())

	if !errors.Is(first, publicregistry.ErrStatus) || !errors.Is(second, publicregistry.ErrStatus) {
		t.Fatalf("errors = %v, %v; want ErrStatus twice", first, second)
	}
	if got := registry.requests.Load(); got != 1 {
		t.Errorf("%d requests, want 1", got)
	}
}

func TestAMalformedRegistryKeepsTheLastCopy(t *testing.T) {
	documents := map[string]string{
		"not JSON":             `{"schema": 1, "plugins": [`,
		"another schema":       `{"schema": 2, "featured": [], "revoked": [], "plugins": []}`,
		"no revoked list":      `{"schema": 1, "featured": [], "plugins": []}`,
		"revocation no reason": `{"schema": 1, "featured": [], "revoked": [{"id": "org.example.pdf", "version": "*", "reason": ""}], "plugins": []}`,
	}
	for name, body := range documents {
		t.Run(name, func(t *testing.T) {
			registry := newRegistryServer(t, pdfReaderRevoked)
			now := &clock{at: time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)}
			reader := newReader(registry.server.URL, filepath.Join(t.TempDir(), "registry.json"), now, nil)
			if _, err := reader.ReadSecurity(t.Context()); err != nil {
				t.Fatal(err)
			}
			registry.body.Store(&body)
			now.at = now.at.Add(2 * time.Hour)

			state, err := reader.ReadSecurity(t.Context())

			if !errors.Is(err, publicregistry.ErrMalformed) {
				t.Errorf("err = %v, want ErrMalformed", err)
			}
			if len(state.Revocations) != 2 {
				t.Errorf("the last copy was not kept: %+v", state.Revocations)
			}
			if _, ok := reader.FindRevocation("org.example.clipper", "3.1.0"); !ok {
				t.Error("the revocation of the last copy was dropped")
			}
		})
	}
}

func TestANewRevocationIsAnnounced(t *testing.T) {
	registry := newRegistryServer(t, nothingRevoked)
	now := &clock{at: time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)}
	var announced atomic.Int32
	reader := newReader(registry.server.URL, filepath.Join(t.TempDir(), "registry.json"), now, func() { announced.Add(1) })

	if _, err := reader.ReadSecurity(t.Context()); err != nil {
		t.Fatal(err)
	}
	now.at = now.at.Add(2 * time.Hour)
	if _, err := reader.ReadSecurity(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := announced.Load(); got != 0 {
		t.Fatalf("an unchanged list was announced %d times", got)
	}

	changed := pdfReaderRevoked
	registry.body.Store(&changed)
	now.at = now.at.Add(2 * time.Hour)
	if _, err := reader.ReadSecurity(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := announced.Load(); got != 1 {
		t.Errorf("the new revocations were announced %d times, want 1", got)
	}
	if _, ok := reader.FindRevocation("org.example.pdf", "1.0.0"); !ok {
		t.Error("FindRevocation does not see the new revocation")
	}
}
