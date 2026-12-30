package index

import (
	"database/sql"
	"encoding/hex"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/chunk"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vector"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/search"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func getWalkedTime() time.Time { return time.Unix(0, 1) }

func TestEveryConnectionGetsThePragmas(t *testing.T) {
	t.Parallel()
	// The bug this guards against is invisible to an ordinary test: executing
	// `PRAGMA foreign_keys = ON` after opening configures one connection of the
	// pool, and a sequential test keeps being handed that same connection. Only
	// holding several at once shows the rest were never configured.
	ctx := t.Context()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer testsupport.Close(t, db)

	const conns = 8
	db.read.SetMaxOpenConns(conns)

	var wg sync.WaitGroup
	foreignKeys := make([]int, conns)
	busyTimeout := make([]int, conns)
	synchronous := make([]int, conns)
	release := make(chan struct{})

	for i := range conns {
		wg.Go(func() {
			conn, err := db.read.Conn(ctx)
			if err != nil {
				t.Error(err)
				return
			}
			defer testsupport.Close(t, conn)
			if err := conn.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&foreignKeys[i]); err != nil {
				t.Error(err)
				return
			}
			if err := conn.QueryRowContext(ctx, "PRAGMA busy_timeout").Scan(&busyTimeout[i]); err != nil {
				t.Error(err)
				return
			}
			if err := conn.QueryRowContext(ctx, "PRAGMA synchronous").Scan(&synchronous[i]); err != nil {
				t.Error(err)
				return
			}
			// Hold the connection so the next goroutine is forced to open a new
			// one and not reusing this one.
			<-release
		})
	}
	// Give every goroutine time to take a distinct connection.
	for range conns {
		release <- struct{}{}
	}
	wg.Wait()

	for i := range conns {
		if foreignKeys[i] != 1 {
			t.Errorf("connection %d has foreign_keys = %d, want 1", i, foreignKeys[i])
		}
		if busyTimeout[i] != 5000 {
			t.Errorf("connection %d has busy_timeout = %d, want 5000", i, busyTimeout[i])
		}
		// NORMAL is 1. FULL syncs the disk at every commit, which a rebuild does
		// thousands of times, and no other test depends on the setting.
		if synchronous[i] != 1 {
			t.Errorf("connection %d has synchronous = %d, want 1 (NORMAL)", i, synchronous[i])
		}
	}
}

func TestDSNCarriesEveryPragma(t *testing.T) {
	t.Parallel()
	got := buildDSN("/tmp/index.db", settings{synchronous: shipped})
	for _, want := range []string{"foreign_keys%281%29", "busy_timeout%285000%29", "journal_mode%28WAL%29", "synchronous%28NORMAL%29"} {
		if !strings.Contains(got, want) {
			t.Errorf("dsn %q is missing %s", got, want)
		}
	}
	if !strings.HasPrefix(got, "/tmp/index.db?") {
		t.Errorf("dsn %q does not start with the path", got)
	}
}

func TestVectorSearchIsInTheBuild(t *testing.T) {
	t.Parallel()
	// The extension is bundled with the driver, so a build without it fails at
	// the first query. The
	// version floor in go.mod does not say the functions are there; this does.
	db, err := Open(t.Context(), filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer testsupport.Close(t, db)

	var version string
	if err := db.read.QueryRowContext(t.Context(), "SELECT vec_version()").Scan(&version); err != nil {
		t.Fatalf("vec_version() is not available: %v", err)
	}
	if version == "" {
		t.Error("vec_version() returned nothing")
	}
}

// A vector index is built for one width, and a model of another width cannot be
// written to it. The width is the model's, so an installation that names a
// 384-dimension model can embed with it.
func TestTheVectorIndexIsFittedToTheModel(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	db := openDB(t)

	if err := db.Chunks().VectorIndex().FitVectors(ctx, 384, narrowRecipe(384), "test model"); err != nil {
		t.Fatal(err)
	}
	if err := db.Chunks().VectorIndex().FitVectors(ctx, 384, narrowRecipe(384), "test model"); err != nil {
		t.Fatalf("fitting to the width it already holds: %v", err)
	}

	embedAtWidth(t, db, getFirstVault(), 384)
}

// Fitting the coarse index to another width leaves what was made standing, and
// a width that is returned is filled from it.
//
// A vector of the old width is not comparable with a query of the new one, and
// is kept by the text it was bought for.
func TestFittingToAnotherWidthKeepsWhatWasMade(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	db := openDB(t)

	if err := db.Chunks().VectorIndex().FitVectors(ctx, 384, narrowRecipe(384), "test model"); err != nil {
		t.Fatal(err)
	}
	embedAtWidth(t, db, getFirstVault(), 384)
	made := countRows(t, db, `SELECT count(*) FROM vectors`)
	if made == 0 {
		t.Fatal("nothing was kept for the text that was embedded")
	}
	if coarse := countRows(t, db, `SELECT count(*) FROM chunks_vec`); coarse != made {
		t.Fatalf("%d of %d vectors reached the coarse index", coarse, made)
	}

	if err := db.Chunks().VectorIndex().FitVectors(ctx, 1024, narrowRecipe(1024), "test model"); err != nil {
		t.Fatal(err)
	}
	if remaining := countRows(t, db, `SELECT count(*) FROM vectors`); remaining != made {
		t.Errorf("%d of %d vectors survived a change of width", remaining, made)
	}

	if err := db.Chunks().VectorIndex().FitVectors(ctx, 384, narrowRecipe(384), "test model"); err != nil {
		t.Fatal(err)
	}
	if back := countRows(t, db, `SELECT count(*) FROM chunks_vec`); back != made {
		t.Errorf("the width came back and %d of %d vectors are in the coarse index", back, made)
	}
}

func TestSearchByMeaningWithAPartialLastByte(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	db := openDB(t)
	vault := getFirstVault()
	const dims = 300
	index := db.Chunks().VectorIndex()
	if err := index.FitVectors(ctx, dims, narrowRecipe(dims), "test model"); err != nil {
		t.Fatal(err)
	}
	query := embedAtWidth(t, db, vault, dims)
	nearest := search.NewFindNearest(db.Chunks().Search())
	checkSearch := func() {
		t.Helper()
		matches, err := nearest.Execute(ctx, vault.ID, source.NearestQuery{
			Recipe: narrowRecipe(dims), Vector: query, Limit: 1, Floor: 0.99,
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(matches) != 1 {
			t.Fatalf("got %d matches for the stored vector, want 1", len(matches))
		}
	}
	checkSearch()

	if err := index.FitVectors(ctx, 384, narrowRecipe(384), "other model"); err != nil {
		t.Fatal(err)
	}
	if err := index.FitVectors(ctx, dims, narrowRecipe(dims), "test model"); err != nil {
		t.Fatal(err)
	}
	checkSearch()
}

func narrowRecipe(dims int) string { return "model/" + strconv.Itoa(dims) }

func embedAtWidth(t *testing.T, db *DB, vault domain.Vault, dims int) []float32 {
	t.Helper()
	ctx := t.Context()

	path := "library/" + strconv.Itoa(dims) + ".epub"
	if err := db.Chunks().Repository().SaveSource(ctx, vault.ID, chunk.Source{
		Path: path, Kind: "book", Size: 100, MTime: 1, ContentHash: "h" + path, Recipe: "epub",
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.Chunks().Repository().ReplaceChunks(ctx, vault.ID, "book", path, []chunk.Chunk{{
		Start: 0, Length: 50, Text: "whole",
		Small: []chunk.Chunk{{Start: 0, Length: 50, Text: "a chunk of text"}},
	}}); err != nil {
		t.Fatal(err)
	}

	unembedded, err := db.Chunks().Vectors().GetUnembeddedChunks(ctx, vault.ID, narrowRecipe(dims), chunk.Cursor{}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(unembedded) == 0 {
		t.Fatal("nothing needs a vector, so this proves nothing")
	}
	query := make([]float32, dims)
	query[dims-1] = 1
	quantized := vector.QuantizeBytes(query)
	vectors := make([]chunk.Vector, 0, len(unembedded))
	for _, p := range unembedded {
		// A vector is found by the address of the text the chunk holds, which
		// is the chunk's own hash.
		hash, err := hex.DecodeString(p.ChunkHash)
		if err != nil || len(hash) == 0 {
			t.Fatalf("chunk %d needs a vector under hash %q", p.Chunk, p.ChunkHash)
		}
		vectors = append(vectors, chunk.Vector{
			Chunk: p.Chunk, Hash: hash, Recipe: narrowRecipe(dims),
			Value: vector.Pack(quantized), Coarse: vector.QuantizeCoarse(quantized),
		})
	}
	if err := db.Chunks().Repository().SaveVectors(ctx, vectors); err != nil {
		t.Fatalf("a %d-dimension vector could not be written: %v", dims, err)
	}
	return query
}

// An index opened to skip the flush does not wait for the disk on any
// connection, and keeps everything else it is opened with.
func TestAnIndexOpenedToSkipTheFlushDoesNotWaitForTheDisk(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "index.db"), DisableSync())
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, db)

	for name, pool := range map[string]*sql.DB{"write": db.write, "read": db.read} {
		var synchronous, foreignKeys int
		if err := pool.QueryRowContext(ctx, "PRAGMA synchronous").Scan(&synchronous); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&foreignKeys); err != nil {
			t.Fatal(err)
		}
		// OFF is 0.
		if synchronous != 0 {
			t.Errorf("the %s pool has synchronous = %d, want 0 (OFF)", name, synchronous)
		}
		if foreignKeys != 1 {
			t.Errorf("the %s pool has foreign_keys = %d, want 1", name, foreignKeys)
		}
	}
}

// The write pool holds one connection: SQLite has one writer.
func TestTheWritePoolContainsOneConnection(t *testing.T) {
	t.Parallel()
	db := openDB(t)
	if target := db.write.Stats().MaxOpenConnections; target != 1 {
		t.Errorf("the write pool holds up to %d connections, want 1", target)
	}
}

// The read pool admits a reader for every core, and at least four.
func TestTheReadPoolAdmitsAReaderForEveryCore(t *testing.T) {
	t.Parallel()
	db := openDB(t)
	target := db.read.Stats().MaxOpenConnections
	if target != max(4, runtime.NumCPU()) {
		t.Errorf("the read pool holds up to %d connections over %d cores", target, runtime.NumCPU())
	}
}

// Readers that finish leave a connection open for half the cores, and for at
// least two.
func TestFinishedReadersLeaveHalfTheCoresConnected(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	db := openDB(t)

	target := db.read.Stats().MaxOpenConnections
	conns := make([]*sql.Conn, 0, target)
	for range target {
		conn, err := db.read.Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		conns = append(conns, conn)
	}
	for _, conn := range conns {
		if err := conn.Close(); err != nil {
			t.Fatal(err)
		}
	}

	want := max(2, runtime.NumCPU()/2)
	if idle := db.read.Stats().Idle; idle != want {
		t.Errorf("%d of %d readers stayed connected, want %d", idle, target, want)
	}
}

// A path carrying a query of its own keeps it, and the pragmas join it.
func TestDSNJoinsAQueryThePathAlreadyCarries(t *testing.T) {
	t.Parallel()
	got := buildDSN("file:index.db?mode=rwc", settings{synchronous: shipped})
	if !strings.HasPrefix(got, "file:index.db?mode=rwc&") || strings.Count(got, "?") != 1 {
		t.Errorf("dsn %q does not join the query the path carries", got)
	}
	if !strings.Contains(got, "foreign_keys%281%29") {
		t.Errorf("dsn %q is missing the pragmas", got)
	}
}

// Maintenance measures the index over the pool that writes.
func TestMaintenanceMeasuresTheIndex(t *testing.T) {
	t.Parallel()
	if err := openDB(t).Maintenance().ReportChanges(t.Context()); err != nil {
		t.Fatal(err)
	}
}
