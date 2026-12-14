package publicregistry

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/catalog/catalog"
)

type document struct {
	Schema  int              `json:"schema"`
	Plugins []pluginDocument `json:"plugins"`
	Revoked *[]revocation    `json:"revoked"`
}

type pluginDocument struct {
	ID              string          `json:"id"`
	Version         string          `json:"version"`
	Audit           *audit          `json:"audit"`
	Provenance      *provenance     `json:"provenance"`
	Changelog       []release       `json:"changelog"`
	Checks          []check         `json:"checks"`
	Quality         *quality        `json:"quality"`
	Dependencies    *dependencies   `json:"dependencies"`
	Vulnerabilities []vulnerability `json:"vulnerabilities"`
	Downloads       []download      `json:"downloads"`
	Artifacts       []artifact      `json:"artifacts"`
}

type audit struct {
	Status  string        `json:"status"`
	Records []auditRecord `json:"records"`
}

type auditRecord struct {
	Version   string         `json:"version"`
	Commit    string         `json:"commit"`
	AuditedAt string         `json:"auditedAt"`
	Status    string         `json:"status"`
	ModelName *string        `json:"modelName"`
	Summary   string         `json:"summary"`
	Coverage  *auditCoverage `json:"coverage"`
	Findings  []auditFinding `json:"findings"`
}

type auditCoverage struct {
	CharsRead  int `json:"charsRead"`
	CharsTotal int `json:"charsTotal"`
}

type auditFinding struct {
	Severity    string `json:"severity"`
	Rule        string `json:"rule"`
	File        string `json:"file"`
	Line        *int   `json:"line"`
	Message     string `json:"message"`
	Explanation string `json:"explanation"`
}

type provenance struct {
	Commit    string  `json:"commit"`
	CommitURL string  `json:"commitUrl"`
	RunURL    *string `json:"runUrl"`
}

type revocation struct {
	ID      string `json:"id"`
	Version string `json:"version"`
	Reason  string `json:"reason"`
}

type cacheFile struct {
	ReadAt   time.Time `json:"readAt"`
	Document document  `json:"document"`
}

func decodeDocument(data []byte) (document, catalog.SecurityState, error) {
	var read document
	if err := json.Unmarshal(data, &read); err != nil {
		return document{}, catalog.SecurityState{}, fmt.Errorf("%w: %w", ErrMalformed, err)
	}
	state, err := read.toState()
	return read, state, err
}

func (d document) toState() (catalog.SecurityState, error) {
	if d.Schema != Schema {
		return catalog.SecurityState{}, fmt.Errorf("%w: schema %d, want %d", ErrMalformed, d.Schema, Schema)
	}
	if d.Revoked == nil {
		return catalog.SecurityState{}, fmt.Errorf("%w: no revoked list", ErrMalformed)
	}
	revocations := make([]catalog.Revocation, 0, len(*d.Revoked))
	for position, one := range *d.Revoked {
		if one.ID == "" || one.Version == "" || one.Reason == "" {
			return catalog.SecurityState{}, fmt.Errorf("%w: revoked entry %d needs an id, a version and a reason", ErrMalformed, position)
		}
		revocations = append(revocations, catalog.Revocation{PluginID: one.ID, Version: one.Version, Reason: one.Reason})
	}
	return catalog.SecurityState{Published: listPublishedVersions(d.Plugins), Revocations: revocations}, nil
}

func listPublishedVersions(plugins []pluginDocument) []catalog.PublishedVersion {
	published := make([]catalog.PublishedVersion, 0, len(plugins))
	for _, one := range plugins {
		if one.ID == "" || one.Version == "" {
			continue
		}
		report := catalog.Report{
			Releases: readReleases(one.Changelog), Checks: readChecks(one.Checks), Quality: one.Quality.toQuality(),
			Dependencies: one.Dependencies.toDependencies(one.Vulnerabilities), Downloads: readDownloads(one.Downloads),
			Artifacts: readArtifacts(one.Artifacts),
		}
		published = append(published, catalog.PublishedVersion{
			PluginID: one.ID, Version: one.Version, AuditStatus: one.Audit.readStatus(), Provenance: one.Provenance.toProvenance(),
			Audits: one.Audit.readAudits(), Report: report,
		})
	}
	return published
}

func (a *audit) readStatus() catalog.AuditStatus {
	if a == nil {
		return catalog.AuditStatusNone
	}
	return readAuditStatus(a.Status)
}

func (p *provenance) toProvenance() *catalog.Provenance {
	if p == nil || p.Commit == "" || p.CommitURL == "" {
		return nil
	}
	built := &catalog.Provenance{Commit: p.Commit, CommitURL: p.CommitURL, RunURL: ""}
	if p.RunURL != nil {
		built.RunURL = *p.RunURL
	}
	return built
}

func readAuditStatus(status string) catalog.AuditStatus {
	switch candidate := catalog.AuditStatus(status); candidate {
	case catalog.AuditStatusPass, catalog.AuditStatusWarn, catalog.AuditStatusFail:
		return candidate
	case catalog.AuditStatusNone:
	}
	return catalog.AuditStatusNone
}

func readAuditSeverity(severity string) catalog.AuditSeverity {
	switch candidate := catalog.AuditSeverity(severity); candidate {
	case catalog.AuditSeverityCritical, catalog.AuditSeverityWarning:
		return candidate
	case catalog.AuditSeverityInfo:
	}
	return catalog.AuditSeverityInfo
}

func (a *audit) readAudits() []catalog.Audit {
	if a == nil {
		return nil
	}
	var audits []catalog.Audit
	for _, record := range a.Records {
		status := readAuditStatus(record.Status)
		if record.Version == "" || status == catalog.AuditStatusNone {
			continue
		}
		audits = append(audits, record.toAudit(status))
	}
	return audits
}

func (r auditRecord) toAudit(status catalog.AuditStatus) catalog.Audit {
	read := catalog.Audit{
		Version: r.Version, Commit: r.Commit, AuditedAt: time.Time{}, Status: status, Reviewer: "",
		Summary: r.Summary, CharsRead: 0, CharsTotal: 0, Findings: make([]catalog.AuditFinding, 0, len(r.Findings)),
	}
	if at, err := time.Parse(time.RFC3339, r.AuditedAt); err == nil {
		read.AuditedAt = at.UTC()
	}
	if r.ModelName != nil {
		read.Reviewer = *r.ModelName
	}
	if r.Coverage != nil && r.Coverage.CharsTotal > 0 {
		read.CharsRead = r.Coverage.CharsRead
		read.CharsTotal = r.Coverage.CharsTotal
	}
	for _, finding := range r.Findings {
		line := 0
		if finding.Line != nil {
			line = *finding.Line
		}
		read.Findings = append(read.Findings, catalog.AuditFinding{
			Severity: readAuditSeverity(finding.Severity), Rule: finding.Rule, File: finding.File, Line: line,
			Message: finding.Message, Explanation: finding.Explanation,
		})
	}
	return read
}
