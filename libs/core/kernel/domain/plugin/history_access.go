package plugin

import "github.com/jiva-studio/numen/libs/shared/note/domain"

// HistoryChannel identifies the host route that requests access to private history.
type HistoryChannel uint8

const (
	HistoryWindow HistoryChannel = iota + 1
	HistoryAgent
	HistoryMCP
	HistoryEmbedding
	HistoryRanking
	HistoryIndex
)

// HistoryUse identifies what crosses the boundary.
type HistoryUse uint8

const (
	HistoryList HistoryUse = iota + 1
	HistoryOpen
	HistorySearch
	HistoryIndexText
	HistorySendText
	HistorySendQuery
	HistoryFind
)

// HistoryScope is resolved by the host from the active vault, authenticated caller and selected connection.
type HistoryScope struct {
	VaultID            domain.VaultID
	Channel            HistoryChannel
	PluginID           string
	ConnectionID       string
	ConnectionRevision int
}

// HistoryGrant is consent for one exact scope. Each operation has its own grant.
type HistoryGrant struct {
	Scope HistoryScope
	Use   HistoryUse
}

// HistoryPolicy is a snapshot of the current vault and its history preferences.
type HistoryPolicy struct {
	CurrentVault    domain.VaultID
	Revision        uint64
	IsSearchEnabled bool
	Grants          []HistoryGrant
}

// HistoryTicket binds an in-flight request to the decision that allowed it.
type HistoryTicket struct {
	scope    HistoryScope
	use      HistoryUse
	revision uint64
}

// Authorize checks the trusted host scope against the requested vault and operation.
func (p HistoryPolicy) Authorize(scope HistoryScope, requested domain.VaultID, use HistoryUse) (HistoryTicket, bool) {
	if p.CurrentVault == "" || scope.VaultID != p.CurrentVault || requested != scope.VaultID {
		return HistoryTicket{}, false
	}
	if !p.canUse(scope, use) {
		return HistoryTicket{}, false
	}
	return HistoryTicket{scope: scope, use: use, revision: p.Revision}, true
}

// CanReturn checks the live policy and the actual recipient before releasing a result.
func (p HistoryPolicy) CanReturn(ticket HistoryTicket, recipient HistoryScope) bool {
	if ticket.scope != recipient || ticket.revision != p.Revision {
		return false
	}
	_, allowed := p.Authorize(recipient, ticket.scope.VaultID, ticket.use)
	return allowed
}

func (p HistoryPolicy) canUse(scope HistoryScope, use HistoryUse) bool {
	switch scope.Channel {
	case HistoryWindow, HistoryIndex:
		return p.canUseHost(scope, use)
	case HistoryAgent:
		return scope.hasConnection() && (use == HistoryList || p.canReadIndexed(use))
	case HistoryMCP:
		return p.canReadMCP(scope, use)
	case HistoryEmbedding, HistoryRanking:
		return p.canSend(scope, use)
	default:
		return false
	}
}

func (p HistoryPolicy) canUseHost(scope HistoryScope, use HistoryUse) bool {
	if !scope.isHost() {
		return false
	}
	if scope.Channel == HistoryIndex {
		return p.IsSearchEnabled && use == HistoryIndexText
	}
	return use == HistoryList || use == HistoryOpen || use == HistoryFind
}

func (p HistoryPolicy) canReadIndexed(use HistoryUse) bool {
	return p.IsSearchEnabled && (use == HistorySearch || use == HistoryOpen)
}

func (p HistoryPolicy) canSend(scope HistoryScope, use HistoryUse) bool {
	return p.IsSearchEnabled && scope.hasConnection() && (use == HistorySendText || use == HistorySendQuery) && p.hasGrant(scope, use)
}

func (p HistoryPolicy) canReadMCP(scope HistoryScope, use HistoryUse) bool {
	if scope.PluginID == "" || !scope.isLocal() || !p.hasGrant(scope, HistoryList) {
		return false
	}
	if use == HistoryList {
		return true
	}
	return p.canReadIndexed(use) && p.hasGrant(scope, use)
}

func (s HistoryScope) isLocal() bool {
	return s.ConnectionID == "" && s.ConnectionRevision == 0
}

func (s HistoryScope) isHost() bool {
	return s.PluginID == "" && s.isLocal()
}

func (s HistoryScope) hasConnection() bool {
	return s.PluginID != "" && s.ConnectionID != "" && s.ConnectionRevision > 0
}

func (p HistoryPolicy) hasGrant(scope HistoryScope, use HistoryUse) bool {
	for _, grant := range p.Grants {
		if grant.Scope == scope && grant.Use == use {
			return true
		}
	}
	return false
}
