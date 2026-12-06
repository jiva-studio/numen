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
	Status string `json:"status"`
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
		switch candidate := catalog.AuditStatus(p.Audit.Status); candidate {
		case catalog.AuditStatusPass, catalog.AuditStatusPartial, catalog.AuditStatusWarn, catalog.AuditStatusFail:
			status = candidate
		case catalog.AuditStatusNone:
		}
	}
	var built *catalog.Provenance
	if p.Provenance != nil && p.Provenance.Commit != "" && p.Provenance.CommitURL != "" {
		built = &catalog.Provenance{Commit: p.Provenance.Commit, CommitURL: p.Provenance.CommitURL, RunURL: ""}
		if p.Provenance.RunURL != nil {
			built.RunURL = *p.Provenance.RunURL
		}
	}
	return catalog.PublishedVersion{PluginID: p.ID, Version: p.Version, AuditStatus: status, Provenance: built}
}

func newDocument(state catalog.SecurityState) document {
	plugins := make([]pluginDocument, 0, len(state.Published))
	for _, one := range state.Published {
		written := pluginDocument{ID: one.PluginID, Version: one.Version, Audit: nil, Provenance: nil}
		if one.AuditStatus != catalog.AuditStatusNone {
			written.Audit = &audit{Status: string(one.AuditStatus)}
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
