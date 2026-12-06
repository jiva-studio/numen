package catalog

import (
	"context"
	"errors"
	"fmt"
)

// AuditStatus is the result of the security audit of one version of a plugin.
type AuditStatus string

// The results of an audit. AuditStatusNone is a version the registry holds no audit of.
const (
	AuditStatusNone    AuditStatus = ""
	AuditStatusPass    AuditStatus = "pass"
	AuditStatusPartial AuditStatus = "partial"
	AuditStatusWarn    AuditStatus = "warn"
	AuditStatusFail    AuditStatus = "fail"
)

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

// PublishedVersion is what the registry publishes about the version of a plugin it lists.
type PublishedVersion struct {
	PluginID    string
	Version     string
	AuditStatus AuditStatus
	Provenance  *Provenance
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

// ApplyTo returns the entry with the security the registry publishes about its version: the audit and
// the provenance where the registry lists that version, and the revocation that covers it.
func (s SecurityState) ApplyTo(entry Entry) Entry {
	entry.AuditStatus = AuditStatusNone
	entry.Provenance = nil
	entry.Revocation = nil
	for _, one := range s.Published {
		if one.PluginID == entry.ID && one.Version == entry.Version {
			entry.AuditStatus = one.AuditStatus
			entry.Provenance = one.Provenance
			break
		}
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
