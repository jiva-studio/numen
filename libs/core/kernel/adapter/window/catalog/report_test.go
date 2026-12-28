package catalog_test

import (
	"testing"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	"github.com/jiva-studio/numen/libs/plugin/catalog/catalog"
	"github.com/jiva-studio/numen/libs/plugin/catalog/catalogtest"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"

	windowcatalog "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/catalog"
)

func newReportedHandler(t *testing.T, report catalog.Report) *windowcatalog.Handler {
	t.Helper()
	feed := registryFeed{state: catalog.SecurityState{
		Published: []catalog.PublishedVersion{{
			PluginID: "org.example.sync", Version: "2.0.0", AuditStatus: catalog.AuditStatusNone, Provenance: nil, Audits: nil, Report: report,
		}},
		Revocations: nil,
	}}
	service, err := catalog.NewService(catalog.Config{
		Target:   "desktop.notes",
		Sources:  []catalog.Source{catalogtest.NewFakeSource("local", entry("org.example.sync", catalog.StateInstalled, "sync"))},
		Security: feed, InstallDir: "", CacheDir: "",
	})
	if err != nil {
		t.Fatal(err)
	}
	return windowcatalog.NewHandler(service, func() []manifest.DiscoveredPlugin { return nil }, func(error) {})
}

func getReport(t *testing.T, handler *windowcatalog.Handler, id string) *v1.CatalogReport {
	t.Helper()
	got, err := handler.GetCatalogReport(t.Context(), connect.NewRequest(&v1.GetCatalogReportRequest{Id: id}))
	if err != nil {
		t.Fatal(err)
	}
	return got.Msg.GetReport()
}

func TestTheReportOfAPluginCarriesWhatTheRegistryPublishes(t *testing.T) {
	score, coverage, size := 82.2, 72.6, int64(8257032)
	handler := newReportedHandler(t, catalog.Report{
		Releases: []catalog.Release{{Version: "1.0.0", Date: "2026-12-10T04:57:21+01:00", Changes: []string{"send each file once"}, Notes: ""}},
		Checks:   []catalog.Check{{ID: "stories", Status: catalog.CheckStatusWarn, Detail: "2 of 3 components have no story."}},
		Quality: &catalog.Quality{
			IsReportedByAuthor: true, GoTests: 1980, TypeScriptTests: 584, Stories: 70,
			Targets: []catalog.QualityTarget{{Kind: catalog.QualityKindGo, MutationScore: &score, Coverage: &coverage}, {Kind: catalog.QualityKindAll, MutationScore: nil, Coverage: nil}},
		},
		Dependencies: &catalog.Dependencies{
			Packages:   []catalog.Dependency{{Ecosystem: "go", Name: "golang.org/x/crypto", Version: "v0.59.0", License: "BSD-3-Clause"}},
			IndirectGo: 5, IndirectNPM: 2,
			Vulnerabilities: []catalog.Vulnerability{{
				ID: "GO-2026-7051", URL: "https://osv.dev/vulnerability/GO-2026-7051", Summary: "Excessive CPU use", Ecosystem: "Go", Name: "golang.org/x/net", Version: "0.62.0",
			}},
		},
		Downloads: []catalog.Download{{ID: "onnxruntime", Kind: "runtime", Version: "1.23.0", Platforms: []catalog.DownloadFile{
			{Platform: "linux/amd64", Size: &size, SHA256: "b6de"}, {Platform: "darwin/arm64", Size: nil, SHA256: "8182"},
		}}},
		Artifacts: []catalog.Artifact{{Name: "sync.zip", Platform: "linux", Arch: "amd64", Size: 2048, SHA256: "a1b2", URL: "https://dl.example.org/sync.zip"}},
	})

	report := getReport(t, handler, "org.example.sync")

	release := report.GetReleases()
	if len(release) != 1 || release[0].GetVersion() != "1.0.0" || release[0].GetDate() != "2026-12-10T04:57:21+01:00" || len(release[0].GetChanges()) != 1 {
		t.Errorf("releases = %+v", release)
	}
	if checks := report.GetChecks(); len(checks) != 1 || checks[0].GetId() != "stories" || checks[0].GetStatus() != "warn" || checks[0].GetDetail() != "2 of 3 components have no story." {
		t.Errorf("checks = %+v", checks)
	}
	quality := report.GetQuality()
	targets := quality.GetTargets()
	if !quality.GetIsReportedByAuthor() || quality.GetGoTests() != 1980 || quality.GetTypescriptTests() != 584 || quality.GetStories() != 70 || len(targets) != 2 {
		t.Fatalf("quality = %+v", quality)
	}
	if targets[0].GetKind() != "go" || targets[0].GetMutationScore() != 82.2 || targets[0].GetCoverage() != 72.6 {
		t.Errorf("Go target = %+v", targets[0])
	}
	if targets[1].GetKind() != "" || targets[1].MutationScore != nil || targets[1].Coverage != nil {
		t.Errorf("whole-plugin target = %+v, want no measures", targets[1])
	}
	dependencies := report.GetDependencies()
	if len(dependencies.GetPackages()) != 1 || dependencies.GetPackages()[0].GetLicense() != "BSD-3-Clause" || dependencies.GetIndirectGo() != 5 || dependencies.GetIndirectNpm() != 2 {
		t.Errorf("dependencies = %+v", dependencies)
	}
	if vulnerabilities := dependencies.GetVulnerabilities(); len(vulnerabilities) != 1 || vulnerabilities[0].GetUrl() != "https://osv.dev/vulnerability/GO-2026-7051" {
		t.Errorf("vulnerabilities = %+v", vulnerabilities)
	}
	files := report.GetDownloads()[0].GetPlatforms()
	if len(files) != 2 || files[0].GetSize() != 8257032 || files[1].Size != nil {
		t.Errorf("download files = %+v, want a size only where it is known", files)
	}
	if artifacts := report.GetArtifacts(); len(artifacts) != 1 || artifacts[0].GetUrl() != "https://dl.example.org/sync.zip" || artifacts[0].GetSize() != 2048 {
		t.Errorf("artifacts = %+v", artifacts)
	}
}

func TestAPluginNoSourceListsHasAnEmptyReport(t *testing.T) {
	handler := newReportedHandler(t, catalog.Report{Checks: []catalog.Check{{ID: "license", Status: catalog.CheckStatusPass, Detail: "MIT"}}})

	report := getReport(t, handler, "org.example.gone")

	if len(report.GetChecks()) != 0 || len(report.GetReleases()) != 0 || report.GetQuality() != nil || report.GetDependencies() != nil {
		t.Errorf("report = %+v, want an empty one", report)
	}
}
