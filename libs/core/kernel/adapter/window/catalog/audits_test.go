package catalog_test

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	"github.com/jiva-studio/numen/libs/plugin/catalog/catalog"
	"github.com/jiva-studio/numen/libs/plugin/catalog/catalogtest"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"

	windowcatalog "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/catalog"
)

func newAuditedHandler(t *testing.T, audits []catalog.Audit) *windowcatalog.Handler {
	t.Helper()
	feed := registryFeed{state: catalog.SecurityState{
		Published:   []catalog.PublishedVersion{{PluginID: "org.example.pdf", Version: "1.0.0", AuditStatus: catalog.AuditStatusWarn, Provenance: nil, Audits: audits}},
		Revocations: nil,
	}}
	service, err := catalog.NewService(catalog.Config{
		Target:   "desktop.notes",
		Sources:  []catalog.Source{catalogtest.NewFakeSource("local", entry("org.example.pdf", catalog.StateInstalled, "pdf"))},
		Security: feed, InstallDir: "", CacheDir: "",
	})
	if err != nil {
		t.Fatal(err)
	}
	return windowcatalog.NewHandler(service, func() []manifest.DiscoveredPlugin { return nil }, func(error) {})
}

func createAudits(count int) []catalog.Audit {
	audits := make([]catalog.Audit, 0, count)
	for i := range count {
		audits = append(audits, catalog.Audit{
			Version: fmt.Sprintf("1.0.%d", count-i), Commit: "4f0c2a9", AuditedAt: time.Time{}, Status: catalog.AuditStatusPass,
			Reviewer: "", Summary: "", CharsRead: 0, CharsTotal: 0, Findings: nil,
		})
	}
	return audits
}

func listAudits(t *testing.T, handler *windowcatalog.Handler, size int32, token string) *v1.ListCatalogAuditsResponse {
	t.Helper()
	got, err := handler.ListCatalogAudits(t.Context(), connect.NewRequest(&v1.ListCatalogAuditsRequest{Id: "org.example.pdf", PageSize: size, PageToken: token}))
	if err != nil {
		t.Fatal(err)
	}
	return got.Msg
}

func TestTheAuditsOfAPluginCarryWhatTheRegistryPublishes(t *testing.T) {
	handler := newAuditedHandler(t, []catalog.Audit{{
		Version: "1.0.0", Commit: "4f0c2a9", AuditedAt: time.Date(2026, 12, 5, 10, 0, 0, 250_000_000, time.UTC), Status: catalog.AuditStatusWarn,
		Reviewer: "Example Model", Summary: "Sends book titles to a server.", CharsRead: 4000, CharsTotal: 5000,
		Findings: []catalog.AuditFinding{{Severity: catalog.AuditSeverityWarning, Rule: "network", File: "backend/send.go", Line: 12, Message: "Posts titles.", Explanation: "The address is fixed."}},
	}})

	got := listAudits(t, handler, 0, "")

	audits := got.GetAudits()
	if len(audits) != 1 || got.GetNextPageToken() != "" {
		t.Fatalf("audits = %+v, next %q; want 1 and no next page", audits, got.GetNextPageToken())
	}
	audit := audits[0]
	if audit.GetVersion() != "1.0.0" || audit.GetCommit() != "4f0c2a9" || audit.GetAuditedAt() != "2026-12-05T10:00:00Z" || audit.GetStatus() != "warn" ||
		audit.GetReviewer() != "Example Model" || audit.GetSummary() != "Sends book titles to a server." || audit.GetCharsRead() != 4000 || audit.GetCharsTotal() != 5000 {
		t.Errorf("audit = %+v", audit)
	}
	finding := audit.GetFindings()
	if len(finding) != 1 || finding[0].GetSeverity() != "warning" || finding[0].GetRule() != "network" || finding[0].GetFile() != "backend/send.go" ||
		finding[0].GetLine() != 12 || finding[0].GetMessage() != "Posts titles." || finding[0].GetExplanation() != "The address is fixed." {
		t.Errorf("findings = %+v", finding)
	}
}

func TestTheAuditsOfAPluginAreReadPageByPage(t *testing.T) {
	handler := newAuditedHandler(t, createAudits(45))
	var versions []string
	token := ""
	for range 3 {
		page := listAudits(t, handler, 0, token)
		for _, one := range page.GetAudits() {
			versions = append(versions, one.GetVersion())
		}
		token = page.GetNextPageToken()
	}
	if token != "" {
		t.Errorf("next page token after the last page = %q, want empty", token)
	}
	if len(versions) != 45 || versions[0] != "1.0.45" || versions[20] != "1.0.25" || versions[44] != "1.0.1" {
		t.Errorf("versions = %v, want 1.0.45 down to 1.0.1", versions)
	}
}

func TestThePageSizeOfAuditsIsCappedAtAHundred(t *testing.T) {
	handler := newAuditedHandler(t, createAudits(120))

	for size, want := range map[int32]int{5: 5, 1000: 100} {
		if got := len(listAudits(t, handler, size, "").GetAudits()); got != want {
			t.Errorf("a page of size %d holds %d audits, want %d", size, got, want)
		}
	}
}

func TestAPageTokenNoPageGaveIsRefused(t *testing.T) {
	handler := newAuditedHandler(t, createAudits(3))

	for _, token := range []string{"x", "0", "-1", "4"} {
		_, err := handler.ListCatalogAudits(t.Context(), connect.NewRequest(&v1.ListCatalogAuditsRequest{Id: "org.example.pdf", PageSize: 0, PageToken: token}))
		if connectErr, ok := errors.AsType[*connect.Error](err); !ok || connectErr.Code() != connect.CodeInvalidArgument {
			t.Errorf("token %q: err = %v, want invalid argument", token, err)
		}
	}
}

func TestAPluginNoSourceListsHasNoAudits(t *testing.T) {
	handler := newAuditedHandler(t, createAudits(3))

	got, err := handler.ListCatalogAudits(t.Context(), connect.NewRequest(&v1.ListCatalogAuditsRequest{Id: "org.example.gone", PageSize: 0, PageToken: ""}))

	if err != nil {
		t.Fatal(err)
	}
	if len(got.Msg.GetAudits()) != 0 || got.Msg.GetNextPageToken() != "" {
		t.Errorf("answer = %+v, want no audits", got.Msg)
	}
}
