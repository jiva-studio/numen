package embedchunks

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vector"
	"github.com/jiva-studio/numen/libs/core/kernel/port/sourceport"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"

	textdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/text"
	"github.com/jiva-studio/numen/libs/core/kernel/port/searchsourceport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/textport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

// pluginReadTimeout bounds one read of a plugin source; it is the longest a plugin may take to start.
const pluginReadTimeout = 30 * time.Second

// completedBatch is one batch whose vectors are ready to be stored.
type completedBatch struct {
	vectors []vector.StoredVector
	reused  int
	id      uint64
}

// inferrer hands the texts of the batches the producer cut to the search source.
type inferrer struct {
	source searchsourceport.Source
}

// storer writes the vectors of the completed batches.
type storer struct {
	vectors VectorRepository
}

func (u inferrer) inferBatches(
	ctx context.Context,
	workers int,
	in <-chan preparedBatch,
	out chan<- completedBatch,
) error {
	g, gctx := errgroup.WithContext(ctx)
	for range workers {
		g.Go(func() error { return u.runInferWorker(gctx, in, out) })
	}
	return g.Wait()
}

func (u inferrer) runInferWorker(ctx context.Context, in <-chan preparedBatch, out chan<- completedBatch) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case prep, ok := <-in:
			if !ok {
				return nil
			}
			completed, err := u.inferBatch(ctx, prep)
			if err != nil {
				return err
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case out <- completed:
			}
		}
	}
}

func (u storer) storeBatches(
	ctx context.Context,
	in <-chan completedBatch,
	updateProgress func(comp completedBatch),
) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case comp, ok := <-in:
			if !ok {
				return nil
			}
			if err := u.saveCompletedBatch(ctx, comp); err != nil {
				return err
			}
			updateProgress(comp)
		}
	}
}

func (u storer) saveCompletedBatch(ctx context.Context, comp completedBatch) error {
	if len(comp.vectors) == 0 {
		return nil
	}
	if err := u.vectors.SaveVectors(ctx, comp.vectors); err != nil {
		return fmt.Errorf("write %d vectors: %w", len(comp.vectors), err)
	}
	return nil
}

type uniqueVector struct {
	value  []byte
	coarse []byte
}

func (u inferrer) inferBatch(ctx context.Context, prep preparedBatch) (completedBatch, error) {
	if len(prep.pending) == 0 {
		return completedBatch{}, nil
	}
	unique, err := u.embedAsking(ctx, prep)
	if err != nil {
		return completedBatch{}, err
	}

	out := make([]vector.StoredVector, len(prep.pending))
	for i := range prep.pending {
		if pos := prep.askingMap[i]; pos >= 0 {
			out[i] = vector.StoredVector{
				ChunkID: prep.pending[i].ChunkID,
				Path:    prep.pending[i].Path,
				Hash:    prep.hashes[i],
				Recipe:  prep.model.Recipe(),
				Kind:    vector.QuantizedInt8,
				Value:   unique[pos].value,
				Coarse:  unique[pos].coarse,
			}
		} else if v, ok := prep.reused[i]; ok {
			out[i] = v
		}
	}
	return completedBatch{
		vectors: out,
		reused:  prep.reusedCount,
		id:      prep.id,
	}, nil
}

// extractor is the text of one source, to which chunk offsets refer, read from
// the source again. The most recently opened source is cached, because the
// chunks of one source are processed together.
type extractor struct {
	vault        domain.Vault
	pluginReader func() sourceport.PluginReader
	hash         string
	files        vaultport.VaultReader
	texts        textport.Texts
	path         string
	from         string
	text         string
	isIndexed    bool
	// unanswered are the plugins that failed to answer, which are not asked again in this pass.
	unanswered map[string]bool
}

func (e *extractor) readChunkSource(ctx context.Context, chunk domain.SearchResult) (string, bool, error) {
	path, from := chunk.Path, chunk.VersionID
	if e.path == path && e.from == from && e.hash == chunk.FileHash {
		return e.text, e.isIndexed, nil
	}
	e.path, e.from, e.text, e.isIndexed = path, from, "", false

	e.hash = chunk.FileHash
	read, err := e.readSource(ctx, chunk)
	switch {
	case err != nil && chunk.Kind == domain.KindPlugin && ctx.Err() == nil,
		edit.IsNoNote(err), errors.Is(err, edit.ErrNotExist), errors.Is(err, textdomain.ErrNoText):
		return "", false, nil
	case err != nil:
		return "", false, fmt.Errorf("read %s: %w", path, err)
	}
	e.text = read
	e.isIndexed = true
	return e.text, true, nil
}

func (e *extractor) readSource(ctx context.Context, chunk domain.SearchResult) (string, error) {
	if chunk.Kind == domain.KindPlugin {
		return e.readPlugin(ctx, chunk)
	}
	path, from := chunk.Path, chunk.VersionID
	if from == "" {
		raw, err := e.files.Read(ctx, path)
		return string(raw), err
	}
	if e.texts == nil {
		return "", textdomain.ErrNoText
	}
	doc, err := e.texts.GetVersionText(ctx, path, domain.TextVersionID(from))
	return doc.Text, err
}

func (e *extractor) readPlugin(ctx context.Context, chunk domain.SearchResult) (string, error) {
	if e.pluginReader == nil {
		return "", source.ErrPluginSourceUnavailable
	}
	reader := e.pluginReader()
	if reader == nil {
		return "", source.ErrPluginSourceUnavailable
	}
	key, _ := source.ParsePluginPath(chunk.Path)
	if e.unanswered[key.Owner] {
		return "", cmp.Or(ctx.Err(), source.ErrPluginSourceUnavailable)
	}
	reads, cancel := context.WithTimeout(ctx, pluginReadTimeout)
	defer cancel()
	text, err := reader.ReadPluginSource(reads, e.vault, chunk.Path, chunk.FileHash)
	if err != nil && !errors.Is(err, source.ErrPluginSourceUnavailable) && ctx.Err() == nil {
		if e.unanswered == nil {
			e.unanswered = make(map[string]bool)
		}
		e.unanswered[key.Owner] = true
	}
	return text.Text, err
}

func (u inferrer) embedAsking(ctx context.Context, prep preparedBatch) ([]uniqueVector, error) {
	if len(prep.asking) == 0 {
		return nil, nil
	}
	vectors, err := u.source.IndexTexts(ctx, prep.place, prep.asking)
	if err != nil {
		return nil, fmt.Errorf("index %d chunks: %w", len(prep.asking), err)
	}
	if len(vectors) != len(prep.asking) {
		return nil, fmt.Errorf("%s answered with %d vectors for %d texts", prep.model, len(vectors), len(prep.asking))
	}
	unique := make([]uniqueVector, len(vectors))
	for i, v := range vectors {
		if len(v) != prep.model.Width {
			return nil, fmt.Errorf("%s answered with %d dimensions", prep.model, len(v))
		}
		quantized := vector.QuantizeBytes(vector.Normalize(v))
		unique[i] = uniqueVector{
			value:  vector.Pack(quantized),
			coarse: vector.QuantizeCoarse(quantized),
		}
	}
	return unique, nil
}
