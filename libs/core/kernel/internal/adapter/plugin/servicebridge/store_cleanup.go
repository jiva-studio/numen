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

type collectionCleaner interface {
	ClearPlugin(ctx context.Context, vaultID domain.VaultID, pluginID string) error
}

type storePlugins interface {
	GetPluginInfos() []plugin.Info
	IsPluginEnabled(pluginID string) bool
}

// StoreCleanup keeps an owner fenced until every dependent and index has acknowledged deletion.
type StoreCleanup struct {
	mu          sync.Mutex
	starter     bridge.Activator
	plugins     storePlugins
	collections collectionCleaner
}

func NewStoreCleanup(starter bridge.Activator, plugins storePlugins, collections collectionCleaner) *StoreCleanup {
	return &StoreCleanup{mu: sync.Mutex{}, starter: starter, plugins: plugins, collections: collections}
}

func (s *StoreCleanup) IsOwner(pluginID string) bool {
	for _, info := range s.plugins.GetPluginInfos() {
		if info.ID == pluginID {
			return slices.Contains(info.Capabilities, bridge.CapabilityStoreOwner)
		}
	}
	return false
}

func (s *StoreCleanup) Delete(ctx context.Context, vaultID domain.VaultID, owner string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if vaultID == "" || !s.IsOwner(owner) || !s.plugins.IsPluginEnabled(owner) {
		return plugin.ErrPrivateStore
	}
	if err := s.call(ctx, vaultID, owner, owner, protocol.PrepareStoreDelete); err != nil {
		return err
	}
	if err := s.invalidate(ctx, vaultID, owner); err != nil {
		return err
	}
	if err := s.collections.ClearPlugin(ctx, vaultID, owner); err != nil {
		return err
	}
	return s.call(ctx, vaultID, owner, owner, protocol.FinishStoreDelete)
}

func (s *StoreCleanup) invalidate(ctx context.Context, vaultID domain.VaultID, owner string) error {
	for _, info := range s.plugins.GetPluginInfos() {
		if !slices.Contains(info.Capabilities, bridge.CapabilityStoreCleanup) {
			continue
		}
		if err := s.call(ctx, vaultID, owner, info.ID, protocol.InvalidateStore); err != nil {
			return err
		}
	}
	return nil
}

func (s *StoreCleanup) call(ctx context.Context, vaultID domain.VaultID, owner, pluginID, path string) error {
	holder := plugin.GetHolder(ctx, "delete plugin data")
	endpoint, err := s.starter.EnsureActive(ctx, pluginID, holder)
	if err != nil {
		return err
	}
	defer s.starter.Release(pluginID, endpoint.Token, holder)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, transport.GetBaseURL(endpoint)+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+endpoint.Token)
	req.Header.Set("Numen-Vault", string(vaultID))
	req.Header.Set(protocol.StoreOwnerHeader, owner)
	res, err := transport.GetClient(s.starter, endpoint).Do(req)
	if err != nil {
		return err
	}
	if err := res.Body.Close(); err != nil {
		return err
	}
	if res.StatusCode != http.StatusNoContent {
		return fmt.Errorf("clean up %s: %s", pluginID, res.Status)
	}
	return nil
}
