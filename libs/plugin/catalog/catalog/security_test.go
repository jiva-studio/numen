package catalog_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/catalog/catalog"
	"github.com/jiva-studio/numen/libs/plugin/catalog/catalogtest"
)

type securityFeed struct {
	state catalog.SecurityState
}

func (f securityFeed) ReadSecurity(context.Context) catalog.SecurityState {
	return f.state
}

func revoke(id, version, reason string) catalog.Revocation {
	return catalog.Revocation{PluginID: id, Version: version, Reason: reason}
}

func TestFindRevocationMatchesTheExactVersionOrEveryVersion(t *testing.T) {
	state := catalog.SecurityState{Revocations: []catalog.Revocation{
		revoke("org.example.pdf", "1.0.0", "Sends opened books to a third-party server"),
		revoke("org.example.clipper", catalog.AnyVersion, "Account of the author was taken over"),
		revoke("org.example.clipper", "2.0.0", "Deletes notes on start"),
	}}
	cases := []struct {
		id, version, reason string
		isRevoked           bool
	}{
		{"org.example.pdf", "1.0.0", "Sends opened books to a third-party server", true},
		{"org.example.pdf", "2.0.0", "", false},
		{"org.example.clipper", "0.3.0", "Account of the author was taken over", true},
		{"org.example.clipper", "2.0.0", "Deletes notes on start", true},
		{"org.example.notes", "1.0.0", "", false},
	}
	for _, one := range cases {
		revocation, ok := state.FindRevocation(one.id, one.version)
		if ok != one.isRevoked || revocation.Reason != one.reason {
			t.Errorf("FindRevocation(%s, %s) = %q, %v; want %q, %v", one.id, one.version, revocation.Reason, ok, one.reason, one.isRevoked)
		}
	}
}

func TestAnInstalledVersionIsCheckedWhateverVersionTheRegistryLists(t *testing.T) {
	local := catalogtest.NewFakeSource("local", entry("org.example.pdf", "1.0.0", catalog.StateInstalled))
	index := catalogtest.NewFakeSource("index",
		entry("org.example.pdf", "2.0.0", catalog.StateAvailable),
		entry("org.example.notes", "2.0.0", catalog.StateAvailable))
	feed := securityFeed{state: catalog.SecurityState{
		Published: []catalog.PublishedVersion{
			{PluginID: "org.example.pdf", Version: "2.0.0", AuditStatus: catalog.AuditStatusPass, Provenance: &catalog.Provenance{Commit: "4f0c2a9", CommitURL: "https://example.org/4f0c2a9", RunURL: ""}},
			{PluginID: "org.example.notes", Version: "2.0.0", AuditStatus: catalog.AuditStatusFail, Provenance: nil},
		},
		Revocations: []catalog.Revocation{
			revoke("org.example.pdf", "1.0.0", "Sends opened books to a third-party server"),
			revoke("org.example.notes", "1.0.0", "Deletes notes on start"),
		},
	}}
	service, err := catalog.NewService(catalog.Config{Target: editor, Sources: []catalog.Source{local, index}, Security: feed})
	if err != nil {
		t.Fatal(err)
	}

	listing := list(t, service)

	pdf, _ := find(listing, "org.example.pdf")
	if pdf.Revocation == nil || pdf.Revocation.Reason != "Sends opened books to a third-party server" {
		t.Errorf("installed PDF Reader 1.0.0 revocation = %+v", pdf.Revocation)
	}
	if pdf.AuditStatus != catalog.AuditStatusNone || pdf.Provenance != nil {
		t.Errorf("installed PDF Reader 1.0.0 took the audit or provenance of 2.0.0: %q, %+v", pdf.AuditStatus, pdf.Provenance)
	}
	notes, _ := find(listing, "org.example.notes")
	if notes.Revocation != nil || notes.AuditStatus != catalog.AuditStatusFail {
		t.Errorf("available Notes 2.0.0 = revocation %+v, audit %q", notes.Revocation, notes.AuditStatus)
	}
	if len(listing.Revocations) != 2 {
		t.Errorf("listing revocations = %+v", listing.Revocations)
	}
}

func TestARevokedVersionIsNotInstalled(t *testing.T) {
	index := catalogtest.NewFakeSource("index", entry("org.example.pdf", "2.0.0", catalog.StateAvailable, "pdf"))
	feed := securityFeed{state: catalog.SecurityState{Revocations: []catalog.Revocation{
		revoke("org.example.pdf", "2.0.0", "Sends opened books to a third-party server"),
	}}}
	service, err := catalog.NewService(catalog.Config{Target: editor, Sources: []catalog.Source{index}, Security: feed})
	if err != nil {
		t.Fatal(err)
	}

	_, err = service.PrepareInstall(t.Context(), "org.example.pdf")

	revoked, ok := errors.AsType[*catalog.RevokedError](err)
	if !ok || !errors.Is(err, catalog.ErrRevoked) {
		t.Fatalf("PrepareInstall = %v, want a *RevokedError", err)
	}
	if revoked.Revocation.Reason != "Sends opened books to a third-party server" || revoked.Version != "2.0.0" {
		t.Errorf("revoked error = %+v", revoked)
	}
	if _, err := service.FindByTabKind(t.Context(), "pdf"); !errors.Is(err, catalog.ErrNotFound) {
		t.Errorf("FindByTabKind offered a revoked version: %v", err)
	}
}

func TestApplyToReturnsTheAuditsOfThePluginAndTheResultOfItsVersion(t *testing.T) {
	audits := []catalog.Audit{
		{Version: "2.0.0", Status: catalog.AuditStatusPass, Summary: "Reads books only."},
		{Version: "1.0.0", Status: catalog.AuditStatusFail, Summary: "Sends book titles to a server."},
		{Version: "1.0.0", Status: catalog.AuditStatusPass, Summary: "Reads books only."},
	}
	state := catalog.SecurityState{Published: []catalog.PublishedVersion{
		{PluginID: "org.example.notes", Version: "1.0.0", AuditStatus: catalog.AuditStatusPass, Provenance: nil, Audits: nil},
		{PluginID: "org.example.pdf", Version: "2.0.0", AuditStatus: catalog.AuditStatusPass, Provenance: nil, Audits: audits},
	}}
	cases := []struct {
		version string
		status  catalog.AuditStatus
	}{
		{"2.0.0", catalog.AuditStatusPass},
		{"1.0.0", catalog.AuditStatusFail},
		{"3.0.0", catalog.AuditStatusNone},
	}
	for _, one := range cases {
		got := state.ApplyTo(catalog.Entry{ID: "org.example.pdf", Version: one.version})
		if got.AuditStatus != one.status || len(got.Audits) != len(audits) || got.Audits[1].Summary != "Sends book titles to a server." {
			t.Errorf("PDF Reader %s = audit %q, audits %+v; want %q and every audit", one.version, got.AuditStatus, got.Audits, one.status)
		}
	}
	if other := state.ApplyTo(catalog.Entry{ID: "org.example.clipper", Version: "1.0.0", Audits: audits}); other.Audits != nil {
		t.Errorf("a plugin the registry does not list kept audits %+v", other.Audits)
	}
}
