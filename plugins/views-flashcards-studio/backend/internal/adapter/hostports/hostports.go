// Package hostports answers the ports of the use cases from the vault the host lets the plugin work.
package hostports

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"syscall"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/format"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/ports"
)

// reviewLogSuffix is what a file of review answers is named with.
const reviewLogSuffix = ".jsonl"

// Ports is every port the use cases take, answered by one host vault and the plugin's folder of its
// store.
type Ports struct {
	Readers          ports.VaultReaders
	Writers          ports.VaultWriters
	Notes            Notes
	Links            ports.LinkQueries
	Problems         ports.ProblemQueries
	Logs             ports.LogStores
	GetScheduleStore func(name string) ports.ScheduleStore
}

// New returns the ports over the host vault and the plugin's folder. A call on a
// vault names it by identity, so the same ports serve a window for one vault and a
// window that counts all of them.
func New(vaults func(domain.VaultID) ports.HostVault, store func(domain.VaultID) ports.HostFolder) Ports {
	return Ports{
		Readers:          Readers{GetVault: vaults},
		Writers:          Writers{GetVault: vaults},
		Notes:            Notes{GetVault: vaults},
		Links:            Links{GetVault: vaults},
		Problems:         Problems{GetVault: vaults},
		Logs:             Logs{Store: store},
		GetScheduleStore: func(name string) ports.ScheduleStore { return Schedules{GetVault: vaults, Name: name} },
	}
}

// Readers opens the files of a vault for reading.
type Readers struct {
	GetVault func(domain.VaultID) ports.HostVault
}

func (r Readers) Open(v domain.Vault) (ports.VaultReader, error) {
	return reader{vault: r.GetVault(v.ID).Files}, nil
}

type reader struct{ vault host.FileReader }

func (r reader) StatFile(ctx context.Context, path string) (domain.FileStat, error) {
	pos, err := r.vault.StatFile(ctx, path)
	return pos, readError(err)
}

func (r reader) Read(ctx context.Context, path string) ([]byte, error) {
	content, _, err := r.vault.Read(ctx, path)
	return content, readError(err)
}

// Writers opens the files of a vault for writing.
type Writers struct {
	GetVault func(domain.VaultID) ports.HostVault
}

func (w Writers) Open(v domain.Vault) (ports.VaultWriter, error) {
	return writer{vault: w.GetVault(v.ID).Writer}, nil
}

// Lock takes the write lock of the vault v and returns the function that releases it.
func (w Writers) Lock(ctx context.Context, v domain.Vault) (func() error, error) {
	return w.GetVault(v.ID).Writer.Lock(ctx)
}

type writer struct{ vault host.FileWriter }

func (w writer) Write(ctx context.Context, path string, content []byte, stat domain.FileStat) (domain.FileStat, error) {
	pos, err := w.vault.Write(ctx, path, content, stat)
	return pos, writeError(err)
}

func (w writer) Create(ctx context.Context, path string, content []byte) error {
	return writeError(w.vault.Create(ctx, path, content))
}

func readError(err error) error {
	switch {
	case errors.Is(err, host.ErrAlreadyExists):
		return ports.ErrAlreadyExists
	case errors.Is(err, host.ErrLockedByAnother):
		return ports.ErrLockedByAnother
	}
	return err
}

func writeError(err error) error {
	// A file standing where a folder of the path must be is a file in the way, the same as a file
	// standing where the note itself would go.
	if errors.Is(err, syscall.ENOTDIR) {
		return ports.ErrAlreadyExists
	}
	return readError(err)
}

// Notes answers queries about a vault's notes from the index.
type Notes struct {
	GetVault func(domain.VaultID) ports.HostVault
}

func (n Notes) GetNotes(ctx context.Context, id domain.VaultID, paths []string) (map[string]domain.NoteRef, error) {
	return n.GetVault(id).Notes.GetNotes(ctx, paths)
}

func (n Notes) GetTypes(ctx context.Context, id domain.VaultID, paths []string) (map[string]domain.NoteType, error) {
	return n.GetVault(id).Notes.GetTypes(ctx, paths)
}

func (n Notes) ListPathsOfType(ctx context.Context, id domain.VaultID, noteType domain.NoteType) ([]string, error) {
	return n.GetVault(id).Notes.ListPathsOfType(ctx, noteType)
}

// GetTitle returns the title of the note at path, or "" for an empty path or a note the index does not know.
func (n Notes) GetTitle(ctx context.Context, id domain.VaultID, path string) string {
	if path == "" {
		return ""
	}
	found, err := n.GetNotes(ctx, id, []string{path})
	if err != nil {
		return ""
	}
	return found[path].Title
}

// GetCardModels lists the notes of the card model type with their titles, by path.
func (n Notes) GetCardModels(ctx context.Context, id domain.VaultID) ([]ports.CardModel, error) {
	vault := n.GetVault(id).Notes
	paths, err := vault.ListPathsOfType(ctx, format.TypeCardModel)
	if err != nil {
		return nil, err
	}
	titled, err := vault.GetNotes(ctx, paths)
	if err != nil {
		return nil, err
	}
	out := make([]ports.CardModel, 0, len(paths))
	for _, path := range paths {
		out = append(out, ports.CardModel{Path: path, Title: titled[path].Title})
	}
	return out, nil
}

func (n Notes) ListNamedPaths(ctx context.Context, id domain.VaultID, name string) ([]string, error) {
	return n.GetVault(id).Notes.ListNamedPaths(ctx, name)
}

// Has reports whether the index contains the vault.
func (n Notes) Has(ctx context.Context, id domain.VaultID) (bool, error) {
	state, err := n.GetVault(id).Index.EnsureIndexed(ctx)
	if errors.Is(err, host.ErrUnknownVault) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return state.Status == host.Indexed, nil
}

// Links answers queries about a vault's links from the index.
type Links struct {
	GetVault func(domain.VaultID) ports.HostVault
}

// ListLinks returns the links that the note at from contains.
func (l Links) ListLinks(ctx context.Context, id domain.VaultID, from string) ([]domain.ResolvedLink, error) {
	return l.GetVault(id).Links.ListLinks(ctx, from)
}

// ListBacklinks returns the links that point at the note at to.
func (l Links) ListBacklinks(ctx context.Context, id domain.VaultID, to string) ([]domain.ResolvedLink, error) {
	return l.GetVault(id).Links.ListBacklinks(ctx, to)
}

// ResolveLinks resolves rawLinks as written in the note at from.
func (l Links) ResolveLinks(ctx context.Context, id domain.VaultID, from string, rawLinks []string) (map[string]domain.ResolvedLink, error) {
	return l.GetVault(id).Links.ResolveLinks(ctx, from, rawLinks)
}

// Problems answers what parsing a vault's files turned up.
type Problems struct {
	GetVault func(domain.VaultID) ports.HostVault
}

func (p Problems) ListParseProblems(ctx context.Context, id domain.VaultID) ([]domain.VaultProblem, error) {
	return p.GetVault(id).Index.ListParseProblems(ctx)
}

// Logs opens the plugin's folder of a vault's store, which the answers are kept in.
type Logs struct {
	Store func(domain.VaultID) ports.HostFolder
}

func (l Logs) Open(v domain.Vault) (ports.LogStore, error) {
	return store{folder: l.Store(v.ID)}, nil
}

type store struct{ folder ports.HostFolder }

func buildFileName(run string) string { return run + reviewLogSuffix }

func (s store) ReadLog(ctx context.Context, run string) ([]byte, error) {
	content, err := s.folder.Read(ctx, buildFileName(run))
	return content, readError(err)
}

func (s store) AppendLog(ctx context.Context, run string, content []byte) error {
	return readError(s.folder.Append(ctx, buildFileName(run), content))
}

func (s store) ListLogs(ctx context.Context) ([]ports.Entry, error) {
	target, err := s.folder.List(ctx)
	if err != nil {
		return nil, readError(err)
	}
	out := make([]ports.Entry, 0, len(target))
	for _, one := range target {
		id, isLog := strings.CutSuffix(one.Name, reviewLogSuffix)
		if !isLog {
			continue
		}
		out = append(out, ports.Entry{Run: id, Size: int(one.Size)})
	}
	return out, nil
}

// Schedules keeps what was worked out for a vault in the cache the host holds for the plugin, under
// a name.
type Schedules struct {
	GetVault func(domain.VaultID) ports.HostVault
	Name     string
}

func (s Schedules) Read(ctx context.Context, id domain.VaultID) ([]byte, error) {
	content, found, err := s.GetVault(id).Cache.ReadCache(ctx, s.Name)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, fs.ErrNotExist
	}
	return content, nil
}

func (s Schedules) Write(ctx context.Context, id domain.VaultID, content []byte) error {
	return s.GetVault(id).Cache.WriteCache(ctx, s.Name, content)
}
