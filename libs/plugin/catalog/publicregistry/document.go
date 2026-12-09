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
	ID         string      `json:"id"`
	Version    string      `json:"version"`
	Audit      *audit      `json:"audit"`
	Provenance *provenance `json:"provenance"`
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

func decodeDocument(data []byte) (catalog.SecurityState, error) {
	var read document
	if err := json.Unmarshal(data, &read); err != nil {
		return catalog.SecurityState{}, fmt.Errorf("%w: %w", ErrMalformed, err)
	}
	return read.toState()
}

func (d document) toState() (catalog.SecurityState, error) {
	if d.Schema != Schema {
		return catalog.SecurityState{}, fmt.Errorf("%w: schema %d, want %d", ErrMalformed, d.Schema, Schema)
	}
	if d.Revoked == nil {
		return catalog.SecurityState{}, fmt.Errorf("%w: no revoked list", ErrMalformed)
	}
	published := make([]catalog.PublishedVersion, 0, len(d.Plugins))
	for _, one := range d.Plugins {
		if one.ID != "" && one.Version != "" {
			published = append(published, one.toPublished())
		}
	}
	revocations := make([]catalog.Revocation, 0, len(*d.Revoked))
	for position, one := range *d.Revoked {
		if one.ID == "" || one.Version == "" || one.Reason == "" {
			return catalog.SecurityState{}, fmt.Errorf("%w: revoked entry %d needs an id, a version and a reason", ErrMalformed, position)
		}
		revocations = append(revocations, catalog.Revocation{PluginID: one.ID, Version: one.Version, Reason: one.Reason})
	}
	return catalog.SecurityState{Published: published, Revocations: revocations}, nil
}

func (p pluginDocument) toPublished() catalog.PublishedVersion {
	status := catalog.AuditStatusNone
	if p.Audit != nil {
		status = readAuditStatus(p.Audit.Status)
	}
	var built *catalog.Provenance
	if p.Provenance != nil && p.Provenance.Commit != "" && p.Provenance.CommitURL != "" {
		built = &catalog.Provenance{Commit: p.Provenance.Commit, CommitURL: p.Provenance.CommitURL, RunURL: ""}
		if p.Provenance.RunURL != nil {
			built.RunURL = *p.Provenance.RunURL
		}
	}
	return catalog.PublishedVersion{PluginID: p.ID, Version: p.Version, AuditStatus: status, Provenance: built, Audits: p.Audit.readAudits()}
}

func newDocument(state catalog.SecurityState) document {
	plugins := make([]pluginDocument, 0, len(state.Published))
	for _, one := range state.Published {
		written := pluginDocument{ID: one.PluginID, Version: one.Version, Audit: nil, Provenance: nil}
		if one.AuditStatus != catalog.AuditStatusNone || len(one.Audits) > 0 {
			written.Audit = &audit{Status: string(one.AuditStatus), Records: newAuditRecords(one.Audits)}
		}
		if one.Provenance != nil {
			runURL := one.Provenance.RunURL
			written.Provenance = &provenance{Commit: one.Provenance.Commit, CommitURL: one.Provenance.CommitURL, RunURL: &runURL}
		}
		plugins = append(plugins, written)
	}
	revoked := make([]revocation, 0, len(state.Revocations))
	for _, one := range state.Revocations {
		revoked = append(revoked, revocation{ID: one.PluginID, Version: one.Version, Reason: one.Reason})
	}
	return document{Schema: Schema, Plugins: plugins, Revoked: &revoked}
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

// readAudits keeps the records that name a version and a known result, in the order of the registry.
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

func newAuditRecords(audits []catalog.Audit) []auditRecord {
	records := make([]auditRecord, 0, len(audits))
	for _, one := range audits {
		record := auditRecord{
			Version: one.Version, Commit: one.Commit, AuditedAt: "", Status: string(one.Status), ModelName: nil,
			Summary: one.Summary, Coverage: nil, Findings: make([]auditFinding, 0, len(one.Findings)),
		}
		if one.Reviewer != "" {
			reviewer := one.Reviewer
			record.ModelName = &reviewer
		}
		if !one.AuditedAt.IsZero() {
			record.AuditedAt = one.AuditedAt.Format(time.RFC3339Nano)
		}
		if one.CharsTotal > 0 {
			record.Coverage = &auditCoverage{CharsRead: one.CharsRead, CharsTotal: one.CharsTotal}
		}
		for _, finding := range one.Findings {
			written := auditFinding{
				Severity: string(finding.Severity), Rule: finding.Rule, File: finding.File, Line: nil,
				Message: finding.Message, Explanation: finding.Explanation,
			}
			if finding.Line > 0 {
				line := finding.Line
				written.Line = &line
			}
			record.Findings = append(record.Findings, written)
		}
		records = append(records, record)
	}
	return records
}
