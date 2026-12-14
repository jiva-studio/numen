package publicregistry

import (
	"github.com/jiva-studio/numen/libs/plugin/catalog/catalog"
)

type release struct {
	Version string   `json:"version"`
	Date    string   `json:"date"`
	Changes []string `json:"changes"`
	Notes   *string  `json:"notes"`
}

type check struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Detail string `json:"detail"`
}

type quality struct {
	ReportedBy string          `json:"reportedBy"`
	Targets    []qualityTarget `json:"targets"`
	Tests      testCounts      `json:"tests"`
}

type qualityTarget struct {
	Kind          *string  `json:"kind"`
	MutationScore *float64 `json:"mutationScore"`
	Coverage      *float64 `json:"coverage"`
}

type testCounts struct {
	Go         int `json:"go"`
	TypeScript int `json:"typescript"`
	Stories    int `json:"stories"`
}

type dependencies struct {
	Packages []dependency   `json:"packages"`
	Indirect indirectCounts   `json:"indirect"`
}

type dependency struct {
	Ecosystem string  `json:"ecosystem"`
	Name      string  `json:"name"`
	Version   string  `json:"version"`
	License   *string `json:"license"`
}

type indirectCounts struct {
	Go  int `json:"go"`
	NPM int `json:"npm"`
}

type vulnerability struct {
	ID        string `json:"id"`
	URL       string `json:"url"`
	Summary   string `json:"summary"`
	Ecosystem string `json:"ecosystem"`
	Name      string `json:"name"`
	Version   string `json:"version"`
}

type download struct {
	ID        string         `json:"id"`
	Kind      string         `json:"kind"`
	Version   string         `json:"version"`
	Platforms []downloadFile `json:"platforms"`
}

type downloadFile struct {
	Platform string `json:"platform"`
	Size     *int64 `json:"size"`
	SHA256   string `json:"sha256"`
}

type artifact struct {
	Name     string  `json:"name"`
	Platform string  `json:"platform"`
	Arch     *string `json:"arch"`
	Size     int64   `json:"size"`
	SHA256   *string `json:"sha256"`
	URL      string  `json:"url"`
}

func (p pluginDocument) toReport() catalog.Report {
	return catalog.Report{
		Releases:     readReleases(p.Changelog),
		Checks:       readChecks(p.Checks),
		Quality:      p.Quality.toQuality(),
		Dependencies: p.Dependencies.toDependencies(p.Vulnerabilities),
		Downloads:    readDownloads(p.Downloads),
		Artifacts:    readArtifacts(p.Artifacts),
	}
}

func readReleases(releases []release) []catalog.Release {
	read := make([]catalog.Release, 0, len(releases))
	for _, one := range releases {
		if one.Version == "" {
			continue
		}
		read = append(read, catalog.Release{Version: one.Version, Date: one.Date, Changes: one.Changes, Notes: readText(one.Notes)})
	}
	return read
}

func readCheckStatus(status string) (catalog.CheckStatus, bool) {
	switch candidate := catalog.CheckStatus(status); candidate {
	case catalog.CheckStatusPass, catalog.CheckStatusWarn, catalog.CheckStatusFail, catalog.CheckStatusInfo, catalog.CheckStatusSkipped:
		return candidate, true
	}
	return "", false
}

func readChecks(checks []check) []catalog.Check {
	read := make([]catalog.Check, 0, len(checks))
	for _, one := range checks {
		status, ok := readCheckStatus(one.Status)
		if one.ID == "" || !ok {
			continue
		}
		read = append(read, catalog.Check{ID: one.ID, Status: status, Detail: one.Detail})
	}
	return read
}

func readQualityKind(kind *string) (catalog.QualityKind, bool) {
	if kind == nil {
		return catalog.QualityKindAll, true
	}
	switch candidate := catalog.QualityKind(*kind); candidate {
	case catalog.QualityKindGo, catalog.QualityKindTypeScript:
		return candidate, true
	case catalog.QualityKindAll:
	}
	return "", false
}

func (q *quality) toQuality() *catalog.Quality {
	if q == nil {
		return nil
	}
	read := &catalog.Quality{
		IsReportedByAuthor: q.ReportedBy == "author", Targets: make([]catalog.QualityTarget, 0, len(q.Targets)),
		GoTests: q.Tests.Go, TypeScriptTests: q.Tests.TypeScript, Stories: q.Tests.Stories,
	}
	for _, one := range q.Targets {
		if kind, ok := readQualityKind(one.Kind); ok {
			read.Targets = append(read.Targets, catalog.QualityTarget{Kind: kind, MutationScore: one.MutationScore, Coverage: one.Coverage})
		}
	}
	return read
}

func (d *dependencies) toDependencies(vulnerabilities []vulnerability) *catalog.Dependencies {
	if d == nil {
		return nil
	}
	read := &catalog.Dependencies{
		Packages: make([]catalog.Dependency, 0, len(d.Packages)), IndirectGo: d.Indirect.Go, IndirectNPM: d.Indirect.NPM,
		Vulnerabilities: make([]catalog.Vulnerability, 0, len(vulnerabilities)),
	}
	for _, one := range d.Packages {
		read.Packages = append(read.Packages, catalog.Dependency{Ecosystem: one.Ecosystem, Name: one.Name, Version: one.Version, License: readText(one.License)})
	}
	for _, one := range vulnerabilities {
		read.Vulnerabilities = append(read.Vulnerabilities, catalog.Vulnerability{
			ID: one.ID, URL: one.URL, Summary: one.Summary, Ecosystem: one.Ecosystem, Name: one.Name, Version: one.Version,
		})
	}
	return read
}

func readDownloads(downloads []download) []catalog.Download {
	read := make([]catalog.Download, 0, len(downloads))
	for _, one := range downloads {
		files := make([]catalog.DownloadFile, 0, len(one.Platforms))
		for _, file := range one.Platforms {
			files = append(files, catalog.DownloadFile{Platform: file.Platform, Size: file.Size, SHA256: file.SHA256})
		}
		read = append(read, catalog.Download{ID: one.ID, Kind: one.Kind, Version: one.Version, Platforms: files})
	}
	return read
}

func readArtifacts(artifacts []artifact) []catalog.Artifact {
	read := make([]catalog.Artifact, 0, len(artifacts))
	for _, one := range artifacts {
		read = append(read, catalog.Artifact{
			Name: one.Name, Platform: one.Platform, Arch: readText(one.Arch), Size: one.Size, SHA256: readText(one.SHA256), URL: one.URL,
		})
	}
	return read
}

func readText(text *string) string {
	if text == nil {
		return ""
	}
	return *text
}
