package publicregistry_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/catalog/catalog"
	"github.com/jiva-studio/numen/libs/plugin/catalog/catalogtest"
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
      "audit": {
        "version": "2.0.0",
        "status": "pass",
        "auditedAt": "2026-12-05T10:00:00Z",
        "records": [
          {
            "version": "2.0.0",
            "commit": "4f0c2a9",
            "auditedAt": "2026-12-05T10:00:00.250Z",
            "status": "pass",
            "model": "example-model",
            "modelName": "Example Model",
            "summary": "Reads books from the vault and opens no network connection.",
            "coverage": { "filesRead": 12, "filesTotal": 12, "charsRead": 4000, "charsTotal": 5000 },
            "findings": [
              { "severity": "info", "rule": "go-exec", "file": "backend/open.go", "line": 52, "message": "Runs a program.", "explanation": "It runs the pdftotext tool." },
              { "severity": "warning", "file": "manifest.json", "line": null, "message": "Asks to read the vault." }
            ]
          },
          { "version": "1.0.0", "commit": "1a2b3c4", "auditedAt": "2026-11-20T08:00:00Z", "status": "warn", "summary": "Sends book titles to a server.", "findings": [] },
          { "version": "0.9.0", "commit": "0a0b0c0", "auditedAt": "2026-11-01T08:00:00Z", "status": "skipped", "summary": "" }
        ]
      },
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

func (c *clock) Now() time.Time { return c.at }

type failureLog struct {
	mu   sync.Mutex
	errs []error
}

func (l *failureLog) add(err error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.errs = append(l.errs, err)
}

func (l *failureLog) get() []error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.errs)
}

func newReader(url, cachePath string, now *clock, onChange func(), failures *failureLog) *publicregistry.Reader {
	return publicregistry.New(publicregistry.Config{
		URL: url, CachePath: cachePath, TTL: time.Hour, RetryAfter: time.Minute, Client: &http.Client{Timeout: 5 * time.Second},
		Clock: now, OnRevocationsChange: onChange, OnFailure: failures.add,
	})
}

func newCatalog(t *testing.T, reader *publicregistry.Reader, entries ...catalog.Entry) *catalog.Service {
	t.Helper()
	service, err := catalog.NewService(catalog.Config{
		Target:   "desktop.editor",
		Sources:  []catalog.Source{catalogtest.NewFakeSource("local", entries...)},
		Security: reader, InstallDir: "", CacheDir: "",
	})
	if err != nil {
		t.Fatal(err)
	}
	return service
}

func readCopy(t *testing.T, url, cachePath string, now *clock) {
	t.Helper()
	failures := &failureLog{}
	newReader(url, cachePath, now, nil, failures).ReadSecurity(t.Context())
	if errs := failures.get(); len(errs) != 0 {
		t.Fatalf("the first read failed: %v", errs)
	}
}

func TestReadSecurityReturnsTheAuditProvenanceAndRevocationsOfTheRegistry(t *testing.T) {
	registry := newRegistryServer(t, pdfReaderRevoked)
	now := &clock{at: time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)}
	failures := &failureLog{}
	reader := newReader(registry.server.URL, filepath.Join(t.TempDir(), "registry.json"), now, nil, failures)

	state := reader.ReadSecurity(t.Context())

	if errs := failures.get(); len(errs) != 0 {
		t.Fatalf("ReadSecurity failed: %v", errs)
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

// pdfReaderAudits are the audits of PDF Reader that pdfReaderRevoked publishes, newest first; the
// record whose result is unknown is left out.
var pdfReaderAudits = []catalog.Audit{
	{
		Version: "2.0.0", Commit: "4f0c2a9", AuditedAt: time.Date(2026, 12, 5, 10, 0, 0, 250_000_000, time.UTC), Status: catalog.AuditStatusPass,
		Reviewer: "Example Model", Summary: "Reads books from the vault and opens no network connection.", CharsRead: 4000, CharsTotal: 5000,
		Findings: []catalog.AuditFinding{
			{Severity: catalog.AuditSeverityInfo, Rule: "go-exec", File: "backend/open.go", Line: 52, Message: "Runs a program.", Explanation: "It runs the pdftotext tool."},
			{Severity: catalog.AuditSeverityWarning, Rule: "", File: "manifest.json", Line: 0, Message: "Asks to read the vault.", Explanation: ""},
		},
	},
	{
		Version: "1.0.0", Commit: "1a2b3c4", AuditedAt: time.Date(2026, 11, 20, 8, 0, 0, 0, time.UTC), Status: catalog.AuditStatusWarn,
		Reviewer: "", Summary: "Sends book titles to a server.", CharsRead: 0, CharsTotal: 0, Findings: []catalog.AuditFinding{},
	},
}

func TestReadSecurityReturnsTheAuditsOfAPluginOfEveryVersion(t *testing.T) {
	registry := newRegistryServer(t, pdfReaderRevoked)
	now := &clock{at: time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)}
	reader := newReader(registry.server.URL, filepath.Join(t.TempDir(), "registry.json"), now, nil, &failureLog{})

	state := reader.ReadSecurity(t.Context())

	installed := state.ApplyTo(catalog.Entry{ID: "org.example.pdf", Version: "1.0.0"})
	if !reflect.DeepEqual(installed.Audits, pdfReaderAudits) {
		t.Errorf("PDF Reader 1.0.0 audits = %+v\nwant %+v", installed.Audits, pdfReaderAudits)
	}
	if installed.AuditStatus != catalog.AuditStatusWarn || installed.Provenance != nil {
		t.Errorf("PDF Reader 1.0.0 = audit %q, provenance %+v; want the warning of its own audit and no provenance", installed.AuditStatus, installed.Provenance)
	}
	unaudited := state.ApplyTo(catalog.Entry{ID: "org.example.pdf", Version: "3.0.0"})
	if unaudited.AuditStatus != catalog.AuditStatusNone || len(unaudited.Audits) != 2 {
		t.Errorf("PDF Reader 3.0.0 = audit %q, %d audits; want no result and the 2 audits of other versions", unaudited.AuditStatus, len(unaudited.Audits))
	}
	if notes := state.ApplyTo(catalog.Entry{ID: "org.example.notes", Version: "1.2.0"}); notes.Audits != nil {
		t.Errorf("Notes audits = %+v, want none", notes.Audits)
	}
}

func TestReadSecurityDoesNotRequestTheRegistryAgainWithinTheTTL(t *testing.T) {
	registry := newRegistryServer(t, pdfReaderRevoked)
	now := &clock{at: time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)}
	reader := newReader(registry.server.URL, filepath.Join(t.TempDir(), "registry.json"), now, nil, &failureLog{})

	reader.ReadSecurity(t.Context())
	now.at = now.at.Add(59 * time.Minute)
	reader.ReadSecurity(t.Context())
	if got := registry.requests.Load(); got != 1 {
		t.Fatalf("%d requests within the TTL, want 1", got)
	}
	now.at = now.at.Add(2 * time.Minute)
	reader.ReadSecurity(t.Context())
	if got := registry.requests.Load(); got != 2 {
		t.Errorf("%d requests after the TTL, want 2", got)
	}
}

func TestAReaderStartedOfflineKnowsTheRevocationsOfTheLastCopy(t *testing.T) {
	registry := newRegistryServer(t, pdfReaderRevoked)
	cachePath := filepath.Join(t.TempDir(), "registry.json")
	now := &clock{at: time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)}
	readCopy(t, registry.server.URL, cachePath, now)
	registry.server.Close()
	now.at = now.at.Add(48 * time.Hour)

	failures := &failureLog{}
	offline := newReader(registry.server.URL, cachePath, now, nil, failures)
	if reason, ok := offline.FindRevocation("org.example.pdf", "1.0.0"); !ok || reason != "Sends opened books to a third-party server" {
		t.Errorf("FindRevocation before any request = %q, %v", reason, ok)
	}
	state := offline.ReadSecurity(t.Context())
	if len(failures.get()) != 1 {
		t.Fatalf("failures = %v, want the unreachable registry once", failures.get())
	}
	if len(state.Revocations) != 2 || len(state.Published) != 2 {
		t.Errorf("the last copy was not returned: %+v", state)
	}
}

func TestAFailedRequestIsReportedOnceAndNotRepeatedWithinTheRetryInterval(t *testing.T) {
	registry := newRegistryServer(t, nothingRevoked)
	registry.status.Store(http.StatusBadGateway)
	now := &clock{at: time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)}
	failures := &failureLog{}
	reader := newReader(registry.server.URL, filepath.Join(t.TempDir(), "registry.json"), now, nil, failures)

	reader.ReadSecurity(t.Context())
	reader.ReadSecurity(t.Context())

	errs := failures.get()
	if len(errs) != 1 || !errors.Is(errs[0], publicregistry.ErrStatus) {
		t.Fatalf("failures = %v; want ErrStatus once", errs)
	}
	if got := registry.requests.Load(); got != 1 {
		t.Errorf("%d requests, want 1", got)
	}
	now.at = now.at.Add(2 * time.Minute)
	reader.ReadSecurity(t.Context())
	if got := len(failures.get()); got != 2 {
		t.Errorf("%d failures after the retry interval, want 2", got)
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
			failures := &failureLog{}
			reader := newReader(registry.server.URL, filepath.Join(t.TempDir(), "registry.json"), now, nil, failures)
			reader.ReadSecurity(t.Context())
			registry.body.Store(&body)
			now.at = now.at.Add(2 * time.Hour)

			state := reader.ReadSecurity(t.Context())

			if errs := failures.get(); len(errs) != 1 || !errors.Is(errs[0], publicregistry.ErrMalformed) {
				t.Errorf("failures = %v, want ErrMalformed once", errs)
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
	failures := &failureLog{}
	reader := newReader(registry.server.URL, filepath.Join(t.TempDir(), "registry.json"), now, func() { announced.Add(1) }, failures)

	reader.ReadSecurity(t.Context())
	now.at = now.at.Add(2 * time.Hour)
	reader.ReadSecurity(t.Context())
	if got := announced.Load(); got != 0 {
		t.Fatalf("an unchanged list was announced %d times", got)
	}

	changed := pdfReaderRevoked
	registry.body.Store(&changed)
	now.at = now.at.Add(2 * time.Hour)
	reader.ReadSecurity(t.Context())
	if got := announced.Load(); got != 1 {
		t.Errorf("the new revocations were announced %d times, want 1", got)
	}
	if _, ok := reader.FindRevocation("org.example.pdf", "1.0.0"); !ok {
		t.Error("FindRevocation does not see the new revocation")
	}
	if errs := failures.get(); len(errs) != 0 {
		t.Errorf("failures = %v", errs)
	}
}

func TestAnOfflineCatalogCarriesTheLastCopyAndNoSourceError(t *testing.T) {
	registry := newRegistryServer(t, pdfReaderRevoked)
	cachePath := filepath.Join(t.TempDir(), "registry.json")
	now := &clock{at: time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)}
	readCopy(t, registry.server.URL, cachePath, now)
	registry.server.Close()
	now.at = now.at.Add(48 * time.Hour)
	failures := &failureLog{}
	service := newCatalog(t, newReader(registry.server.URL, cachePath, now, nil, failures),
		catalog.Entry{ID: "org.example.pdf", Name: "PDF Reader", Version: "2.0.0", State: catalog.StateInstalled},
		catalog.Entry{ID: "org.example.clipper", Name: "Web Clipper", Version: "3.1.0", State: catalog.StateAvailable})

	listing, err := service.List(t.Context())

	if err != nil || len(listing.Errors) != 0 {
		t.Fatalf("List = %v, source errors %+v; want none", err, listing.Errors)
	}
	if len(failures.get()) != 1 {
		t.Errorf("failures = %v, want the unreachable registry once", failures.get())
	}
	for _, entry := range listing.Entries {
		switch entry.ID {
		case "org.example.pdf":
			if entry.AuditStatus != catalog.AuditStatusPass || entry.Provenance == nil {
				t.Errorf("PDF Reader 2.0.0 = audit %q, provenance %+v; want those of the last copy", entry.AuditStatus, entry.Provenance)
			}
			if !reflect.DeepEqual(entry.Audits, pdfReaderAudits) {
				t.Errorf("PDF Reader audits = %+v; want those of the last copy", entry.Audits)
			}
		case "org.example.clipper":
			if entry.Revocation == nil || entry.Revocation.Reason != "Account of the author was taken over" {
				t.Errorf("Web Clipper revocation = %+v; want that of the last copy", entry.Revocation)
			}
		}
	}
	if _, err := service.PrepareInstall(t.Context(), "org.example.clipper"); !errors.Is(err, catalog.ErrRevoked) {
		t.Errorf("PrepareInstall offline = %v, want the revocation of the last copy", err)
	}
}

func TestACatalogWithoutACopyOfTheRegistryHasNoSecurityStateAndNoSourceError(t *testing.T) {
	unreachable := newRegistryServer(t, pdfReaderRevoked)
	unreachable.server.Close()
	malformed := newRegistryServer(t, `{"schema": 1, "plugins": [`)
	registries := map[string]string{"offline": unreachable.server.URL, "malformed document": malformed.server.URL}
	for name, url := range registries {
		t.Run(name, func(t *testing.T) {
			now := &clock{at: time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)}
			failures := &failureLog{}
			service := newCatalog(t, newReader(url, filepath.Join(t.TempDir(), "registry.json"), now, nil, failures),
				catalog.Entry{ID: "org.example.clipper", Name: "Web Clipper", Version: "3.1.0", State: catalog.StateInstalled})

			listing, err := service.List(t.Context())

			if err != nil || len(listing.Errors) != 0 {
				t.Fatalf("List = %v, source errors %+v; want none", err, listing.Errors)
			}
			if len(failures.get()) != 1 {
				t.Errorf("failures = %v, want the failed read once", failures.get())
			}
			clipper := listing.Entries[0]
			if clipper.Revocation != nil || clipper.AuditStatus != catalog.AuditStatusNone || clipper.Provenance != nil || len(listing.Revocations) != 0 {
				t.Errorf("Web Clipper = %+v, revocations %+v; want no security state", clipper, listing.Revocations)
			}
		})
	}
}

func TestListWithAMalformedRegistryKeepsTheLastCopyWithoutSourceError(t *testing.T) {
	registry := newRegistryServer(t, pdfReaderRevoked)
	cachePath := filepath.Join(t.TempDir(), "registry.json")
	now := &clock{at: time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)}
	readCopy(t, registry.server.URL, cachePath, now)
	broken := `{"schema": 1, "plugins": [`
	registry.body.Store(&broken)
	now.at = now.at.Add(2 * time.Hour)
	service := newCatalog(t, newReader(registry.server.URL, cachePath, now, nil, &failureLog{}),
		catalog.Entry{ID: "org.example.clipper", Name: "Web Clipper", Version: "3.1.0", State: catalog.StateInstalled})

	listing, err := service.List(t.Context())

	if err != nil || len(listing.Errors) != 0 {
		t.Fatalf("List = %v, source errors %+v; want none", err, listing.Errors)
	}
	if clipper := listing.Entries[0]; clipper.Revocation == nil {
		t.Error("Web Clipper lost the revocation of the last copy")
	}
}
