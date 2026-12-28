// Package collectionbridge reads logical sources from their owning plugin.
package collectionbridge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/bridge"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

type capabilities interface {
	HasCapability(pluginID, capability string) bool
	IsEnabled(pluginID string) bool
}

// Reader requests the full text of one source using the owner's authenticated endpoint.
type Reader struct {
	activation bridge.Activator
	plugins    capabilities
}

func NewReader(activation bridge.Activator, plugins capabilities) Reader {
	return Reader{activation: activation, plugins: plugins}
}

type locator struct {
	GroupID    string `json:"groupId"`
	SourceID   string `json:"sourceId"`
	Generation uint64 `json:"generation"`
	Hash       string `json:"hash"`
}

type readRequest struct {
	VaultID  string    `json:"vaultId"`
	Locators []locator `json:"locators"`
}

type readResponse struct {
	Sources []struct {
		Text      string `json:"text"`
		Title     string `json:"title"`
		Author    string `json:"author"`
		WrittenAt int64  `json:"writtenAt"`
		Ordinal   int    `json:"ordinal"`
		RunID     string `json:"runId"`
	} `json:"sources"`
}

// Read asks the current owner for the source at the given generation and hash.
func (r Reader) Read(ctx context.Context, v domain.Vault, key source.PluginKey, generation uint64, hash string) (_ source.PluginText, err error) {
	if !r.canRead(key.Owner) {
		return source.PluginText{}, source.ErrPluginSourceUnavailable
	}
	holder := plugin.GetHolder(ctx, plugin.Purpose{Text: "lease.readIndexedText"})
	endpoint, err := r.activation.EnsureActive(ctx, key.Owner, holder)
	if err != nil {
		return source.PluginText{}, bridge.ConvertActivationError(key.Owner, err)
	}
	defer r.activation.Release(key.Owner, endpoint.Token, holder)
	body, err := json.Marshal(readRequest{VaultID: string(v.ID), Locators: []locator{{
		GroupID: key.GroupID, SourceID: key.SourceID, Generation: generation, Hash: hash,
	}}})
	if err != nil {
		return source.PluginText{}, fmt.Errorf("encode plugin source request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, transport.GetBaseURL(endpoint)+"/internal/collection/read", bytes.NewReader(body))
	if err != nil {
		return source.PluginText{}, fmt.Errorf("create plugin source request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+endpoint.Token)
	req.Header.Set("Numen-Vault", string(v.ID))
	req.Header.Set("Content-Type", "application/json")
	res, err := transport.GetClient(r.activation, endpoint).Do(req)
	if err != nil {
		return source.PluginText{}, fmt.Errorf("read source from %s: %w", key.Owner, err)
	}
	defer func() { err = errors.Join(err, res.Body.Close()) }()
	if res.StatusCode != http.StatusOK {
		return source.PluginText{}, source.ErrPluginSourceUnavailable
	}
	var reply readResponse
	if err := json.NewDecoder(res.Body).Decode(&reply); err != nil {
		return source.PluginText{}, fmt.Errorf("decode plugin source: %w", err)
	}
	if len(reply.Sources) != 1 || !r.canRead(key.Owner) {
		return source.PluginText{}, source.ErrPluginSourceUnavailable
	}
	text := reply.Sources[0]
	return source.PluginText{Text: text.Text, Title: text.Title, Author: text.Author,
		WrittenAt: time.Unix(0, text.WrittenAt).UTC(), Ordinal: text.Ordinal, RunID: text.RunID}, nil
}

func (r Reader) canRead(owner string) bool {
	return r.plugins.IsEnabled(owner) && r.plugins.HasCapability(owner, bridge.CapabilitySearchCollection)
}
