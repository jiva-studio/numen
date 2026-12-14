package publicregistry_test

import (
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/catalog/catalog"
)

const syncReported = `{
  "schema": 1,
  "featured": [],
  "revoked": [],
  "plugins": [
    {
      "id": "org.example.sync",
      "version": "2026.12.11",
      "changelog": [
        { "version": "2026.12.11", "date": "2026-12-10T04:57:21+01:00", "changes": ["read and hash each byte of a big upload once (#3902)", "tell the person when an error stops the sync"] },
        { "version": "2026.12.10", "date": "2026-12-04T23:45:34+01:00", "notes": "Shares a folder with **one** person." },
        { "version": "", "date": "2026-12-01T00:00:00Z", "changes": ["a release without a version"] }
      ],
      "checks": [
        { "id": "license", "status": "pass", "detail": "AGPL-3.0" },
        { "id": "stories", "status": "warn", "detail": "34 of 43 components have no story." },
        { "id": "network", "status": "info", "detail": "Hosts in the code: docs.example.org." },
        { "id": "mutation", "status": "skipped", "detail": "Not measured." },
        { "id": "future", "status": "unknown", "detail": "A check of a later registry." }
      ],
      "quality": {
        "reportedBy": "numen",
        "targets": [
          { "kind": "go", "mutationScore": 82.2, "coverage": 72.6, "measuredAt": "2026-12-14T04:33:31.355Z" },
          { "kind": "ts", "mutationScore": null, "coverage": 93, "measuredAt": null },
          { "kind": "rust", "mutationScore": 50, "coverage": 50, "measuredAt": null }
        ],
        "tests": { "go": 1980, "typescript": 584, "stories": 70 }
      },
      "dependencies": {
        "packages": [
          { "ecosystem": "go", "name": "golang.org/x/crypto", "version": "v0.59.0", "license": "BSD-3-Clause" },
          { "ecosystem": "npm", "name": "@lucide/vue", "version": "1.83.0", "license": null }
        ],
        "indirect": { "go": 5, "npm": 0 }
      },
      "vulnerabilities": [
        { "id": "GO-2026-7051", "url": "https://osv.dev/vulnerability/GO-2026-7051", "summary": "Excessive CPU consumption in IDNA processing", "ecosystem": "Go", "name": "golang.org/x/net", "version": "0.62.0" }
      ],
      "downloads": [
        { "id": "onnxruntime", "kind": "runtime", "version": "1.23.0", "platforms": [
          { "platform": "linux/amd64", "size": 8257032, "sha256": "b6de" },
          { "platform": "darwin/arm64", "size": null, "sha256": "8182" }
        ] }
      ],
      "artifacts": [
        { "name": "sync-linux-amd64.zip", "platform": "linux", "arch": "amd64", "size": 1048576, "sha256": "a1b2", "url": "https://dl.example.org/sync-linux-amd64.zip" },
        { "name": "sync.zip", "platform": "any", "arch": null, "size": 2048, "sha256": null, "url": "https://dl.example.org/sync.zip" }
      ]
    },
    { "id": "org.example.notes", "version": "1.2.0", "checks": [] }
  ]
}`

func createSyncReport() catalog.Report {
	return catalog.Report{
		Releases: []catalog.Release{
			{
				Version: "2026.12.11", Date: "2026-12-10T04:57:21+01:00", Notes: "",
				Changes: []string{"read and hash each byte of a big upload once (#3902)", "tell the person when an error stops the sync"},
			},
			{Version: "2026.12.10", Date: "2026-12-04T23:45:34+01:00", Changes: nil, Notes: "Shares a folder with **one** person."},
		},
		Checks: []catalog.Check{
			{ID: "license", Status: catalog.CheckStatusPass, Detail: "AGPL-3.0"},
			{ID: "stories", Status: catalog.CheckStatusWarn, Detail: "34 of 43 components have no story."},
			{ID: "network", Status: catalog.CheckStatusInfo, Detail: "Hosts in the code: docs.example.org."},
			{ID: "mutation", Status: catalog.CheckStatusSkipped, Detail: "Not measured."},
		},
		Quality: &catalog.Quality{
			IsReportedByAuthor: false, GoTests: 1980, TypeScriptTests: 584, Stories: 70,
			Targets: []catalog.QualityTarget{
				{Kind: catalog.QualityKindGo, MutationScore: new(82.2), Coverage: new(72.6)},
				{Kind: catalog.QualityKindTypeScript, MutationScore: nil, Coverage: new(93.0)},
			},
		},
		Dependencies: &catalog.Dependencies{
			Packages: []catalog.Dependency{
				{Ecosystem: "go", Name: "golang.org/x/crypto", Version: "v0.59.0", License: "BSD-3-Clause"},
				{Ecosystem: "npm", Name: "@lucide/vue", Version: "1.83.0", License: ""},
			},
			IndirectGo: 5, IndirectNPM: 0,
			Vulnerabilities: []catalog.Vulnerability{{
				ID: "GO-2026-7051", URL: "https://osv.dev/vulnerability/GO-2026-7051", Summary: "Excessive CPU consumption in IDNA processing",
				Ecosystem: "Go", Name: "golang.org/x/net", Version: "0.62.0",
			}},
		},
		Downloads: []catalog.Download{{
			ID: "onnxruntime", Kind: "runtime", Version: "1.23.0",
			Platforms: []catalog.DownloadFile{{Platform: "linux/amd64", Size: new(int64(8257032)), SHA256: "b6de"}, {Platform: "darwin/arm64", Size: nil, SHA256: "8182"}},
		}},
		Artifacts: []catalog.Artifact{
			{Name: "sync-linux-amd64.zip", Platform: "linux", Arch: "amd64", Size: 1048576, SHA256: "a1b2", URL: "https://dl.example.org/sync-linux-amd64.zip"},
			{Name: "sync.zip", Platform: "any", Arch: "", Size: 2048, SHA256: "", URL: "https://dl.example.org/sync.zip"},
		},
	}
}

func TestReadSecurityReturnsTheReportOfAPluginOfAnyVersion(t *testing.T) {
	registry := newRegistryServer(t, syncReported)
	now := &clock{at: time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)}
	reader := newReader(registry.server.URL, filepath.Join(t.TempDir(), "registry.json"), now, nil, &failureLog{})

	state := reader.ReadSecurity(t.Context())

	installed := state.ApplyTo(catalog.Entry{ID: "org.example.sync", Version: "2026.12.10"})
	if !reflect.DeepEqual(installed.Report, createSyncReport()) {
		t.Errorf("Sync report = %+v\nwant %+v", installed.Report, createSyncReport())
	}
	notes := state.ApplyTo(catalog.Entry{ID: "org.example.notes", Version: "1.2.0"})
	if notes.Report.Quality != nil || notes.Report.Dependencies != nil || len(notes.Report.Checks) != 0 || len(notes.Report.Releases) != 0 {
		t.Errorf("Notes report = %+v, want nothing measured", notes.Report)
	}
}

func TestAReaderStartedOfflineKnowsTheReportOfTheLastCopy(t *testing.T) {
	registry := newRegistryServer(t, syncReported)
	cachePath := filepath.Join(t.TempDir(), "registry.json")
	now := &clock{at: time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)}
	readCopy(t, registry.server.URL, cachePath, now)
	registry.server.Close()
	now.at = now.at.Add(2 * time.Hour)

	state := newReader(registry.server.URL, cachePath, now, nil, &failureLog{}).ReadSecurity(t.Context())

	offline := state.ApplyTo(catalog.Entry{ID: "org.example.sync", Version: "2026.12.11"})
	if !reflect.DeepEqual(offline.Report, createSyncReport()) {
		t.Errorf("offline Sync report = %+v\nwant %+v", offline.Report, createSyncReport())
	}
}
