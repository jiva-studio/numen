package modelcalls

import (
	"context"
	"sync"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/connection"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/modelcall"
	"github.com/jiva-studio/numen/libs/core/kernel/port/connectionport"
)

type activeCalls struct {
	mu           sync.Mutex
	currentVault func() domain.VaultID
	calls        map[string]map[uint64]modelcall.ActiveCall
	next         uint64
}

func newActiveCalls(currentVault func() domain.VaultID) *activeCalls {
	if currentVault == nil {
		return nil
	}
	return &activeCalls{currentVault: currentVault, calls: make(map[string]map[uint64]modelcall.ActiveCall)}
}

func (a *activeCalls) track(ask callRequest, resolved connection.Resolution, do providerCall) providerCall {
	if a == nil {
		return do
	}
	return func(ctx context.Context, provider connectionport.Provider, request modelcall.ProviderCall) ([]byte, error) {
		finish := a.start(ask, resolved, modelcall.IsWindowCall(ctx))
		defer finish()
		return do(ctx, provider, request)
	}
}

func (a *activeCalls) start(ask callRequest, resolved connection.Resolution, isWindow bool) func() {
	call := modelcall.ActiveCall{
		IsWindow: isWindow,
		OwnerID:  ask.callerPluginID, Operation: ask.operation, VaultID: a.currentVault(),
		ConnectionID: resolved.ID, ConnectionRevision: resolved.Revision,
	}
	a.mu.Lock()
	a.next++
	call.Serial = a.next
	provider := a.calls[resolved.PluginID]
	if provider == nil {
		provider = make(map[uint64]modelcall.ActiveCall)
		a.calls[resolved.PluginID] = provider
	}
	provider[call.Serial] = call
	a.mu.Unlock()
	return func() {
		a.mu.Lock()
		defer a.mu.Unlock()
		delete(provider, call.Serial)
		if len(provider) == 0 {
			delete(a.calls, resolved.PluginID)
		}
	}
}

// GetActiveCall resolves a callback only while exactly one live call matches the provider and selector.
func (c *Calls) GetActiveCall(providerID, selector string) (modelcall.ActiveCall, bool) {
	if c.active == nil {
		return modelcall.ActiveCall{}, false
	}
	call, ok := c.active.getCall(providerID, selector)
	if !ok {
		return modelcall.ActiveCall{}, false
	}
	resolved, err := c.resolve(call.ConnectionID)
	if err != nil || resolved.PluginID != providerID || resolved.Revision != call.ConnectionRevision || !resolved.Declaration.HasOperation(call.Operation) {
		return modelcall.ActiveCall{}, false
	}
	latest, ok := c.active.getCall(providerID, selector)
	return call, ok && call == latest
}

func (a *activeCalls) getCall(providerID, selector string) (modelcall.ActiveCall, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	var match modelcall.ActiveCall
	for _, call := range a.calls[providerID] {
		if selector != "" && selector != call.ConnectionID {
			continue
		}
		if match.Serial != 0 {
			return modelcall.ActiveCall{}, false
		}
		match = call
	}
	return match, match.Serial != 0
}
