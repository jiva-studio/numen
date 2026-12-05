// Package ports defines what the plugin's use cases require of the vault they
// operate on, the cached results kept between launches, and the clock.
//
// A use case orchestrates these and does not depend on how the host implements
// them.
package ports

import (
	"context"
	"errors"
	"io/fs"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/edit"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
)

var (
	// ErrStale is returned by a write when the file to be replaced differs from the
	// one the caller read.
	ErrStale = edit.ErrStale
	// ErrNotANote is what a path gets when there is a file at it and the vault does not hold it as a
	// note.
	ErrNotANote = edit.ErrNotANote
	// ErrAlreadyExists is returned when creating a file that already exists.
	ErrAlreadyExists = errors.New("a file is already there")
	// ErrLockedByAnother is what a name gets when a program outside this one has the file.
	ErrLockedByAnother = errors.New("the file is held by another program")
	// ErrNotExist is what a file that is not there gets.
	ErrNotExist = fs.ErrNotExist
	// ErrPermission is what a file the host refuses access to gets.
	ErrPermission = fs.ErrPermission
)

// Clock gets what time it is. A use case that takes none has none.
type Clock interface {
	Now() time.Time
}

// Entropy fills the random bits of the identifiers a use case mints.
type Entropy interface {
	Fill(b []byte)
}

// VaultReader is what a use case reads of one vault's files.
type VaultReader interface {
	// StatFile returns the file's stat without opening it. It returns fs.ErrNotExist
	// for a missing file and ErrNotANote for one the vault does not hold as a note.
	StatFile(ctx context.Context, path string) (domain.FileStat, error)
	// Read returns the bytes of the file.
	Read(ctx context.Context, path string) ([]byte, error)
}

// VaultReaders opens one vault's files for reading. Which vault a use case works on is decided while
// it runs.
type VaultReaders interface {
	Open(v domain.Vault) (VaultReader, error)
}

// VaultWriter is what a use case changes in one vault's files.
type VaultWriter interface {
	// Write replaces the file if it still matches the file stat, and
	// returns ErrStale when it does not. An empty file stat requires that the file does not exist.
	Write(ctx context.Context, path string, content []byte, stat domain.FileStat) (domain.FileStat, error)
	// Create makes a file that is not there, else it returns ErrAlreadyExists.
	Create(ctx context.Context, path string, content []byte) error
}

// VaultWriters opens one vault's files for writing.
type VaultWriters interface {
	Open(v domain.Vault) (VaultWriter, error)
	// Lock holds the vault's writers until the release is called. The release returns the failure to
	// release.
	Lock(ctx context.Context, v domain.Vault) (release func() error, err error)
}

// CardModelQueries lists the card models of a vault.
type CardModelQueries interface {
	GetCardModels(ctx context.Context, vaultID domain.VaultID) ([]CardModel, error)
}

// IndexQueries reports whether the index holds a vault.
type IndexQueries interface {
	Has(ctx context.Context, vaultID domain.VaultID) (bool, error)
}

// NoteRefQueries returns the notes at paths from the index.
type NoteRefQueries interface {
	GetNotes(ctx context.Context, vaultID domain.VaultID, paths []string) (map[string]domain.NoteRef, error)
}

// NoteTypeQueries returns the types of the notes at paths from the index.
type NoteTypeQueries interface {
	GetTypes(ctx context.Context, vaultID domain.VaultID, paths []string) (map[string]domain.NoteType, error)
}

// TypePathQueries returns the paths of the notes of one type from the index.
type TypePathQueries interface {
	ListPathsOfType(ctx context.Context, vaultID domain.VaultID, noteType domain.NoteType) ([]string, error)
}

// NameQueries returns the paths of the notes that a name resolves to.
type NameQueries interface {
	ListNamedPaths(ctx context.Context, vaultID domain.VaultID, name string) ([]string, error)
}

// LinkQueries is what the index provides about a vault's links.
type LinkQueries interface {
	ListLinks(ctx context.Context, vaultID domain.VaultID, from string) ([]domain.ResolvedLink, error)
	ListBacklinks(ctx context.Context, vaultID domain.VaultID, to string) ([]domain.ResolvedLink, error)
	// ResolveLinks returns the target of each address written in a note, keyed by
	// the address as written. An address that resolves to nothing is absent.
	ResolveLinks(ctx context.Context, vaultID domain.VaultID, from string, rawLinks []string) (map[string]domain.ResolvedLink, error)
}

// ProblemQueries is what parsing a vault's files turned up.
type ProblemQueries interface {
	ListParseProblems(ctx context.Context, vaultID domain.VaultID) ([]domain.VaultProblem, error)
}

// Entry is one file of review answers: the run that wrote it, and how many bytes it holds.
type Entry struct {
	Run  string
	Size int
}

// LogStore is one vault's files of review answers, one to a run, which the plugin cannot make
// again.
type LogStore interface {
	// ReadLog returns the answers a run wrote.
	ReadLog(ctx context.Context, run string) ([]byte, error)
	// AppendLog adds to the answers of a run, making its file if it is not there.
	AppendLog(ctx context.Context, run string, content []byte) error
	// ListLogs reports the files of review answers.
	ListLogs(ctx context.Context) ([]Entry, error)
}

// LogStores opens one vault's files of review answers.
type LogStores interface {
	Open(v domain.Vault) (LogStore, error)
}

// ScheduleStore keeps what was worked out for a vault between launches. It belongs to the
// installation and can be made again.
type ScheduleStore interface {
	// Read returns what is kept, or fs.ErrNotExist.
	Read(ctx context.Context, vaultID domain.VaultID) ([]byte, error)
	Write(ctx context.Context, vaultID domain.VaultID, content []byte) error
}

// AnswerFormat is the lines of the log of answers.
type AnswerFormat interface {
	// ReadAnswers returns the answers a file of the log holds and the number of lines it could not use.
	ReadAnswers(raw []byte) (answers []review.Answer, skipped int)
	// WriteAnswer returns the line of the log that holds the answer, with its newline.
	WriteAnswer(a review.Answer) ([]byte, error)
}

// CountsFormat is the log of answers and the cache of the counted days.
type CountsFormat interface {
	AnswerFormat
	DecodeCounts(raw []byte) (review.CountsCache, error)
	EncodeCounts(cache review.CountsCache) ([]byte, error)
}

// SchedulesFormat is the log of answers and the cache of the schedules.
type SchedulesFormat interface {
	AnswerFormat
	DecodeSchedules(raw []byte) (review.SchedulesCache, error)
	EncodeSchedules(cache review.SchedulesCache) ([]byte, error)
}

// ReviewFormat is the formats the review use cases read and write: the log of answers and the caches of
// the schedules and of the counted days.
type ReviewFormat interface {
	SchedulesFormat
	CountsFormat
}

// ScheduleAlgorithm is the algorithm that schedules a card at the retention a preset requests.
type ScheduleAlgorithm interface {
	GetName() string
	CreateScheduler(retention float64) review.Scheduler
}

// CardModel is one card model as a caller choosing between them sees it: where the file is, and what it is
// called.
type CardModel struct {
	Path  string
	Title string
}

// PresetReads is a run of reads over the presets of one vault, each preset note read once for the
// run.
type PresetReads interface {
	// HasLinks reports whether the links of a deck can be resolved. Without them every deck is
	// scheduled by the defaults.
	HasLinks() bool
	// ListBacklinks returns the links that point at the note at path.
	ListBacklinks(ctx context.Context, vault domain.VaultID, path string) ([]domain.ResolvedLink, error)
	// GetForDeck returns the preset the deck at path is scheduled by.
	GetForDeck(ctx context.Context, v domain.Vault, deck string) (review.PresetNote, error)
	// GetPreset returns the preset at path.
	GetPreset(ctx context.Context, v domain.Vault, path string) (review.PresetNote, error)
}

// Ticker fires on its channel after each interval until it is stopped.
type Ticker interface {
	GetChannel() <-chan time.Time
	Reset(d time.Duration)
	Stop()
}

// Tickers creates the tickers a stream marks its idle intervals by.
type Tickers interface {
	CreateTicker(d time.Duration) Ticker
}
