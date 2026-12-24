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
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/collection"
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

func (r Reader) Read(ctx context.Context, owner string, request collection.ReadRequest) (collection.ReadResponse, error) {
	if current, err := r.GetOwner(); err != nil || current != owner {
		return collection.ReadResponse{}, plugin.ErrPermissionDenied
	}
	holder := plugin.GetHolder(ctx, "read collection passages")
	endpoint, err := r.Host.EnsureActiveForQuestion(ctx, owner, holder)
	if err != nil {
		return collection.ReadResponse{}, err
	}
	defer r.Host.ReleaseQuestion(owner, endpoint.Token, holder)
	result, err := readBatch(ctx, transport.GetClient(r.Host, endpoint), endpoint, request)
	if err != nil {
		return collection.ReadResponse{}, err
	}
	if current, err := r.GetOwner(); err != nil || current != owner {
		return collection.ReadResponse{}, plugin.ErrPermissionDenied
	}
	return result, nil
}

func readBatch(ctx context.Context, client *http.Client, endpoint transport.Endpoint, request collection.ReadRequest) (collection.ReadResponse, error) {
	payload, err := json.Marshal(request)
	if err != nil {
		return collection.ReadResponse{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, transport.GetBaseURL(endpoint)+collection.Path, bytes.NewReader(payload))
	if err != nil {
		return collection.ReadResponse{}, err
	}
	req.Header.Set("Authorization", "Bearer "+endpoint.Token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Numen-Vault", request.VaultID)
	res, err := client.Do(req)
	if err != nil {
		return collection.ReadResponse{}, err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return collection.ReadResponse{}, plugin.ErrCollectionChanged
	}
	var response collection.ReadResponse
	if err := json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&response); err != nil {
		return collection.ReadResponse{}, err
	}
	if len(response.Texts) != len(request.Locators) || len(response.Titles) != len(request.Locators) {
		return collection.ReadResponse{}, errors.New("incomplete collection batch")
	}
	return response, nil
}
