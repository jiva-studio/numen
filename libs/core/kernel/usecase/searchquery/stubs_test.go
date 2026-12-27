package searchquery

import (
	"context"
	"io/fs"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchsource"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	textdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/text"
	"github.com/jiva-studio/numen/libs/core/kernel/port/contenttypeport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/textport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

type stubVaultReaders struct {
	reader vaultport.VaultReader
	err    error
	opened int
}

func (s *stubVaultReaders) Open(_ domain.Vault) (vaultport.VaultReader, error) {
	s.opened++
	return s.reader, s.err
}

type stubVaultReader struct {
	vaultport.VaultReader
	files map[string][]byte
	errs  map[string]error
}

func (s *stubVaultReader) Read(_ context.Context, path string) ([]byte, error) {
	if err, ok := s.errs[path]; ok {
		return nil, err
	}
	if raw, ok := s.files[path]; ok {
		return raw, nil
	}
	return nil, fs.ErrNotExist
}

type stubTextReaders struct {
	texts textport.VaultTexts
	err   error
}

func (s *stubTextReaders) Open(_ domain.Vault) (textport.VaultTexts, error) {
	return s.texts, s.err
}

type stubVaultTexts struct {
	textport.VaultTexts
	docs map[string]domain.VersionText
	errs map[string]error
}

func (s *stubVaultTexts) GetVersionText(_ context.Context, path string, id domain.TextVersionID) (domain.VersionText, error) {
	key := path + "@" + string(id)
	if err, ok := s.errs[key]; ok {
		return domain.VersionText{}, err
	}
	if doc, ok := s.docs[key]; ok {
		return doc, nil
	}
	return domain.VersionText{}, textdomain.ErrNoText
}

type stubChunkPlaces struct {
	smalls     []source.SmallChunk
	smallsErr  error
	vectors    []source.StoredVector
	vectorsErr error
}

func (s *stubChunkPlaces) GetEnclosingResults(_ context.Context, _ domain.VaultID, _ []domain.ChunkID) ([]domain.SearchResult, error) {
	return nil, nil
}

func (s *stubChunkPlaces) ListSmallChunks(_ context.Context, _ domain.VaultID, _ []domain.ChunkID) ([]source.SmallChunk, error) {
	return s.smalls, s.smallsErr
}

func (s *stubChunkPlaces) ListStoredVectors(_ context.Context, _ source.StoredVectorQuery) ([]source.StoredVector, error) {
	return s.vectors, s.vectorsErr
}

type stubWordMatcher struct {
	matched []bool
	err     error
	calls   int
}

func (s *stubWordMatcher) MatchWords(_ context.Context, _ string, _ []string) ([]bool, error) {
	s.calls++
	return s.matched, s.err
}

type stubWordQueries struct {
	findFn     func(ctx context.Context, vaultID domain.VaultID, q searchquery.WordQuery) ([]searchquery.WordMatch, error)
	scores     map[domain.ChunkID]float64
	scoresErr  error
	scoreCalls int
}

func (s *stubWordQueries) FindWords(ctx context.Context, vaultID domain.VaultID, q searchquery.WordQuery) ([]searchquery.WordMatch, error) {
	if s.findFn != nil {
		return s.findFn(ctx, vaultID, q)
	}
	return nil, nil
}

func (s *stubWordQueries) GetWordScores(_ context.Context, _ domain.VaultID, _ string, _ []domain.ChunkID) (map[domain.ChunkID]float64, error) {
	s.scoreCalls++
	return s.scores, s.scoresErr
}

type stubDocumentQueries struct {
	stubWordQueries
	docs  []searchquery.Document
	err   error
	calls []searchquery.DocumentQuery
}

func (s *stubDocumentQueries) ListDocuments(_ context.Context, _ domain.VaultID, q searchquery.DocumentQuery) ([]searchquery.Document, error) {
	s.calls = append(s.calls, q)
	return s.docs, s.err
}

type stubNoteContents struct {
	properties    []searchquery.PropertyEntry
	propertiesErr error
	headings      []searchquery.HeadingEntry
	headingsErr   error
	unreadable    int
	unreadableErr error
	countCalls    int
}

func (s *stubNoteContents) ListPropertyValues(_ context.Context, _ domain.VaultID, _ string) ([]searchquery.PropertyEntry, error) {
	return s.properties, s.propertiesErr
}

func (s *stubNoteContents) FindHeadings(_ context.Context, _ domain.VaultID, _ string) ([]searchquery.HeadingEntry, error) {
	return s.headings, s.headingsErr
}

func (s *stubNoteContents) CountUnreadableFrontmatter(_ context.Context, _ domain.VaultID) (int, error) {
	s.countCalls++
	return s.unreadable, s.unreadableErr
}

type stubContentTypes struct {
	contenttypeport.ContentTypeTable
	byPath map[string]domain.ContentType
}

func (s *stubContentTypes) GetContentType(name string) domain.ContentType {
	if s == nil || s.byPath == nil {
		return domain.UnknownContentType
	}
	return s.byPath[name]
}

type stubDocumentCalls struct {
	matchErr error
	matched  [][]string
	markFn   func(d searchquery.Document) searchquery.Document
}

func (s *stubDocumentCalls) withCalls(d searchquery.Document) searchquery.Document {
	if s.markFn != nil {
		return s.markFn(d)
	}
	return d
}

func (s *stubDocumentCalls) match(_ context.Context, paths []string) error {
	s.matched = append(s.matched, paths)
	return s.matchErr
}

type stubQuerySource struct {
	vectors [][]float32
	err     error
	texts   []string
}

func (s *stubQuerySource) Describe() searchsource.Description {
	return searchsource.Description{}
}

func (s *stubQuerySource) EmbedQueries(_ context.Context, texts []string) ([][]float32, error) {
	s.texts = append([]string(nil), texts...)
	return s.vectors, s.err
}

type stubVectorQueries struct {
	coarseFn  func(ctx context.Context, vaultID domain.VaultID, q source.CoarseQuery) ([]domain.ChunkID, error)
	docVecFn  func(ctx context.Context, vaultID domain.VaultID, q searchquery.DocumentVectorQuery) ([]source.StoredVector, error)
	storedFn  func(ctx context.Context, q source.StoredVectorQuery) ([]source.StoredVector, error)
	coarseReq []source.CoarseQuery
}

func (s *stubVectorQueries) FindCoarseCandidates(ctx context.Context, vaultID domain.VaultID, q source.CoarseQuery) ([]domain.ChunkID, error) {
	s.coarseReq = append(s.coarseReq, q)
	if s.coarseFn != nil {
		return s.coarseFn(ctx, vaultID, q)
	}
	return nil, nil
}

func (s *stubVectorQueries) ListDocumentVectors(ctx context.Context, vaultID domain.VaultID, q searchquery.DocumentVectorQuery) ([]source.StoredVector, error) {
	if s.docVecFn != nil {
		return s.docVecFn(ctx, vaultID, q)
	}
	return nil, nil
}

func (s *stubVectorQueries) ListStoredVectors(ctx context.Context, q source.StoredVectorQuery) ([]source.StoredVector, error) {
	if s.storedFn != nil {
		return s.storedFn(ctx, q)
	}
	return nil, nil
}

type stubSearchFunctions struct {
	findFn  func(ctx context.Context, call searchquery.FunctionCall, limit int) (searchquery.FunctionAnswer, error)
	matchFn func(ctx context.Context, call searchquery.FunctionCall, paths []string) (searchquery.FunctionAnswer, error)
}

func (s *stubSearchFunctions) FindDocuments(ctx context.Context, call searchquery.FunctionCall, limit int) (searchquery.FunctionAnswer, error) {
	if s.findFn != nil {
		return s.findFn(ctx, call, limit)
	}
	return searchquery.FunctionAnswer{}, nil
}

func (s *stubSearchFunctions) MatchDocuments(ctx context.Context, call searchquery.FunctionCall, paths []string) (searchquery.FunctionAnswer, error) {
	if s.matchFn != nil {
		return s.matchFn(ctx, call, paths)
	}
	return searchquery.FunctionAnswer{}, nil
}
