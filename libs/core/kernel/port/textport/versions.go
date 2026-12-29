package textport

import (
	"context"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/text"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// VersionReader reads the text versions of one vault. A version is made from the content of a file or
// from a property of a note, and is a version of every file of the vault that has it.
type VersionReader interface {
	// ListContentVersions is the versions made from the content of the hash, the oldest first.
	ListContentVersions(ctx context.Context, hash string) ([]text.Record, error)
	// ListNoteVersions is the versions made from a property the index holds of the note at the path, and those
	// made from a property that are filed at it, the oldest first.
	ListNoteVersions(ctx context.Context, path string) ([]text.Record, error)
	// ListVersionsUnder is the versions filed at a file, or at everything under a folder.
	// The folder "" is the whole vault, with the versions filed at no file.
	ListVersionsUnder(ctx context.Context, path string) ([]text.Record, error)
	// HasContentSize reports whether a version was made from content of the size.
	HasContentSize(ctx context.Context, size int64) (bool, error)
	// ListRootPaths is the files of the vault that have the root, on this device or not. A file that can have it, and
	// whose hash is not known, is one of them.
	ListRootPaths(ctx context.Context, root text.Root) ([]string, error)
}

// VersionWriter records and removes the text versions of one vault, each named by its file.
type VersionWriter interface {
	// SaveVersion records a version, replacing the one of the same file. A version with no path keeps the path the file was filed at.
	SaveVersion(ctx context.Context, version text.Record) error
	// RemoveVersion removes a version. A version that is not there is removed.
	RemoveVersion(ctx context.Context, file string) error
	// SetVersionPath files the version of a file at the path.
	SetVersionPath(ctx context.Context, file, path string) error
	// ClearReading has the next pass over the vault read the text of the files at the paths again.
	ClearReading(ctx context.Context, paths []string) error
	// RecordFilesChanged reports the files as changed to the plugins that follow the changes of the vault.
	RecordFilesChanged(ctx context.Context, paths []string) error
}

// ContentHashes is the hashes recorded for the files of one vault, used to select
// the live version of a file.
type ContentHashes interface {
	// FindContentHash returns the hash recorded for the file at the path, and false when none is.
	FindContentHash(ctx context.Context, path string) (text.ContentHash, bool, error)
	// SaveContentHash records the hash of a file on the index row of its path, where
	// the row has the record's stat or its hash. A file with no row is not recorded.
	SaveContentHash(ctx context.Context, record text.ContentHash) error
}

// TextFiles is the files of the texts of one vault, one for each version, by the names text.CreateFileName gives.
type TextFiles interface {
	// ListTextFiles is the files with their size and modification time. A vault with no text has none.
	ListTextFiles(ctx context.Context) ([]domain.FileStat, error)
	// ReadTextRecord reads the header of a file, with no path. It returns text.ErrNoText for a file that is not there,
	// text.ErrDamagedFile and text.ErrNewerFile.
	ReadTextRecord(ctx context.Context, name string) (text.Record, error)
	// ReadTextFile reads the text of a file and its hash, with the errors of ReadTextRecord.
	ReadTextFile(ctx context.Context, name string) (text.File, error)
	// WriteTextFile writes the segments as the text of the record and returns the name of the file. The hash of the text is
	// computed here. A file that is there already is not written again.
	WriteTextFile(ctx context.Context, record text.Record, segments []domain.TextSegment) (string, error)
	// DeleteTextFile deletes a file. A file that is not there is deleted.
	DeleteTextFile(ctx context.Context, name string) error
}
