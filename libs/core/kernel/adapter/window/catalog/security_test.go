package catalog_test

import (
	"context"
	"testing"
	"time"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	"github.com/jiva-studio/numen/libs/plugin/catalog/catalog"
	"github.com/jiva-studio/numen/libs/plugin/catalog/catalogtest"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"

	windowcatalog "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/catalog"
)

type registryFeed struct{ state catalog.SecurityState }

func (f registryFeed) ReadSecurity(context.Context) catalog.SecurityState {
	return f.state
}

func TestTheListCarriesTheAuditProvenanceAndRevokedVersionsOfTheRegistry(t *testing.T) {
	feed := registryFeed{state: catalog.SecurityState{
		Published: []catalog.PublishedVersion{{
			PluginID: "org.example.pdf", Version: "1.0.0", AuditStatus: catalog.AuditStatusWarn,
			Provenance: &catalog.Provenance{Commit: "4f0c2a9", CommitURL: "https://example.org/commit/4f0c2a9", RunURL: "https://example.org/run/7"},
			Audits: []catalog.Audit{{
				Version: "1.0.0", Commit: "4f0c2a9", AuditedAt: time.Date(2026, 12, 5, 10, 0, 0, 250_000_000, time.UTC), Status: catalog.AuditStatusWarn,
				Reviewer: "Example Model", Summary: "Sends book titles to a server.", CharsRead: 4000, CharsTotal: 5000,
				Findings: []catalog.AuditFinding{{Severity: catalog.AuditSeverityWarning, Rule: "network", File: "backend/send.go", Line: 12, Message: "Posts titles.", Explanation: "The address is fixed."}},
			}},
		}},
		Revocations: []catalog.Revocation{{PluginID: "org.example.clipper", Version: catalog.AnyVersion, Reason: "Account of the author was taken over"}},
	}}
	service, err := catalog.NewService(catalog.Config{
		Target:   "desktop.editor",
		Sources:  []catalog.Source{catalogtest.NewFakeSource("local", entry("org.example.pdf", catalog.StateInstalled, "pdf"))},
		Security: feed, InstallDir: "", CacheDir: "",
	})
	if err != nil {
		t.Fatal(err)
	}
	handler := windowcatalog.NewHandler(service, func() []manifest.DiscoveredPlugin { return nil })

	got, err := handler.ListCatalog(t.Context(), connect.NewRequest(&v1.ListCatalogRequest{}))

	if err != nil {
		t.Fatal(err)
	}
	pdf := got.Msg.GetEntries()[0]
	if pdf.GetAuditStatus() != "warn" || pdf.GetProvenance().GetCommitUrl() != "https://example.org/commit/4f0c2a9" || pdf.GetProvenance().GetRunUrl() != "https://example.org/run/7" {
		t.Errorf("PDF Reader = audit %q, provenance %+v", pdf.GetAuditStatus(), pdf.GetProvenance())
	}
	audits := pdf.GetAudits()
	if len(audits) != 1 {
		t.Fatalf("PDF Reader audits = %+v, want 1", audits)
	}
	audit := audits[0]
	if audit.GetVersion() != "1.0.0" || audit.GetCommit() != "4f0c2a9" || audit.GetAuditedAt() != "2026-12-05T10:00:00Z" || audit.GetStatus() != "warn" ||
		audit.GetReviewer() != "Example Model" || audit.GetSummary() != "Sends book titles to a server." || audit.GetCharsRead() != 4000 || audit.GetCharsTotal() != 5000 {
		t.Errorf("PDF Reader audit = %+v", audit)
	}
	finding := audit.GetFindings()
	if len(finding) != 1 || finding[0].GetSeverity() != "warning" || finding[0].GetRule() != "network" || finding[0].GetFile() != "backend/send.go" ||
		finding[0].GetLine() != 12 || finding[0].GetMessage() != "Posts titles." || finding[0].GetExplanation() != "The address is fixed." {
		t.Errorf("PDF Reader findings = %+v", finding)
	}
	revoked := got.Msg.GetRevocations()
	if len(revoked) != 1 || revoked[0].GetId() != "org.example.clipper" || revoked[0].GetVersion() != "*" || revoked[0].GetReason() != "Account of the author was taken over" {
		t.Errorf("revocations = %+v", revoked)
	}
}
