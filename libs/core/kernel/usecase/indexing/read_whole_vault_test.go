package indexing_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/none"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchsource"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vaultreading"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/embedchunks"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexing"
	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/sourcefake"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

// A vault made searchable in a terminal and one made searchable in a window are
// the same vault: the three passes, in the one order.
func TestAVaultIsMadeSearchableByThreePasses(t *testing.T) {
	t.Parallel()
	v, readers := vaultAt(t, vaulttest.CreateVaultDir(t))
	db := openIndex(t)

	made, err := newWholeVaultRead(readers, db).Execute(t.Context(), v, indexing.ReadCallbacks{})
	if err != nil {
		t.Fatal(err)
	}
	if made.Notes.Notes == 0 {
		t.Error("no note was read")
	}
	if made.Texts.Seen == 0 {
		t.Error("no book was seen")
	}
	// With no model nothing is embedded, and that is a whole pass: a vault is
	// searched by its words.
	if made.Vectors.Embedded != 0 {
		t.Errorf("%d vectors were made with no model", made.Vectors.Embedded)
	}
}

// The notes come first, and a vault whose notes could not be read is not a
// vault whose books are read next.
func TestNotesReadBeforeBooksAndBooksBeforeVectors(t *testing.T) {
	t.Parallel()
	v, readers := vaultAt(t, vaulttest.CreateVaultDir(t))
	db := openIndex(t)

	if err := db.Chunks().VectorIndex().FitVectors(t.Context(), width, pointing{}.Describe().Recipe(), "test model"); err != nil {
		t.Fatal(err)
	}

	var order []string
	notes := scanner(readers, db)
	books := indexing.NewIndex(indexing.IndexDeps{
		Readers: readers, Sources: db.Chunks().Sources(), Records: db.Chunks().Sources(), Backlog: db.Chunks().Sources(), Lookup: db.Chunks().Sources(),
		Texts: testsupport.Texts{Readers: readers},
	})
	embed := embedchunks.NewEmbed(readers, db.Chunks().Sources(), db.Chunks().Sources(), testsupport.FreeIndexClaim{}, nil, sourcefake.Wrap(pointing{}))
	making := indexing.NewReadWholeVault(notes, books, embed.EmbedWithProgress)

	if _, err := making.Execute(t.Context(), v, indexing.ReadCallbacks{
		NotifyNotesProgress:   func(vaultreading.ScanResult) { order = append(order, "notes") },
		NotifyTextsProgress:   func(vaultreading.IndexResult) { order = append(order, "books") },
		NotifyVectorsProgress: func(vaultreading.EmbedResult) { order = append(order, "vectors") },
	}); err != nil {
		t.Fatal(err)
	}
	observed := map[string]int{}
	for i, what := range order {
		if _, target := observed[what]; !target {
			observed[what] = i
		}
	}
	for _, what := range []string{"notes", "books", "vectors"} {
		if _, targetVal := observed[what]; !targetVal {
			t.Fatalf("the %s pass did not run: %v", what, order)
		}
	}
	if observed["notes"] > observed["books"] || observed["books"] > observed["vectors"] {
		t.Errorf("the passes ran in the order %v", order)
	}
}

// Reading the notes is what the whole pass relies on.
func TestNotesThatCannotBeReadStopTheRest(t *testing.T) {
	t.Parallel()
	v, readers := vaultAt(t, vaulttest.CreateVaultDir(t))
	db := openIndex(t)

	notes := scanner(refusing{}, db)
	counted := &counting{VaultReaders: readers}
	books := indexing.NewIndex(indexing.IndexDeps{
		Readers: counted, Sources: db.Chunks().Sources(), Records: db.Chunks().Sources(), Backlog: db.Chunks().Sources(), Lookup: db.Chunks().Sources(),
		Texts: testsupport.Texts{Readers: counted},
	})
	embed := embedchunks.NewEmbed(readers, db.Chunks().Sources(), db.Chunks().Sources(), testsupport.FreeIndexClaim{}, nil, none.SearchSource{})
	making := indexing.NewReadWholeVault(notes, books, embed.EmbedWithProgress)

	_, err := making.Execute(t.Context(), v, indexing.ReadCallbacks{})
	if err == nil || !strings.Contains(err.Error(), "not here") {
		t.Fatalf("got %v", err)
	}
	if counted.opened != 0 {
		t.Error("the books were read after the notes could not be")
	}
}

// Two failed passes are two faults in the vault, and the caller receives both.
func TestBooksAndVectorsThatBothFailAreBothReported(t *testing.T) {
	t.Parallel()
	v, readers := vaultAt(t, vaulttest.CreateVaultDir(t))
	db := openIndex(t)

	if err := db.Chunks().VectorIndex().FitVectors(t.Context(), width, pointing{}.Describe().Recipe(), "test model"); err != nil {
		t.Fatal(err)
	}

	notes := scanner(readers, db)
	books := indexing.NewIndex(indexing.IndexDeps{
		Readers: refusing{}, Sources: db.Chunks().Sources(), Records: db.Chunks().Sources(), Backlog: db.Chunks().Sources(), Lookup: db.Chunks().Sources(),
		Texts: testsupport.Texts{Readers: refusing{}},
	})
	embed := embedchunks.NewEmbed(readers, db.Chunks().Sources(), db.Chunks().Sources(), testsupport.FreeIndexClaim{}, nil, sourcefake.Wrap(unwilling{}))
	making := indexing.NewReadWholeVault(notes, books, embed.EmbedWithProgress)

	_, err := making.Execute(t.Context(), v, indexing.ReadCallbacks{})
	if err == nil {
		t.Fatal("a vault whose books and vectors both failed came back clean")
	}
	if !strings.Contains(err.Error(), "not here") {
		t.Errorf("what stopped the books is not in %v", err)
	}
	if !strings.Contains(err.Error(), "not answering") {
		t.Errorf("what stopped the vectors is not in %v", err)
	}
}

// A run with a time limit ends with a different error from a canceled run,
// and both mean the run is over: the caller receives the error of the pass that
// reached the limit, and the context is not consulted afterwards.
func TestBooksStoppedByATimeLimitAreWhatIsReported(t *testing.T) {
	t.Parallel()
	v, readers := vaultAt(t, vaulttest.CreateVaultDir(t))
	db := openIndex(t)

	if err := db.Chunks().VectorIndex().FitVectors(t.Context(), width, pointing{}.Describe().Recipe(), "test model"); err != nil {
		t.Fatal(err)
	}

	limitCtx := limit(t.Context())
	notes := scanner(readers, db)
	books := indexing.NewIndex(indexing.IndexDeps{
		Readers: timedOut{limit: limitCtx}, Sources: db.Chunks().Sources(), Records: db.Chunks().Sources(), Backlog: db.Chunks().Sources(), Lookup: db.Chunks().Sources(),
		Texts: testsupport.Texts{Readers: timedOut{limit: limitCtx}},
	})
	counted := &counting{VaultReaders: readers}
	embed := embedchunks.NewEmbed(counted, db.Chunks().Sources(), db.Chunks().Sources(), testsupport.FreeIndexClaim{}, nil, sourcefake.Wrap(unwilling{}))
	making := indexing.NewReadWholeVault(notes, books, embed.EmbedWithProgress)

	_, err := making.Execute(limitCtx, v, indexing.ReadCallbacks{})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v", err)
	}
	if !strings.Contains(err.Error(), "file texts") {
		t.Errorf("the pass that met the limit is not named in %v", err)
	}
	if strings.Contains(err.Error(), "embedding") {
		t.Errorf("the vectors were tried on a context that had ended: %v", err)
	}
	if counted.opened != 0 {
		t.Error("the vectors were tried on a context that had ended")
	}
}

// width is what the vector index is built at.
const width = 1024

// pointing answers every text with one direction.
type pointing struct{}

func (pointing) Describe() searchsource.Description {
	return searchsource.Description{Name: "test", Width: width, SourceRecipe: "mean"}
}

func (pointing) Embed(_ context.Context, texts []string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	for i := range out {
		out[i] = make([]float32, width)
		out[i][0] = 1
	}
	return out, nil
}

func (pointing) Close() error { return nil }

// unwilling is a model that answers nothing, which is what a service that is
// not there looks like from here.
type unwilling struct{}

func (unwilling) Describe() searchsource.Description {
	return searchsource.Description{Name: "test", Width: width, SourceRecipe: "mean"}
}

func (unwilling) Embed(context.Context, []string) ([][]float32, error) {
	return nil, errors.New("the model is not answering")
}

func (unwilling) Close() error { return nil }

// limited is a run under a time limit that expires where the test
// specifies. It ends with the deadline error, which differs from the error of a
// canceled run.
type limited struct {
	overChan  chan struct{}
	deadline  func() (time.Time, bool)
	parentErr func() error
	value     func(any) any
}

func limit(ctx context.Context) *limited {
	return &limited{
		overChan:  make(chan struct{}),
		deadline:  ctx.Deadline,
		parentErr: ctx.Err,
		value:     ctx.Value,
	}
}

func (l *limited) reachLimit() { close(l.overChan) }

func (l *limited) Deadline() (time.Time, bool) { return l.deadline() }

func (l *limited) Done() <-chan struct{} { return l.overChan }

func (l *limited) Err() error {
	select {
	case <-l.overChan:
		return context.DeadlineExceeded
	default:
		return l.parentErr()
	}
}

func (l *limited) Value(key any) any { return l.value(key) }

// timedOut is a set of readers that reach the run's limit and stop there.
type timedOut struct{ limit *limited }

func (t timedOut) Open(domain.Vault) (vaultport.VaultReader, error) {
	t.limit.reachLimit()
	return nil, t.limit.Err()
}

// refusing opens no vault.
type refusing struct{}

func (refusing) Open(domain.Vault) (vaultport.VaultReader, error) {
	return nil, errors.New("this vault is not here")
}

// counting records how many times a vault was opened for reading.
type counting struct {
	vaultport.VaultReaders
	opened int
}

func (c *counting) Open(v domain.Vault) (vaultport.VaultReader, error) {
	c.opened++
	return c.VaultReaders.Open(v)
}

func newWholeVaultRead(readers vaultport.VaultReaders, db *scanIndex) indexing.ReadWholeVault {
	return indexing.NewReadWholeVault(
		scanner(readers, db),
		indexing.NewIndex(indexing.IndexDeps{
			Readers: readers, Sources: db.Chunks().Sources(), Records: db.Chunks().Sources(), Backlog: db.Chunks().Sources(), Lookup: db.Chunks().Sources(),
			Texts: testsupport.Texts{Readers: readers},
		}),
		embedchunks.NewEmbed(readers, db.Chunks().Sources(), db.Chunks().Sources(), testsupport.FreeIndexClaim{}, nil, none.SearchSource{}).EmbedWithProgress,
	)
}
