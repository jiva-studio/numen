// Package collectionbridge reads passages from the plugin that owns their source.
package collectionbridge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/bridge"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

type Resolver interface {
	ResolveCapability(string) (manifest.DiscoveredPlugin, error)
}

type Settings interface {
	GetPluginSettings(string) map[string]any
}

type Reader struct {
	Host     bridge.Activator
	Resolver Resolver
	Settings Settings
}

func (r Reader) GetOwner() (string, error) {
	owner, err := r.Resolver.ResolveCapability("search.collection")
	if err != nil {
		return "", plugin.ErrNoSearchSource
	}
	id := owner.Manifest.ID
	if enabled, ok := r.Settings.GetPluginSettings(id)["searchEnabled"]; ok && enabled != true && enabled != "true" {
		return "", plugin.ErrPermissionDenied
	}
	return id, nil
}

func (r Reader) Read(ctx context.Context, scope plugin.CollectionScope, hits []plugin.CollectionHit) ([]plugin.CollectionText, error) {
	owner := scope.PluginID
	if current, err := r.GetOwner(); err != nil || current != owner {
		return nil, plugin.ErrPermissionDenied
	}
	holder := plugin.GetHolder(ctx, "read collection passages")
	endpoint, err := r.Host.EnsureActiveForQuestion(ctx, owner, holder)
	if err != nil {
		return nil, err
	}
	defer r.Host.ReleaseQuestion(owner, endpoint.Token, holder)
	result, err := readBatch(ctx, transport.GetClient(r.Host, endpoint), endpoint, newRequest(scope, hits))
	if err != nil {
		return nil, err
	}
	if current, err := r.GetOwner(); err != nil || current != owner {
		return nil, plugin.ErrPermissionDenied
	}
	return result, nil
}

func readBatch(ctx context.Context, client *http.Client, endpoint transport.Endpoint, request readRequest) ([]plugin.CollectionText, error) {
	payload, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, transport.GetBaseURL(endpoint)+"/internal/collection/read", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+endpoint.Token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Numen-Vault", request.VaultID)
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return nil, plugin.ErrCollectionChanged
	}
	var response readResponse
	if err := json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&response); err != nil {
		return nil, err
	}
	if len(response.Passages) != len(request.Locators) {
		return nil, errors.New("incomplete collection batch")
	}
	result := make([]plugin.CollectionText, len(request.Locators))
	for i, fragment := range response.Passages {
		if fragment.Revision == 0 || fragment.Offset < 0 || int64(len(fragment.Text)) != request.Locators[i].Length {
			return nil, plugin.ErrCollectionChanged
		}
		result[i] = plugin.CollectionText(fragment)
	}
	return result, nil
}
