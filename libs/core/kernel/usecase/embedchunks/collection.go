package embedchunks

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchsource"
	"github.com/jiva-studio/numen/libs/core/kernel/port/searchsourceport"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

const collectionBatchSize = 32

type CollectionReader interface {
	GetOwner() (string, error)
	Read(context.Context, plugin.CollectionScope, []plugin.CollectionHit) ([]plugin.CollectionText, error)
}

type CollectionIndex interface {
	GetScope(context.Context, domain.VaultID, string, string) (plugin.CollectionScope, error)
	GetPendingEmbeddings(context.Context, plugin.CollectionScope, string, int) ([]plugin.CollectionVectorJob, error)
	Verify(context.Context, plugin.CollectionScope, []plugin.CollectionHit) error
	SaveEmbedding(context.Context, plugin.CollectionVectorJob, []float32) error
}

// CollectionWorker reads missing document texts from their owner under the vault's index claim.
type CollectionWorker struct {
	Reader CollectionReader
	Index  CollectionIndex
}

func (w CollectionWorker) getScope(ctx context.Context, vault domain.VaultID) (plugin.CollectionScope, error) {
	if w.Reader == nil {
		return plugin.CollectionScope{}, nil
	}
	owner, err := w.Reader.GetOwner()
	if errors.Is(err, plugin.ErrNoSearchSource) || errors.Is(err, plugin.ErrPermissionDenied) {
		return plugin.CollectionScope{}, nil
	}
	if err != nil {
		return plugin.CollectionScope{}, err
	}
	scope, err := w.Index.GetScope(ctx, vault, owner, "chats")
	if errors.Is(err, plugin.ErrCollectionChanged) {
		return plugin.CollectionScope{}, nil
	}
	return scope, err
}

func (w CollectionWorker) HasPending(ctx context.Context, vault domain.VaultID, recipe string) (bool, error) {
	scope, err := w.getScope(ctx, vault)
	if err != nil || !scope.IsValid() {
		return false, err
	}
	jobs, err := w.Index.GetPendingEmbeddings(ctx, scope, recipe, 1)
	return len(jobs) > 0, err
}

func (w CollectionWorker) embed(ctx context.Context, vault domain.VaultID, source searchsourceport.Source, model searchsource.Description) (int, error) {
	scope, err := w.getScope(ctx, vault)
	if err != nil || !scope.IsValid() {
		return 0, err
	}
	count := 0
	for {
		if err := ctx.Err(); err != nil {
			return count, err
		}
		jobs, err := w.Index.GetPendingEmbeddings(ctx, scope, model.Recipe(), collectionBatchSize)
		if err != nil || len(jobs) == 0 {
			return count, err
		}
		saved, err := w.embedBatch(ctx, source, model, jobs)
		count += saved
		if err != nil {
			return count, err
		}
	}
}

func (w CollectionWorker) embedBatch(ctx context.Context, source searchsourceport.Source, model searchsource.Description, jobs []plugin.CollectionVectorJob) (int, error) {
	scope := jobs[0].Scope
	unique, hits := selectUniqueJobs(jobs)
	texts, err := w.Reader.Read(ctx, scope, hits)
	if err != nil {
		return 0, err
	}
	input, err := prepareCollectionTexts(hits, texts)
	if err != nil {
		return 0, err
	}
	if err := w.Index.Verify(ctx, scope, hits); err != nil {
		return 0, err
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	place := searchsource.Place{VaultID: scope.VaultID, Recipe: model.Recipe()}
	vectors, err := source.IndexTexts(ctx, place, input)
	if err != nil {
		return 0, err
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if err := w.checkBatch(source, model, scope, vectors, len(unique)); err != nil {
		return 0, err
	}
	for i, job := range unique {
		if err := w.Index.SaveEmbedding(ctx, job, vectors[i]); err != nil {
			return i, err
		}
	}
	return len(unique), nil
}

func selectUniqueJobs(jobs []plugin.CollectionVectorJob) ([]plugin.CollectionVectorJob, []plugin.CollectionHit) {
	seen := make(map[string]struct{}, len(jobs))
	var unique []plugin.CollectionVectorJob
	var hits []plugin.CollectionHit
	for _, job := range jobs {
		if _, ok := seen[job.Hit.Hash]; ok {
			continue
		}
		seen[job.Hit.Hash] = struct{}{}
		unique = append(unique, job)
		hits = append(hits, job.Hit)
	}
	return unique, hits
}

func prepareCollectionTexts(hits []plugin.CollectionHit, texts []plugin.CollectionText) ([]searchsource.Text, error) {
	if len(texts) != len(hits) {
		return nil, plugin.ErrCollectionChanged
	}
	input := make([]searchsource.Text, len(hits))
	for i, hit := range hits {
		text := texts[i].Text
		sum := sha256.Sum256([]byte(text))
		if int64(len(text)) != hit.Length || hex.EncodeToString(sum[:]) != hit.Hash {
			return nil, plugin.ErrCollectionChanged
		}
		input[i] = searchsource.Text{ChunkID: domain.ChunkID(fmt.Sprintf("collection:%d", hit.Row)), Text: text}
	}
	return input, nil
}

func (w CollectionWorker) checkBatch(source searchsourceport.Source, model searchsource.Description, scope plugin.CollectionScope, vectors [][]float32, count int) error {
	owner, err := w.Reader.GetOwner()
	if err != nil || owner != scope.PluginID {
		return plugin.ErrPermissionDenied
	}
	if source.Describe().Recipe() != model.Recipe() {
		return plugin.ErrCollectionChanged
	}
	if len(vectors) != count {
		return plugin.ErrInvalidQuery
	}
	for _, vector := range vectors {
		if len(vector) != model.Width {
			return plugin.ErrInvalidQuery
		}
	}
	return nil
}
