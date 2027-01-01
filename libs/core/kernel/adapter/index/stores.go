package index

import (
	"database/sql"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/absent"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/changefeed"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/chunk"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/historylog"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/note"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/opentabs"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/operationresult"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/searchpolicy"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/vectorlog"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/version"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/revisions"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// NoteStore hands out the repositories of the notes. A write takes the write pool; a query takes the pool that does
// not wait for the writer.
type NoteStore struct {
	write       *sql.DB
	read        *sql.DB
	frontmatter *note.FrontmatterChanges
	feed        *changefeed.Changes
	cache       *note.Cache
}

func (s NoteStore) Repository() *note.Repository {
	return note.NewRepository(s.write).SetFrontmatterChanges(s.frontmatter).SetChangeFeed(s.feed)
}

func (s NoteStore) Queries() *note.Queries { return note.NewQueries(s.read).WithCache(s.cache) }

func (s NoteStore) QueryReads() *note.QueryReads {
	return note.NewQueryReads(s.read).WithCache(s.cache)
}

// Problems reads what the index found wrong in the notes.
func (s NoteStore) Problems() *note.Problems { return note.NewProblems(s.read) }

// FrontmatterChanges reports the notes whose frontmatter a write through Repository changed.
func (s NoteStore) FrontmatterChanges() *note.FrontmatterChanges { return s.frontmatter }

// ChunkStore hands out the repositories of the sources, their chunks and their vectors. A read takes the pool that
// does not wait for the writer, so a search answers while a scan is still writing.
type ChunkStore struct {
	write   *sql.DB
	read    *sql.DB
	feed    *changefeed.Changes
	minimum *chunk.Minimum
	applied *appliedMinimum
}

func (s ChunkStore) Repository() *chunk.Repository {
	return chunk.NewRepository(s.write).SetChangeFeed(s.feed)
}

func (s ChunkStore) Files() *chunk.Files { return chunk.NewFiles(s.read) }

func (s ChunkStore) Search() *chunk.Search { return chunk.NewSearch(s.read) }

// Vectors reads the vectors and the chunks that lack one.
func (s ChunkStore) Vectors() *chunk.Vectors { return chunk.NewVectors(s.read, s.minimum) }

// VectorIndex returns the maintenance operations of the vector store of this index.
func (s ChunkStore) VectorIndex() *VectorIndex {
	return &VectorIndex{write: s.write, feed: s.feed, minimum: s.minimum, applied: s.applied}
}

// Sources is the source and vector ports over the chunk tables. It writes and reads both, through the pool each half
// belongs to.
func (s ChunkStore) Sources() sources {
	return sources{
		queries:  queries{files: s.Files(), vectors: s.Vectors()},
		db:       s.write,
		feed:     s.feed,
		write:    s.Repository(),
		versions: version.NewRepository(s.read, s.write, s.feed),
	}
}

// FeedStore hands out the file change feed of each vault and the writes that change it.
type FeedStore struct {
	read    *sql.DB
	changes *changefeed.Changes
}

// Changes reports each committed write through the notes or the chunks that can change the file change feed.
func (s FeedStore) Changes() *changefeed.Changes { return s.changes }

// Files reads the file change feed of each vault.
func (s FeedStore) Files() *changefeed.Feed { return changefeed.NewFeed(s.read) }

// VaultStore hands out the registry of the vaults and the records the index keeps for each of them.
type VaultStore struct {
	write          *sql.DB
	read           *sql.DB
	cache          *note.Cache
	feed           *changefeed.Changes
	historyChanges *revisions.Counter[domain.VaultID]
}

func (s VaultStore) Repository() *vault.Repository {
	return vault.NewRepository(s.write).SetChangeHandler(s.cache.Invalidate)
}

// TextVersions is the text versions of every vault. A rebuild of the index reads the vaults again and leaves them as
// they are.
func (s VaultStore) TextVersions() *version.Repository {
	return version.NewRepository(s.read, s.write, s.feed)
}

// History is the writes through the core to the files of every vault. A rebuild of the index leaves it as it is.
func (s VaultStore) History() *historylog.Repository {
	return historylog.NewRepository(s.read, s.write)
}

// HistoryFiles is what the history holds of its files.
func (s VaultStore) HistoryFiles() *historylog.FileRepository {
	return historylog.NewFileRepository(s.read, s.write, s.historyChanges)
}

// VectorFiles is what the index holds of the files of vectors.
func (s VaultStore) VectorFiles() *vectorlog.Repository {
	return vectorlog.NewRepository(s.read, s.write)
}

// OpenTabs is the tabs the window has open on every vault. A rebuild of the index leaves them as they are.
func (s VaultStore) OpenTabs() *opentabs.Repository { return opentabs.NewRepository(s.read, s.write) }

// AbsentFiles is the registry of the files each vault lists and does not hold. A rebuild of the index empties it,
// and the plugin that filled it sends it again.
func (s VaultStore) AbsentFiles() *absent.Repository { return absent.NewRepository(s.read, s.write) }

// SearchFloors is the effective similarity floor of every vault under every recipe. A rebuild of the index leaves it
// as it is.
func (s VaultStore) SearchFloors() *searchpolicy.Repository {
	return searchpolicy.NewRepository(s.read, s.write)
}

// GetOperationResults is the stored results of connection operations, at most maxRows of them. A rebuild of the
// index empties it.
func (s VaultStore) GetOperationResults(maxRows int) *operationresult.Repository {
	return operationresult.NewRepository(s.write, maxRows)
}
