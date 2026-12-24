package search

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/markdown"
)

type CollectionReader interface {
	GetOwner() (string, error)
	Read(context.Context, plugin.CollectionScope, []plugin.CollectionHit) ([]plugin.CollectionText, error)
}

type CollectionModel interface {
	EmbedTexts(context.Context, []string) (plugin.EmbeddedTexts, error)
	GetSearchFloor(context.Context, domain.Vault, string) (plugin.SearchFloor, error)
}

type CollectionIndex interface {
	GetScope(context.Context, domain.VaultID, string, string) (plugin.CollectionScope, error)
	FindLexical(context.Context, plugin.CollectionQuery) ([]plugin.CollectionHit, error)
	FindVectors(context.Context, plugin.CollectionVectorQuery) ([]plugin.CollectionHit, error)
	Verify(context.Context, plugin.CollectionScope, []plugin.CollectionHit) error
}

type CollectionSearch struct {
	Store  CollectionIndex
	Reader CollectionReader
	Model  CollectionModel
}

func (r CollectionSearch) RankCollection(ctx context.Context, vault domain.Vault, text string, p Parameters) ([]ParticipantResults, error) {
	owner, err := r.Reader.GetOwner()
	if errors.Is(err, plugin.ErrPermissionDenied) || errors.Is(err, plugin.ErrNoSearchSource) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	scope, err := r.Store.GetScope(ctx, vault.ID, owner, "chats")
	if errors.Is(err, plugin.ErrCollectionChanged) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	query := plugin.CollectionQuery{Scope: scope, Kind: "chat", Text: text, Each: p.Each, Limit: p.Lexical, ExcludeID: p.ChatScope.CurrentID}
	if p.ChatScope.IsEarlier {
		query.OnlyID, query.BeforeGroupID, query.ExcludeID = p.ChatScope.CurrentID, p.ChatScope.RunID, ""
	}
	var words, vectors []plugin.CollectionHit
	if p.Lexical > 0 {
		words, err = r.Store.FindLexical(ctx, query)
		if err != nil {
			return nil, err
		}
	}
	if p.Sources > 0 && r.Model != nil {
		query.Limit = p.Sources
		vectors, err = r.findVectors(ctx, vault, query)
		if err != nil {
			return nil, err
		}
	}
	return r.readRankings(ctx, scope, words, vectors)
}

func (r CollectionSearch) findVectors(ctx context.Context, vault domain.Vault, query plugin.CollectionQuery) ([]plugin.CollectionHit, error) {
	embedded, err := r.Model.EmbedTexts(ctx, []string{query.Text})
	if errors.Is(err, plugin.ErrNoSearchSource) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if len(embedded.Vectors) != 1 {
		return nil, plugin.ErrInvalidQuery
	}
	floor, err := r.Model.GetSearchFloor(ctx, vault, embedded.Recipe)
	if err != nil {
		return nil, err
	}
	return r.Store.FindVectors(ctx, plugin.CollectionVectorQuery{
		Scope: query.Scope, Kind: query.Kind, ExcludeID: query.ExcludeID, OnlyID: query.OnlyID,
		BeforeGroupID: query.BeforeGroupID, Recipe: embedded.Recipe, Vector: embedded.Vectors[0],
		Floor: floor.Floor, Each: query.Each, Limit: query.Limit,
	})
}

func (r CollectionSearch) readRankings(ctx context.Context, scope plugin.CollectionScope, words, vectors []plugin.CollectionHit) ([]ParticipantResults, error) {
	hits := make([]plugin.CollectionHit, 0, len(words)+len(vectors))
	hits = append(hits, words...)
	hits = append(hits, vectors...)
	if len(hits) == 0 {
		return nil, nil
	}
	results := make([]domain.SearchResult, 0, len(hits))
	for start := 0; start < len(hits); start += 64 {
		end := min(start+64, len(hits))
		batch, err := r.readHits(ctx, scope, hits[start:end])
		if err != nil {
			return nil, err
		}
		results = append(results, batch...)
	}
	if err := r.Store.Verify(ctx, scope, hits); err != nil {
		return nil, err
	}
	for i, hit := range hits {
		if i < len(words) {
			results[i].WordScore = &hit.Score
		} else {
			results[i].Similarity = &hit.Score
		}
	}
	return []ParticipantResults{{Results: results[:len(words)]}, {Results: results[len(words):]}}, nil
}

func (r CollectionSearch) readHits(ctx context.Context, scope plugin.CollectionScope, hits []plugin.CollectionHit) ([]domain.SearchResult, error) {
	response, err := r.Reader.Read(ctx, scope, hits)
	if err != nil {
		return nil, err
	}
	if len(response) != len(hits) {
		return nil, plugin.ErrCollectionChanged
	}
	results := make([]domain.SearchResult, len(hits))
	for i, hit := range hits {
		if hit.Start > math.MaxInt || hit.Length > math.MaxInt {
			return nil, plugin.ErrInvalidQuery
		}
		fragment := response[i]
		sum := sha256.Sum256([]byte(fragment.Text))
		if hex.EncodeToString(sum[:]) != hit.Hash || int64(len(fragment.Text)) != hit.Length {
			return nil, plugin.ErrCollectionChanged
		}
		results[i] = domain.SearchResult{
			ChunkID: domain.ChunkID(fmt.Sprintf("collection:%d", hit.Row)), Kind: domain.KindChat,
			Start: int(hit.Start), Length: int(hit.Length), Text: fragment.Text,
			Collection: &domain.CollectionTarget{PluginID: scope.PluginID, Collection: scope.Collection,
				SourceID: hit.SourceID, Selector: hit.Selector, Title: fragment.Title, Author: hit.Author,
				Revision: fragment.Revision, At: hit.At},
		}
		if hit.Selector != "" {
			end := fragment.Offset + markdown.CountUTF16(fragment.Text, len(fragment.Text))
			results[i].Collection.Span = domain.UnitRange{Start: fragment.Offset, End: end}
		}
	}
	return results, nil
}
