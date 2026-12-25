package servicebridge

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"sync"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/bridge"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/protocol"
)

type storePlugins interface {
	GetPluginInfos() []plugin.Info
	IsPluginEnabled(pluginID string) bool
}

// StoreCleanup keeps an owner fenced until every dependent has acknowledged deletion.
type StoreCleanup struct {
	mu      sync.Mutex
	starter bridge.Activator
	plugins storePlugins
}

func NewStoreCleanup(starter bridge.Activator, plugins storePlugins) *StoreCleanup {
	return &StoreCleanup{mu: sync.Mutex{}, starter: starter, plugins: plugins}
}

func (s *StoreCleanup) IsOwner(pluginID string) bool {
	for _, info := range s.plugins.GetPluginInfos() {
		if info.ID == pluginID {
			return slices.Contains(info.Capabilities, bridge.CapabilityStoreOwner)
		}
	}
	return false
}

func (s *StoreCleanup) Delete(ctx context.Context, vaultID domain.VaultID, owner string, removeSources func() error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if vaultID == "" || !s.IsOwner(owner) {
		return plugin.ErrStoreCleanup
	}
	holder := plugin.GetHolder(ctx, "delete plugin data")
	ids, err := s.getDependencies(owner, bridge.CapabilityStoreCleanup)
	if err != nil {
		return err
	}
	targets, err := s.openTargets(ctx, append([]string{owner}, ids...), holder)
	defer s.releaseTargets(targets, holder)
	if err != nil {
		return err
	}
	if err := s.call(ctx, vaultID, owner, targets[0], protocol.PrepareStoreDelete, ""); err != nil {
		return err
	}
	for _, target := range targets[1:] {
		if err := s.call(ctx, vaultID, owner, target, protocol.InvalidateStore, ""); err != nil {
			return err
		}
	}
	if err := removeSources(); err != nil {
		return err
	}
	return s.call(ctx, vaultID, owner, targets[0], protocol.FinishStoreDelete, "")
}

type cleanupTarget struct {
	id       string
	endpoint transport.Endpoint
}

// InvalidateEntry runs inside the owner's deletion and contacts only entry subscribers.
func (s *StoreCleanup) InvalidateEntry(ctx context.Context, vaultID domain.VaultID, owner, entryID string) error {
	if vaultID == "" || entryID == "" || !s.IsOwner(owner) {
		return plugin.ErrStoreCleanup
	}
	holder := plugin.GetHolder(ctx, "invalidate plugin store entry")
	ids, err := s.getDependencies(owner, bridge.CapabilityStoreEntryCleanup)
	if err != nil {
		return err
	}
	targets, err := s.openTargets(ctx, ids, holder)
	defer s.releaseTargets(targets, holder)
	if err != nil {
		return err
	}
	for _, target := range targets {
		if err := s.call(ctx, vaultID, owner, target, protocol.InvalidateStoreEntry, entryID); err != nil {
			return err
		}
	}
	return nil
}

func (s *StoreCleanup) getDependencies(owner, capability string) ([]string, error) {
	var ids []string
	for _, info := range s.plugins.GetPluginInfos() {
		if info.ID != owner && !slices.Contains(info.Capabilities, capability) {
			continue
		}
		if !s.plugins.IsPluginEnabled(info.ID) {
			name := info.Name
			if name == "" {
				name = info.ID
			}
			return nil, fmt.Errorf("enable %s to delete its saved data: %w", name, plugin.ErrStoreCleanup)
		}
		if info.ID != owner {
			ids = append(ids, info.ID)
		}
	}
	return ids, nil
}

func (s *StoreCleanup) openTargets(ctx context.Context, ids []string, holder plugin.Holder) ([]cleanupTarget, error) {
	targets := make([]cleanupTarget, 0, len(ids))
	for _, id := range ids {
		endpoint, err := s.starter.EnsureActive(ctx, id, holder)
		if err != nil {
			return targets, fmt.Errorf("start %s for cleanup: %w", id, err)
		}
		targets = append(targets, cleanupTarget{id: id, endpoint: endpoint})
	}
	return targets, nil
}

func (s *StoreCleanup) releaseTargets(targets []cleanupTarget, holder plugin.Holder) {
	for _, target := range targets {
		s.starter.Release(target.id, target.endpoint.Token, holder)
	}
}

func (s *StoreCleanup) call(ctx context.Context, vaultID domain.VaultID, owner string, target cleanupTarget, path, entryID string) error {
	endpoint := target.endpoint
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, transport.GetBaseURL(endpoint)+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+endpoint.Token)
	req.Header.Set("Numen-Vault", string(vaultID))
	req.Header.Set(protocol.StoreOwnerHeader, owner)
	if entryID != "" {
		req.Header.Set(protocol.StoreEntryHeader, entryID)
	}
	res, err := transport.GetClient(s.starter, endpoint).Do(req)
	if err != nil {
		return err
	}
	if err := res.Body.Close(); err != nil {
		return err
	}
	if res.StatusCode != http.StatusNoContent {
		return fmt.Errorf("clean up %s: %s", target.id, res.Status)
	}
	return nil
}
