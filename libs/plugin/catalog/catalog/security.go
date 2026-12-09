package catalog

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// AuditStatus is the result of the security audit of one version of a plugin.
type AuditStatus string

// The results of an audit. AuditStatusNone is a version the registry holds no audit of.
const (
	AuditStatusNone AuditStatus = ""
	AuditStatusPass AuditStatus = "pass"
	AuditStatusWarn AuditStatus = "warn"
	AuditStatusFail AuditStatus = "fail"
)

// AuditSeverity is how serious a finding of an audit is.
type AuditSeverity string

// The severities of a finding.
const (
	AuditSeverityCritical AuditSeverity = "critical"
	AuditSeverityWarning  AuditSeverity = "warning"
	AuditSeverityInfo     AuditSeverity = "info"
)

// AuditFinding is one thing an audit found in the code of a plugin: the rule, the file and the line,
// what it found and why it matters or does not. Line is 0 where the finding names no line.
type AuditFinding struct {
	Severity    AuditSeverity
	Rule        string
	File        string
	Line        int
	Message     string
	Explanation string
}

// Audit is one automated code audit of a version of a plugin: the commit it read and when, its
// result, the model that reviewed the code, its summary, how much of the code it read and what it
// found. CharsTotal is 0 where the registry does not say how much code there is.
type Audit struct {
	Version    string
	Commit     string
	AuditedAt  time.Time
	Status     AuditStatus
	Reviewer   string
	Summary    string
	CharsRead  int
	CharsTotal int
	Findings   []AuditFinding
}

// findAuditStatus returns the result of the newest audit of the version among the audits, newest
// first, and AuditStatusNone where none is of that version.
func findAuditStatus(audits []Audit, version string) AuditStatus {
	for _, one := range audits {
		if one.Version == version {
			return one.Status
		}
	}
	return AuditStatusNone
}

// AnyVersion is the version of a revocation that revokes every version of the plugin.
const AnyVersion = "*"

// Provenance is the verified build of one version of a plugin: the commit it was built from and the
// run that built it.
type Provenance struct {
	Commit    string
	CommitURL string
	RunURL    string
}

// Revocation is a version of a plugin, or every version with AnyVersion, that the registry revokes.
type Revocation struct {
	PluginID string
	Version  string
	Reason   string
}

// PublishedVersion is what the registry publishes about the version of a plugin it lists, and the
// audits of the plugin it publishes, of any version, newest first.
type PublishedVersion struct {
	PluginID    string
	Version     string
	AuditStatus AuditStatus
	Provenance  *Provenance
	Audits      []Audit
}

// SecurityState is what the public plugin registry publishes about the security of plugins: the
// audit and provenance of the version it lists of each plugin, and the revoked versions.
type SecurityState struct {
	Published   []PublishedVersion
	Revocations []Revocation
}

// FindRevocation prefers a revocation of the exact version to one of AnyVersion.
func (s SecurityState) FindRevocation(pluginID, version string) (Revocation, bool) {
	var wildcard *Revocation
	for i := range s.Revocations {
		one := &s.Revocations[i]
		if one.PluginID != pluginID {
			continue
		}
		if one.Version == version {
			return *one, true
		}
		if one.Version == AnyVersion && wildcard == nil {
			wildcard = one
		}
	}
	if wildcard != nil {
		return *wildcard, true
	}
	return Revocation{}, false
}

// ApplyTo returns the entry with the security the registry publishes about it: the audits of the
// plugin, of any version; the audit result and the provenance of its version where the registry lists
// that version, else the result of the newest audit of its version; and the revocation that covers it.
func (s SecurityState) ApplyTo(entry Entry) Entry {
	entry.AuditStatus = AuditStatusNone
	entry.Provenance = nil
	entry.Revocation = nil
	entry.Audits = nil
	for _, one := range s.Published {
		if one.PluginID != entry.ID {
			continue
		}
		entry.Audits = one.Audits
		if one.Version == entry.Version {
			entry.AuditStatus = one.AuditStatus
			entry.Provenance = one.Provenance
		}
	}
	if entry.AuditStatus == AuditStatusNone {
		entry.AuditStatus = findAuditStatus(entry.Audits, entry.Version)
	}
	if revocation, ok := s.FindRevocation(entry.ID, entry.Version); ok {
		entry.Revocation = &revocation
	}
	return entry
}

// SecurityFeed reads what the public plugin registry publishes about the security of plugins. The
// registry is not a source of the catalog: a feed that cannot read it reports the failure itself.
type SecurityFeed interface {
	// ReadSecurity returns the latest state the feed holds: the last state it read when the
	// registry cannot be read, and an empty state when it has read none.
	ReadSecurity(ctx context.Context) SecurityState
}

// ErrRevoked is a version of a plugin that the registry revokes.
var ErrRevoked = errors.New("plugin version is revoked")

// RevokedError is a version of a plugin that the registry revokes, with the reason it gives.
type RevokedError struct {
	Revocation Revocation
	Version    string
}

// Error names the plugin, the version and the reason.
func (e *RevokedError) Error() string {
	return fmt.Sprintf("plugin %q %s is revoked: %s", e.Revocation.PluginID, e.Version, e.Revocation.Reason)
}

// Unwrap returns ErrRevoked.
func (e *RevokedError) Unwrap() error {
	return ErrRevoked
}
