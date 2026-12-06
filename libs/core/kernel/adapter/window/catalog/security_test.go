package catalog_test

import (
	"context"
	"testing"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	"github.com/jiva-studio/numen/libs/plugin/catalog/catalog"
	"github.com/jiva-studio/numen/libs/plugin/catalog/catalogtest"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"

	windowcatalog "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/catalog"
)

type registryFeed struct{ state catalog.SecurityState }

func (registryFeed) Name() string { return "registry" }

func (f registryFeed) ReadSecurity(context.Context) (catalog.SecurityState, error) {
	return f.state, nil
}

func TestTheListCarriesTheAuditProvenanceAndRevokedVersionsOfTheRegistry(t *testing.T) {
	feed := registryFeed{state: catalog.SecurityState{
		Published: []catalog.PublishedVersion{{
			PluginID: "org.example.pdf", Version: "1.0.0", AuditStatus: catalog.AuditStatusWarn,
			Provenance: &catalog.Provenance{Commit: "4f0c2a9", CommitURL: "https://example.org/commit/4f0c2a9", RunURL: "https://example.org/run/7"},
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
	revoked := got.Msg.GetRevocations()
	if len(revoked) != 1 || revoked[0].GetId() != "org.example.clipper" || revoked[0].GetVersion() != "*" || revoked[0].GetReason() != "Account of the author was taken over" {
		t.Errorf("revocations = %+v", revoked)
	}
}
