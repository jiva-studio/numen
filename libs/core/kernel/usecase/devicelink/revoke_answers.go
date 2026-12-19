package devicelink

import (
	"bytes"
	"maps"
	"slices"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
)

// RevokeAnswerers lists the enabled plugins that answer a pending revoke with the boundaries of the logs of the account they keep:
// those with the permission identity:revoke.
type RevokeAnswerers interface {
	ListRevokeAnswerers() []string
}

// PluginList is what the host knows of its plugins: those it knows, none in safe mode, and whether each is enabled.
type PluginList interface {
	ListPlugins() []manifest.DiscoveredPlugin
	IsPluginEnabled(pluginID string) bool
}

type pluginAnswerers struct{ plugins PluginList }

// NewRevokeAnswerers returns the answerers among the plugins of the list: the enabled ones with the permission identity:revoke, in
// the order of their ids.
func NewRevokeAnswerers(plugins PluginList) RevokeAnswerers { return pluginAnswerers{plugins: plugins} }

func (a pluginAnswerers) ListRevokeAnswerers() []string {
	var ids []string
	for _, p := range a.plugins.ListPlugins() {
		if p.Manifest.Permissions.Has(manifest.PermissionIdentityRevoke) && a.plugins.IsPluginEnabled(p.Manifest.ID) {
			ids = append(ids, p.Manifest.ID)
		}
	}
	return ids
}

type noAnswerers struct{}

func (noAnswerers) ListRevokeAnswerers() []string { return nil }

func (p *pendingRevoke) isAnsweredBy(required []string) bool {
	for _, pluginID := range required {
		if _, isAnswered := p.answers[pluginID]; !isAnswered {
			return false
		}
	}
	return true
}

func (p *pendingRevoke) isBounded() bool {
	for _, answer := range p.answers {
		if !answer.isDeclined {
			return true
		}
	}
	return false
}

func mergeBoundaries(answers map[string]revokeAnswer) []identitylib.LogPosition {
	byLog := make(map[string]identitylib.LogPosition)
	for _, answer := range answers {
		for _, boundary := range answer.boundaries {
			if known, isKnown := byLog[string(boundary.Log)]; !isKnown || boundary.Version > known.Version {
				byLog[string(boundary.Log)] = boundary
			}
		}
	}
	merged := slices.Collect(maps.Values(byLog))
	slices.SortFunc(merged, func(a, b identitylib.LogPosition) int { return bytes.Compare(a.Log, b.Log) })
	return merged
}

func (p *pendingRevoke) getRemoval() identitydomain.DeviceRemoval {
	switch {
	case p.progress == identitydomain.RevokeHeld:
		return identitydomain.RemovalHeld
	case p.progress == identitydomain.RevokeSignedOut:
		return identitydomain.RemovalSignedOut
	}
	return identitydomain.RemovalPending
}
