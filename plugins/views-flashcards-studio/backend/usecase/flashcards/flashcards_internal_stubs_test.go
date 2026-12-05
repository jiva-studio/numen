package flashcards

import (
	"context"
	"io/fs"
	"slices"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/ports"
)

type stubVaultReaders struct {
	openErr error
	reader  ports.VaultReader
}

func (s stubVaultReaders) Open(_ domain.Vault) (ports.VaultReader, error) {
	if s.openErr != nil {
		return nil, s.openErr
	}
	return s.reader, nil
}

type stubVaultReader struct {
	statFn func(ctx context.Context, path string) (domain.FileStat, error)
	readFn func(ctx context.Context, path string) ([]byte, error)
}

func (s stubVaultReader) StatFile(ctx context.Context, path string) (domain.FileStat, error) {
	return s.statFn(ctx, path)
}

func (s stubVaultReader) Read(ctx context.Context, path string) ([]byte, error) {
	return s.readFn(ctx, path)
}

type stubLinkQueries struct {
	linksErr     error
	backlinksErr error
	links        map[string][]domain.ResolvedLink
	backlinks    map[string][]domain.ResolvedLink
}

func (s stubLinkQueries) ListLinks(_ context.Context, _ domain.VaultID, path string) ([]domain.ResolvedLink, error) {
	if s.linksErr != nil {
		return nil, s.linksErr
	}
	return s.links[path], nil
}

func (s stubLinkQueries) ResolveLinks(context.Context, domain.VaultID, string, []string) (map[string]domain.ResolvedLink, error) {
	return nil, nil
}

func (s stubLinkQueries) ListBacklinks(_ context.Context, _ domain.VaultID, path string) ([]domain.ResolvedLink, error) {
	if s.backlinksErr != nil {
		return nil, s.backlinksErr
	}
	return s.backlinks[path], nil
}

type stubNoteQueries struct {
	hasErr   error
	has      bool
	pathsErr map[domain.NoteType]error
	paths    map[domain.NoteType][]string
	notesErr error
	notes    map[string]domain.NoteRef
	typesErr error
	types    map[string]domain.NoteType
	namesErr error
	names    map[string][]string
}

func (s stubNoteQueries) Has(_ context.Context, _ domain.VaultID) (bool, error) {
	return s.has, s.hasErr
}

func (s stubNoteQueries) ListPathsOfType(
	_ context.Context, _ domain.VaultID, kind domain.NoteType,
) ([]string, error) {
	if err := s.pathsErr[kind]; err != nil {
		return nil, err
	}
	return s.paths[kind], nil
}

func (s stubNoteQueries) GetNotes(
	_ context.Context, _ domain.VaultID, _ []string,
) (map[string]domain.NoteRef, error) {
	if s.notesErr != nil {
		return nil, s.notesErr
	}
	return s.notes, nil
}

func (s stubNoteQueries) GetTypes(
	_ context.Context, _ domain.VaultID, _ []string,
) (map[string]domain.NoteType, error) {
	if s.typesErr != nil {
		return nil, s.typesErr
	}
	return s.types, nil
}

func (s stubNoteQueries) ListNamedPaths(
	_ context.Context, _ domain.VaultID, name string,
) ([]string, error) {
	if s.namesErr != nil {
		return nil, s.namesErr
	}
	return s.names[name], nil
}

func (s stubNoteQueries) GetCardModels(context.Context, domain.VaultID) ([]ports.CardModel, error) {
	return nil, nil
}

type stubLogStores struct {
	openErr error
	store   ports.LogStore
}

func (s stubLogStores) Open(_ domain.Vault) (ports.LogStore, error) {
	if s.openErr != nil {
		return nil, s.openErr
	}
	return s.store, nil
}

type stubLogStore struct {
	listErr   error
	entries   []ports.Entry
	readFn    func(ctx context.Context, run string) ([]byte, error)
	appendErr error
}

func (s stubLogStore) ListLogs(_ context.Context) ([]ports.Entry, error) {
	return s.entries, s.listErr
}

func (s stubLogStore) ReadLog(ctx context.Context, run string) ([]byte, error) {
	if s.readFn != nil {
		return s.readFn(ctx, run)
	}
	return nil, nil
}

func (s stubLogStore) AppendLog(_ context.Context, _ string, _ []byte) error {
	return s.appendErr
}

type stubScheduleStore struct {
	readErr  error
	writeErr error
	data     map[domain.VaultID][]byte
}

func (s *stubScheduleStore) Read(_ context.Context, id domain.VaultID) ([]byte, error) {
	if s.readErr != nil {
		return nil, s.readErr
	}
	raw, ok := s.data[id]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return raw, nil
}

func (s *stubScheduleStore) Write(_ context.Context, id domain.VaultID, data []byte) error {
	if s.writeErr != nil {
		return s.writeErr
	}
	if s.data == nil {
		s.data = make(map[domain.VaultID][]byte)
	}
	s.data[id] = slices.Clone(data)
	return nil
}
