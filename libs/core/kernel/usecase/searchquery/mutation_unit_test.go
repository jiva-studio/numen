package searchquery

import (
	"context"
	"errors"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchsource"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	textdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/text"
	"github.com/jiva-studio/numen/libs/core/kernel/port/contenttypeport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/textport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
)

/* --------------------------------- Fakes ---------------------------------- */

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

/* -------------------------------- texts.go -------------------------------- */

func TestListTextPathsDeduplicatesAndFiltersNotes(t *testing.T) {
	candidates := []domain.SearchResult{
		{Path: "a.md", VersionID: ""},
		{Path: "a.md", VersionID: "v2"},
		{Path: "b.pdf", VersionID: "v1"},
	}
	documents := []searchquery.Document{
		{Path: "a.md", SourceKind: domain.KindNote},
		{Path: "c.md", SourceKind: domain.KindNote},
		{Path: "d.pdf", SourceKind: domain.KindFile},
	}

	paths, versions := listTextPaths(candidates, documents)
	wantPaths := []string{"a.md", "b.pdf", "c.md"}
	if !slices.Equal(paths, wantPaths) {
		t.Fatalf("paths = %v, want %v", paths, wantPaths)
	}
	if versions["a.md"] != "" || versions["b.pdf"] != "v1" || versions["c.md"] != "" {
		t.Fatalf("versions = %v", versions)
	}
	if _, found := versions["d.pdf"]; found {
		t.Fatalf("non-note document d.pdf must not be listed")
	}
}

func TestReadTextVariants(t *testing.T) {
	ctx := t.Context()
	boom := errors.New("boom")

	// Empty version reads note directly.
	got, err := readText(ctx, func(_ context.Context, _ string) ([]byte, error) {
		return []byte("hello"), nil
	}, nil, "a.md", "")
	if err != nil || !got.isRead || got.prose != "hello" || got.version != nil {
		t.Fatalf("note read = (%+v, %v)", got, err)
	}

	// Missing note or non-note returns unread without error.
	for _, sentinel := range []error{fs.ErrNotExist, edit.ErrNotANote} {
		got, err = readText(ctx, func(_ context.Context, _ string) ([]byte, error) {
			return nil, sentinel
		}, nil, "missing.md", "")
		if err != nil || got.isRead {
			t.Fatalf("no-note(%v) = (%+v, %v)", sentinel, got, err)
		}
	}

	// Unexpected note read error propagates.
	if _, err := readText(ctx, func(_ context.Context, _ string) ([]byte, error) {
		return nil, boom
	}, nil, "a.md", ""); !errors.Is(err, boom) {
		t.Fatalf("expected boom, got %v", err)
	}

	// Versioned text with nil texts returns unread without error.
	got, err = readText(ctx, nil, nil, "doc.pdf", "v1")
	if err != nil || got.isRead {
		t.Fatalf("nil texts = (%+v, %v)", got, err)
	}

	// Versioned text missing returns unread without error.
	texts := &stubVaultTexts{
		docs: map[string]domain.VersionText{
			"doc.pdf@v1": {Text: "extracted"},
		},
		errs: map[string]error{
			"doc.pdf@err": boom,
		},
	}
	got, err = readText(ctx, nil, texts, "doc.pdf", "missing")
	if err != nil || got.isRead {
		t.Fatalf("ErrNoText = (%+v, %v)", got, err)
	}

	// Versioned text unexpected error propagates.
	if _, err := readText(ctx, nil, texts, "doc.pdf", "err"); !errors.Is(err, boom) {
		t.Fatalf("expected boom, got %v", err)
	}

	// Versioned text hit returns prose and version pointer.
	got, err = readText(ctx, nil, texts, "doc.pdf", "v1")
	if err != nil || !got.isRead || got.prose != "extracted" || got.version == nil || got.version.Text != "extracted" {
		t.Fatalf("version hit = (%+v, %v)", got, err)
	}
}

func TestTextReaderReadTextsPathsAndErrors(t *testing.T) {
	ctx := t.Context()
	boom := errors.New("boom")

	// Empty inputs do not open readers.
	vr := &stubVaultReaders{}
	tr := textReader{readers: vr}
	out, err := tr.readTexts(ctx, nil, nil)
	if err != nil || len(out) != 0 || vr.opened != 0 {
		t.Fatalf("empty readTexts = (%v, %v, opened=%d)", out, err, vr.opened)
	}

	// VaultReaders.Open error propagates.
	tr = textReader{readers: &stubVaultReaders{err: boom}}
	if _, err := tr.readTexts(ctx, []domain.SearchResult{{Path: "a.md"}}, nil); !errors.Is(err, boom) {
		t.Fatalf("expected readers.Open error, got %v", err)
	}

	// textport.Readers.Open error propagates.
	tr = textReader{
		readers: &stubVaultReaders{reader: &stubVaultReader{}},
		texts:   &stubTextReaders{err: boom},
	}
	if _, err := tr.readTexts(ctx, []domain.SearchResult{{Path: "a.md"}}, nil); !errors.Is(err, boom) {
		t.Fatalf("expected texts.Open error, got %v", err)
	}

	// Canceled context aborts loop.
	cancelCtx, cancel := context.WithCancel(ctx)
	cancel()
	tr = textReader{
		readers: &stubVaultReaders{reader: &stubVaultReader{files: map[string][]byte{"a.md": []byte("x")}}},
	}
	if _, err := tr.readTexts(cancelCtx, []domain.SearchResult{{Path: "a.md"}}, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}

	// Read error wraps path.
	tr = textReader{
		readers: &stubVaultReaders{reader: &stubVaultReader{errs: map[string]error{"bad.md": boom}}},
	}
	if _, err := tr.readTexts(ctx, []domain.SearchResult{{Path: "bad.md"}}, nil); !errors.Is(err, boom) || !strings.Contains(err.Error(), "bad.md") {
		t.Fatalf("expected wrapped bad.md error, got %v", err)
	}

	// Happy path reads both note and versioned document.
	tr = textReader{
		readers: &stubVaultReaders{reader: &stubVaultReader{files: map[string][]byte{"a.md": []byte("note")}}},
		texts:   &stubTextReaders{texts: &stubVaultTexts{docs: map[string]domain.VersionText{"b.pdf@v1": {Text: "pdf"}}}},
	}
	out, err = tr.readTexts(ctx, []domain.SearchResult{{Path: "a.md"}, {Path: "b.pdf", VersionID: "v1"}}, nil)
	if err != nil || out["a.md"].prose != "note" || out["b.pdf"].prose != "pdf" {
		t.Fatalf("happy readTexts = (%+v, %v)", out, err)
	}
}

func TestGetSpanExcerptLineAndProseStart(t *testing.T) {
	if got := getSpan("abcdef", -1, 3); got != "" {
		t.Fatalf("negative start = %q", got)
	}
	if got := getSpan("abcdef", 6, 1); got != "" {
		t.Fatalf("start == len = %q", got)
	}
	if got := getSpan("abcdef", 2, 0); got != "" {
		t.Fatalf("zero length = %q", got)
	}
	if got := getSpan("abcdef", 2, -3); got != "" {
		t.Fatalf("negative length = %q", got)
	}
	if got := getSpan("abcdef", 4, 10); got != "ef" {
		t.Fatalf("clamped span = %q", got)
	}
	if got := getSpan("abcdef", 1, 3); got != "bcd" {
		t.Fatalf("exact span = %q", got)
	}

	// Excerpt <= MaxExcerptBytes returns verbatim.
	exact := strings.Repeat("a", searchquery.MaxExcerptBytes)
	if got := getExcerpt(exact, 0, len(exact)); got != exact {
		t.Fatalf("exact excerpt len = %d", len(got))
	}

	// Excerpt > MaxExcerptBytes trims at UTF-8 rune boundary.
	prefix := strings.Repeat("a", searchquery.MaxExcerptBytes-1)
	withMultiByte := prefix + "я" + "tail"
	got := getExcerpt(withMultiByte, 0, len(withMultiByte))
	if !utf8.ValidString(got) || got != prefix {
		t.Fatalf("utf8 excerpt = %q (len=%d), want len=%d", got, len(got), len(prefix))
	}

	// getProseStart variants.
	if pos := getProseStart("plain text\nline 2"); pos != 0 {
		t.Fatalf("plain = %d", pos)
	}
	if pos := getProseStart("---"); pos != 0 {
		t.Fatalf("no newline = %d", pos)
	}
	if pos := getProseStart("---\nkey: val\n"); pos != 0 {
		t.Fatalf("unclosed = %d", pos)
	}
	fm := "---\ntitle: Hi\n---\nbody\nline2"
	if pos := getProseStart(fm); fm[pos:] != "body\nline2" {
		t.Fatalf("frontmatter remainder = %q", fm[pos:])
	}
	bomCRLF := "\ufeff---\r\nkey: 1\r\n---\r\nprose"
	if pos := getProseStart(bomCRLF); bomCRLF[pos:] != "prose" {
		t.Fatalf("bom+crlf remainder = %q", bomCRLF[pos:])
	}
	eofClose := "---\nkey: 1\n---"
	if pos := getProseStart(eofClose); pos != len(eofClose) {
		t.Fatalf("eofClose = %d, want %d", pos, len(eofClose))
	}

	// getLine counts newlines after frontmatter and clamps offsets.
	if line := getLine(fm, 5); line != 0 {
		t.Fatalf("inside frontmatter line = %d", line)
	}
	if line := getLine(fm, len(fm)-len("line2")); line != 1 {
		t.Fatalf("second prose line = %d", line)
	}
	if line := getLine(fm, 9999); line != 1 {
		t.Fatalf("clamped offset line = %d", line)
	}
}

/* -------------------------------- score.go -------------------------------- */

func TestGetBestSimilarityAndWordScore(t *testing.T) {
	query := []float32{1, 0, 0, 0}
	vectors := map[domain.ChunkID][]byte{
		"short": {127, 0},
		"low":   {0, 127, 0, 0},
		"high":  {127, 0, 0, 0},
		"mid":   {90, 90, 0, 0},
	}
	if got := getBestSimilarity(query, []domain.ChunkID{"missing", "short"}, vectors); got != nil {
		t.Fatalf("expected nil similarity, got %v", *got)
	}
	got := getBestSimilarity(query, []domain.ChunkID{"low", "high", "mid"}, vectors)
	if got == nil || *got < 0.99 {
		t.Fatalf("best similarity = %v, want ~1.0", got)
	}

	// Word score handles negative scores and picks maximum.
	if got := getBestWordScore([]domain.ChunkID{"a"}, map[domain.ChunkID]float64{}); got != nil {
		t.Fatalf("expected nil word score, got %v", *got)
	}
	wordScore := getBestWordScore([]domain.ChunkID{"a", "b", "c"}, map[domain.ChunkID]float64{
		"a": -5.0,
		"b": -2.0,
		"c": -3.5,
	})
	if wordScore == nil || *wordScore != -2.0 {
		t.Fatalf("best word score = %v, want -2.0", wordScore)
	}
}

func TestScorerScoreAndErrors(t *testing.T) {
	ctx := t.Context()
	boom := errors.New("boom")

	// Empty candidates or empty conditions return immediately.
	s := scorer{req: &searchquery.Evaluation{}}
	scores, err := s.score(ctx, nil, nil, nil)
	if err != nil || len(scores) != 0 {
		t.Fatalf("empty candidates = (%v, %v)", scores, err)
	}
	scores, err = s.score(ctx, []domain.SearchResult{{ChunkID: "c1"}}, nil, nil)
	if err != nil || len(scores) != 1 || len(scores[0]) != 0 {
		t.Fatalf("empty conditions = (%v, %v)", scores, err)
	}

	// ListSmallChunks error propagates.
	req := &searchquery.Evaluation{
		Vault: domain.Vault{ID: "v1"},
		Query: searchquery.Query{
			Conditions: []searchquery.Condition{
				{IsMeaning: true, Text: "m"},
				{IsMeaning: false, Text: "w"},
			},
		},
	}
	s = scorer{
		places: &stubChunkPlaces{smallsErr: boom},
		req:    req,
	}
	if _, err := s.score(ctx, []domain.SearchResult{{ChunkID: "c1"}}, nil, nil); !errors.Is(err, boom) {
		t.Fatalf("expected smalls error, got %v", err)
	}

	// ListStoredVectors error propagates.
	s = scorer{
		places: &stubChunkPlaces{vectorsErr: boom},
		req:    req,
	}
	if _, err := s.score(ctx, []domain.SearchResult{{ChunkID: "c1"}}, nil, map[int][]float32{0: {1, 0, 0, 0}}); !errors.Is(err, boom) {
		t.Fatalf("expected vectors error, got %v", err)
	}

	// MatchWords error with ErrInvalidWords wraps as ParseError.
	s = scorer{
		places:  &stubChunkPlaces{},
		matcher: &stubWordMatcher{err: source.ErrInvalidWords},
		words:   &stubWordQueries{},
		req:     req,
	}
	_, err = s.score(ctx, []domain.SearchResult{{ChunkID: "c1"}}, map[string]fileText{}, nil)
	if parseErr, ok := errors.AsType[*searchquery.ParseError](err); !ok || parseErr == nil {
		t.Fatalf("expected ParseError for invalid words, got %v", err)
	}

	// GetWordScores error propagates.
	s = scorer{
		places:  &stubChunkPlaces{},
		matcher: &stubWordMatcher{matched: []bool{true}},
		words:   &stubWordQueries{scoresErr: boom},
		req:     req,
	}
	if _, err := s.score(ctx, []domain.SearchResult{{ChunkID: "c1"}}, map[string]fileText{}, nil); !errors.Is(err, boom) {
		t.Fatalf("expected word scores error, got %v", err)
	}

	// Combined meaning + words scoring with small chunks deduplicated.
	s = scorer{
		places: &stubChunkPlaces{
			smalls: []source.SmallChunk{
				{Chunk: "c1", Small: "c1"},
				{Chunk: "c1", Small: "s1"},
				{Chunk: "unknown", Small: "s2"},
			},
			vectors: []source.StoredVector{
				{Chunk: "c1", Vector: []byte{0, 127, 0, 0}},
				{Chunk: "s1", Vector: []byte{127, 0, 0, 0}},
			},
		},
		matcher: &stubWordMatcher{matched: []bool{true}},
		words:   &stubWordQueries{scores: map[domain.ChunkID]float64{"c1": 1.0, "s1": 4.5}},
		req:     req,
	}
	scores, err = s.score(
		ctx,
		[]domain.SearchResult{{ChunkID: "c1", Path: "a.md", Start: 0, Length: 4}, {ChunkID: "c2", Path: "a.md"}},
		map[string]fileText{"a.md": {prose: "word"}},
		map[int][]float32{0: {1, 0, 0, 0}},
	)
	if err != nil {
		t.Fatalf("combined score error: %v", err)
	}
	if scores[0][0].Similarity == nil || *scores[0][0].Similarity < 0.99 {
		t.Fatalf("c1 similarity = %v", scores[0][0].Similarity)
	}
	if !scores[0][1].IsMatch || scores[0][1].WordScore == nil || *scores[0][1].WordScore != 4.5 {
		t.Fatalf("c1 word score = %+v", scores[0][1])
	}
	if scores[1][1].IsMatch || scores[1][1].WordScore != nil {
		t.Fatalf("c2 should not match when matched slice is shorter: %+v", scores[1][1])
	}
}

/* -------------------------------- sets.go --------------------------------- */

func TestDocumentReaderSetsAndLoadDocuments(t *testing.T) {
	ctx := t.Context()
	boom := errors.New("boom")

	// Heading set does not trigger CountUnreadableFrontmatter.
	contents := &stubNoteContents{
		headings: []searchquery.HeadingEntry{
			{Path: "a.md", Text: "Intro Guide"},
			{Path: "b.md", Text: "Unrelated"},
		},
		unreadable: 3,
	}
	warns := &warnings{}
	r := &documentReader{
		contents: contents,
		warnings: warns,
		req: &searchquery.Evaluation{
			Vault: domain.Vault{ID: "v1"},
			Query: searchquery.Query{
				Sets: []searchquery.SetCondition{
					{Function: searchquery.FunctionHasHeading, Text: "intro guide"},
				},
			},
		},
	}
	if err := r.findSets(ctx); err != nil {
		t.Fatalf("findSets heading: %v", err)
	}
	if contents.countCalls != 0 || len(warns.list) != 0 {
		t.Fatalf("heading set should not count unreadable frontmatter: calls=%d warns=%v", contents.countCalls, warns.list)
	}
	if !r.sets[0]["a.md"] || r.sets[0]["b.md"] {
		t.Fatalf("heading members = %v", r.sets[0])
	}

	// Property set counts unreadable frontmatter and warns when count > 0.
	contents = &stubNoteContents{
		properties: []searchquery.PropertyEntry{
			{Path: "a.md", Value: searchquery.PropertyValue{Kind: searchquery.PropertyString, Text: "done"}},
			{Path: "b.md", Value: searchquery.PropertyValue{Kind: searchquery.PropertyString, Text: "draft"}},
		},
		unreadable: 2,
	}
	warns = &warnings{}
	r = &documentReader{
		contents: contents,
		warnings: warns,
		req: &searchquery.Evaluation{
			Vault: domain.Vault{ID: "v1"},
			Zone:  time.UTC,
			Query: searchquery.Query{
				Sets: []searchquery.SetCondition{
					{
						Function:   searchquery.FunctionProperty,
						Key:        "status",
						Comparison: searchquery.ComparisonEqual,
						Operands:   []searchquery.Value{{Kind: searchquery.ValueString, Text: "done"}},
					},
				},
			},
		},
	}
	if err := r.findSets(ctx); err != nil {
		t.Fatalf("findSets property: %v", err)
	}
	if contents.countCalls != 1 || len(warns.list) != 1 || !strings.Contains(warns.list[0], "2 notes") {
		t.Fatalf("expected unreadable warning, got calls=%d warns=%v", contents.countCalls, warns.list)
	}
	if !r.sets[0]["a.md"] || r.sets[0]["b.md"] {
		t.Fatalf("property members = %v", r.sets[0])
	}

	// Link function with nil links returns ErrNoLinks.
	r.req.Query.Sets = []searchquery.SetCondition{{Function: "isParentOf", Target: "a"}}
	if err := r.findSets(ctx); !errors.Is(err, ErrNoLinks) {
		t.Fatalf("expected ErrNoLinks, got %v", err)
	}

	// CountUnreadableFrontmatter error propagates.
	r.contents = &stubNoteContents{unreadableErr: boom}
	r.req.Query.Sets = []searchquery.SetCondition{{Function: searchquery.FunctionHasProperty, Key: "k"}}
	if err := r.findSets(ctx); !errors.Is(err, boom) {
		t.Fatalf("expected unreadable error, got %v", err)
	}

	// getMembership and getSetPaths choose smallest set and sort paths.
	r.sets = []map[string]bool{
		{"c.md": true, "a.md": true, "b.md": true},
		{"b.md": true, "a.md": true},
	}
	if got := r.getMembership("c.md"); !slices.Equal(got, []bool{true, false}) {
		t.Fatalf("getMembership = %v", got)
	}
	paths, ok := r.getSetPaths([]int{0, 1})
	if !ok || !slices.Equal(paths, []string{"a.md", "b.md"}) {
		t.Fatalf("getSetPaths = (%v, %v)", paths, ok)
	}
	if _, ok := r.getSetPaths(nil); ok {
		t.Fatalf("empty indexes should return ok=false")
	}

	// loadDocuments skips when no compare leaf, deduplicates missing paths, and fills kinds.
	lister := &stubDocumentQueries{
		docs: []searchquery.Document{{Path: "b.md", Title: "B", SourceKind: domain.KindNote}},
	}
	r = &documentReader{
		lister:    lister,
		kinds:     queryKinds{contentTypes: &stubContentTypes{}},
		calls:     &stubDocumentCalls{},
		documents: map[string]searchquery.Document{"a.md": {Path: "a.md"}},
		req: &searchquery.Evaluation{
			Vault: domain.Vault{ID: "v1"},
			Query: searchquery.Query{Root: searchquery.Node{Operator: searchquery.OperatorLeaf, Leaf: searchquery.Leaf{Kind: searchquery.LeafWords}}},
		},
	}
	if err := r.loadDocuments(ctx, []string{"b.md"}); err != nil || len(lister.calls) != 0 {
		t.Fatalf("no compare leaf should skip lister: calls=%d err=%v", len(lister.calls), err)
	}
	r.req.Query.Root = searchquery.Node{
		Operator: searchquery.OperatorAnd,
		Children: []searchquery.Node{
			{Operator: searchquery.OperatorLeaf, Leaf: searchquery.Leaf{Kind: searchquery.LeafCompare}},
		},
	}
	if err := r.loadDocuments(ctx, []string{"a.md", "b.md", "b.md"}); err != nil {
		t.Fatalf("loadDocuments: %v", err)
	}
	if len(lister.calls) != 1 || !slices.Equal(lister.calls[0].Paths, []string{"b.md"}) {
		t.Fatalf("expected deduplicated missing [b.md], got %+v", lister.calls)
	}
	if r.documents["b.md"].Title != "B" {
		t.Fatalf("loaded doc = %+v", r.documents["b.md"])
	}
}

/* ------------------------------- meaning.go ------------------------------- */

func TestMeaningSearchEmbedScanCoarseAndBest(t *testing.T) {
	ctx := t.Context()
	boom := errors.New("boom")

	// embed: no meaning conditions returns nil without calling source.
	src := &stubQuerySource{}
	m := &meaningSearch{
		source:   src,
		warnings: &warnings{},
		req: &searchquery.Evaluation{
			Query: searchquery.Query{Conditions: []searchquery.Condition{{IsMeaning: false, Text: "w"}}},
		},
	}
	if got, err := m.embed(ctx); err != nil || got != nil {
		t.Fatalf("no meaning = (%v, %v)", got, err)
	}

	// embed: error and vector count mismatch.
	m.req.Query.Conditions = []searchquery.Condition{
		{IsMeaning: false, Text: "w"},
		{IsMeaning: true, Text: "m1"},
	}
	src.err = boom
	if _, err := m.embed(ctx); !errors.Is(err, boom) {
		t.Fatalf("expected embed error, got %v", err)
	}
	src.err = nil
	src.vectors = [][]float32{{1, 0}, {0, 1}}
	if _, err := m.embed(ctx); err == nil {
		t.Fatalf("expected count mismatch error")
	}

	// embed: maps to condition index 1.
	src.vectors = [][]float32{{1, 0, 0, 0}}
	embedded, err := m.embed(ctx)
	if err != nil || len(embedded) != 1 || len(embedded[1]) != 4 {
		t.Fatalf("embedded = (%v, %v)", embedded, err)
	}

	// getBest orders by descending similarity, then shorter ChunkID, then lexicographical.
	best := getBest([]similarChunk{
		{id: "10", similarity: 0.8},
		{id: "2", similarity: 0.8},
		{id: "1", similarity: 0.8},
		{id: "99", similarity: 0.9},
	}, 3)
	if !slices.Equal(best, []domain.ChunkID{"99", "1", "2"}) {
		t.Fatalf("getBest = %v", best)
	}

	// keepSimilar skips mismatched length and marks isPastFloor.
	m.req.Floor = 0.5
	kept, pastFloor := m.keepSimilar([]float32{1, 0, 0, 0}, []source.StoredVector{
		{Chunk: "bad", Vector: []byte{1, 2}},
		{Chunk: "low", Vector: []byte{0, 127, 0, 0}},
		{Chunk: "hi", Vector: []byte{127, 0, 0, 0}},
	})
	if !pastFloor || len(kept) != 1 || kept[0].id != "hi" {
		t.Fatalf("keepSimilar = (%+v, pastFloor=%v)", kept, pastFloor)
	}

	// searchCoarse doubles limit up to MaxCoarseCandidates and warns when exhausted.
	vq := &stubVectorQueries{
		coarseFn: func(_ context.Context, _ domain.VaultID, q source.CoarseQuery) ([]domain.ChunkID, error) {
			ids := make([]domain.ChunkID, q.Limit)
			for i := range ids {
				ids[i] = domain.ChunkID("c")
			}
			return ids, nil
		},
		storedFn: func(_ context.Context, _ source.StoredVectorQuery) ([]source.StoredVector, error) {
			return []source.StoredVector{{Chunk: "c", Vector: []byte{127, 0, 0, 0}}}, nil
		},
	}
	warns := &warnings{}
	m = &meaningSearch{
		vectors:  vq,
		warnings: warns,
		filter: func(_ context.Context, _ searchquery.Scope, _ []domain.ChunkID) (map[domain.ChunkID]bool, error) {
			return map[domain.ChunkID]bool{}, nil
		},
		req: &searchquery.Evaluation{
			Vault: domain.Vault{ID: "v1"},
			Floor: 0.5,
			Limits: searchquery.Limits{
				CandidatesPerCondition: 2,
				CoarseOversample:       2,
				MaxCoarseCandidates:    8,
			},
		},
	}
	found, err := m.searchCoarse(ctx, searchquery.Scope{PathPrefixes: []string{"notes/"}}, []float32{1, 0, 0, 0})
	if err != nil || len(found) != 0 {
		t.Fatalf("searchCoarse = (%v, %v)", found, err)
	}
	if len(vq.coarseReq) != 2 || vq.coarseReq[0].Limit != 4 || vq.coarseReq[1].Limit != 8 || vq.coarseReq[0].PathPrefix != "notes/" {
		t.Fatalf("coarse requests = %+v", vq.coarseReq)
	}
	if len(warns.list) != 1 {
		t.Fatalf("expected coarse exhaustion warning, got %v", warns.list)
	}

	// scanVectors returns nil for empty documents and propagates error.
	if got, err := m.scanVectors(ctx, nil, []float32{1, 0, 0, 0}); err != nil || got != nil {
		t.Fatalf("empty scanVectors = (%v, %v)", got, err)
	}
}

/* ------------------------------ documents.go ------------------------------ */

func TestDocumentsListAndFill(t *testing.T) {
	ctx := t.Context()
	boom := errors.New("boom")

	// FillDocuments: empty no-op, error, and populated fields.
	lister := &stubDocumentQueries{}
	u := &EvaluateQuery{documents: lister}
	if err := u.FillDocuments(ctx, domain.Vault{ID: "v1"}, nil); err != nil || len(lister.calls) != 0 {
		t.Fatalf("empty FillDocuments = (%v, calls=%d)", err, len(lister.calls))
	}
	lister.err = boom
	results := []searchquery.SearchResult{{Document: searchquery.Document{Path: "a.md"}}}
	if err := u.FillDocuments(ctx, domain.Vault{ID: "v1"}, results); !errors.Is(err, boom) {
		t.Fatalf("expected FillDocuments error, got %v", err)
	}
	fixed := time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC)
	lister.err = nil
	lister.docs = []searchquery.Document{{Path: "a.md", Title: "Alpha", ModifiedAt: fixed, Size: 42}}
	if err := u.FillDocuments(ctx, domain.Vault{ID: "v1"}, results); err != nil {
		t.Fatalf("FillDocuments: %v", err)
	}
	if results[0].Document.Title != "Alpha" || !results[0].Document.ModifiedAt.Equal(fixed) || results[0].Document.Size != 42 {
		t.Fatalf("filled document = %+v", results[0].Document)
	}

	// listScopeDocuments: every document, narrowed empty set, and limit exceeded.
	r := &documentReader{
		lister:    lister,
		kinds:     queryKinds{contentTypes: &stubContentTypes{}},
		calls:     &stubDocumentCalls{},
		documents: map[string]searchquery.Document{},
		sets:      []map[string]bool{{}},
		req:       &searchquery.Evaluation{Vault: domain.Vault{ID: "v1"}, Limits: searchquery.Limits{MaxDocuments: 1}},
	}
	docs, listed, err := r.listScopeDocuments(ctx, searchquery.Scope{Predicate: searchquery.Node{Operator: searchquery.OperatorAnd}})
	if err != nil || listed || docs != nil {
		t.Fatalf("every doc = (%v, %v, %v)", docs, listed, err)
	}
	docs, listed, err = r.listScopeDocuments(ctx, searchquery.Scope{SetIndexes: []int{0}})
	if err != nil || !listed || docs != nil {
		t.Fatalf("empty narrowed set = (%v, %v, %v)", docs, listed, err)
	}
	lister.docs = []searchquery.Document{{Path: "a.md"}, {Path: "b.md"}}
	docs, listed, err = r.listScopeDocuments(ctx, searchquery.Scope{PathPrefixes: []string{"a"}})
	if err != nil || listed || docs != nil {
		t.Fatalf("over MaxDocuments should fall back to unlisted: (%v, %v, %v)", docs, listed, err)
	}

	// helpers: hasPositiveDocumentLeaf, getChunkTotal, getPaths.
	if hasPositiveDocumentLeaf(searchquery.Node{Operator: searchquery.OperatorLeaf, IsNegated: true, Leaf: searchquery.Leaf{Kind: searchquery.LeafCompare}}) {
		t.Fatalf("negated document leaf must be false")
	}
	if !hasPositiveDocumentLeaf(searchquery.Node{Operator: searchquery.OperatorLeaf, Leaf: searchquery.Leaf{Kind: searchquery.LeafCompare}}) {
		t.Fatalf("positive document leaf must be true")
	}
	if total := getChunkTotal([]searchquery.Document{{ChunkCount: 3}, {ChunkCount: 4}}); total != 7 {
		t.Fatalf("getChunkTotal = %d", total)
	}
	if got := getPaths([]searchquery.Document{{Path: "x"}, {Path: "y"}}); !slices.Equal(got, []string{"x", "y"}) {
		t.Fatalf("getPaths = %v", got)
	}
}

/* ------------------------------ functions.go ------------------------------ */

func TestFunctionCallsFindMatchAndErrors(t *testing.T) {
	ctx := t.Context()
	boom := errors.New("boom")
	q := searchquery.Query{
		Calls: []searchquery.Call{
			{PluginID: "p1", Function: "fnA", IsPositive: true},
			{PluginID: "p1", Function: "fnB", IsPositive: false},
		},
	}
	limits := searchquery.Limits{MaxDocuments: 2}

	// Nil functions with calls returns ErrNoFunctions.
	fc := newFunctionCalls(nil, domain.Vault{ID: "v1"}, q, limits, "g1")
	if err := fc.find(ctx); !errors.Is(err, ErrNoFunctions) {
		t.Fatalf("expected ErrNoFunctions, got %v", err)
	}

	// Invalid arguments wraps into ParseError; canceled ctx returns ctx.Err().
	fc = newFunctionCalls(&stubSearchFunctions{
		findFn: func(_ context.Context, _ searchquery.FunctionCall, _ int) (searchquery.FunctionAnswer, error) {
			return searchquery.FunctionAnswer{}, searchquery.ErrInvalidFunctionArguments
		},
	}, domain.Vault{ID: "v1"}, q, limits, "g1")
	if parseErr, ok := errors.AsType[*searchquery.ParseError](fc.find(ctx)); !ok || parseErr == nil {
		t.Fatalf("expected ParseError")
	}
	cancelCtx, cancel := context.WithCancel(ctx)
	cancel()
	if err := fc.getError(cancelCtx, 0, boom); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}

	// find caches positive call under limit, match only calls non-found call and deduplicates paths.
	var matchCalls [][]string
	fc = newFunctionCalls(&stubSearchFunctions{
		findFn: func(_ context.Context, _ searchquery.FunctionCall, limit int) (searchquery.FunctionAnswer, error) {
			if limit != 3 {
				t.Errorf("find limit = %d, want 3", limit)
			}
			return searchquery.FunctionAnswer{Paths: []string{"a.md"}, Warning: "note"}, nil
		},
		matchFn: func(_ context.Context, _ searchquery.FunctionCall, paths []string) (searchquery.FunctionAnswer, error) {
			matchCalls = append(matchCalls, paths)
			return searchquery.FunctionAnswer{Paths: []string{"b.md", "unasked.md"}, Warning: "warn"}, nil
		},
	}, domain.Vault{ID: "v1"}, q, limits, "g1")
	if err := fc.find(ctx); err != nil {
		t.Fatalf("find: %v", err)
	}
	if err := fc.match(ctx, []string{"a.md", "b.md", "b.md"}); err != nil {
		t.Fatalf("match: %v", err)
	}
	// Second match with same paths must not re-query.
	if err := fc.match(ctx, []string{"a.md", "b.md"}); err != nil {
		t.Fatalf("second match: %v", err)
	}
	if len(matchCalls) != 1 || !slices.Equal(matchCalls[0], []string{"a.md", "b.md"}) {
		t.Fatalf("matchCalls = %v", matchCalls)
	}
	// Duplicate warnings are ignored.
	fc.addWarning("fnA", "note")
	fc.addWarning("fnA", "")
	if len(fc.warning) != 2 {
		t.Fatalf("warnings = %v", fc.warning)
	}
	docA := fc.withCalls(searchquery.Document{Path: "a.md"})
	docB := fc.withCalls(searchquery.Document{Path: "b.md"})
	docU := fc.withCalls(searchquery.Document{Path: "unasked.md"})
	if !slices.Equal(docA.MatchedCalls, []bool{true, false}) {
		t.Fatalf("docA matched = %v", docA.MatchedCalls)
	}
	if !slices.Equal(docB.MatchedCalls, []bool{false, true}) {
		t.Fatalf("docB matched = %v", docB.MatchedCalls)
	}
	if !slices.Equal(docU.MatchedCalls, []bool{false, false}) {
		t.Fatalf("unasked path must not be recorded as matched: %v", docU.MatchedCalls)
	}
}

/* --------------------------- words.go & links.go -------------------------- */

func TestWordSearchAndLinkHelpers(t *testing.T) {
	ctx := t.Context()
	warns := &warnings{}
	ws := &wordSearch{
		warnings: warns,
		req: &searchquery.Evaluation{
			Vault: domain.Vault{ID: "v1"},
			Query: searchquery.Query{Conditions: []searchquery.Condition{{Text: "hello"}}},
			Scopes: []searchquery.Scope{
				{PathPrefixes: []string{"notes/"}},
			},
			Limits: searchquery.Limits{
				CandidatesPerCondition: 2,
				ExactScanChunks:        5,
				MaxCoarseCandidates:    4,
			},
		},
	}

	// newWordQuery: empty listed documents -> false; under limit -> paths; over limit -> prefixes.
	if _, ok := ws.newWordQuery(0, nil, true); ok {
		t.Fatalf("empty listed documents should return ok=false")
	}
	q, ok := ws.newWordQuery(0, []searchquery.Document{{Path: "a.md", ChunkCount: 5}}, true)
	if !ok || !slices.Equal(q.Paths, []string{"a.md"}) {
		t.Fatalf("exact paths query = (%+v, %v)", q, ok)
	}
	q, ok = ws.newWordQuery(0, []searchquery.Document{{Path: "a.md", ChunkCount: 6}}, true)
	if !ok || len(q.Paths) != 0 || !slices.Equal(q.PathPrefixes, []string{"notes/"}) {
		t.Fatalf("over exact scan should use scope prefixes: (%+v, %v)", q, ok)
	}

	// findWords doubles limit up to MaxCoarseCandidates and adds warning.
	var seenLimits []int
	ws.words = &stubWordQueries{
		findFn: func(_ context.Context, _ domain.VaultID, q searchquery.WordQuery) ([]searchquery.WordMatch, error) {
			seenLimits = append(seenLimits, q.Limit)
			matches := make([]searchquery.WordMatch, q.Limit)
			for i := range matches {
				matches[i] = searchquery.WordMatch{Chunk: domain.ChunkID("c")}
			}
			return matches, nil
		},
	}
	ws.filter = func(_ context.Context, _ searchquery.Scope, _ []domain.ChunkID) (map[domain.ChunkID]bool, error) {
		return map[domain.ChunkID]bool{}, nil
	}
	ids, err := ws.findWords(ctx, 0, nil, false)
	if err != nil || len(ids) != 0 || !slices.Equal(seenLimits, []int{2, 4}) || len(warns.list) != 1 {
		t.Fatalf("findWords = (%v, %v, limits=%v, warns=%v)", ids, err, seenLimits, warns.list)
	}

	// links.go helpers: getTargetMessage, markVisited, checkHierarchy.
	if msg, ok := getTargetMessage(&searchquery.AmbiguousTargetError{Target: "x"}); !ok || msg == "" {
		t.Fatalf("AmbiguousTargetError = (%q, %v)", msg, ok)
	}
	if msg, ok := getTargetMessage(&targetError{message: "not a note"}); !ok || msg != "not a note" {
		t.Fatalf("targetError = (%q, %v)", msg, ok)
	}
	if msg, ok := getTargetMessage(searchquery.ErrNoTarget); !ok || msg == "" {
		t.Fatalf("ErrNoTarget = (%q, %v)", msg, ok)
	}
	if _, ok := getTargetMessage(errors.New("other")); ok {
		t.Fatalf("unrelated error should not be target message")
	}

	visited := map[string]bool{"a.md": true}
	fresh := markVisited(visited, []string{"a.md", "b.md", "b.md", "c.md"})
	if !slices.Equal(fresh, []string{"b.md", "c.md"}) {
		t.Fatalf("markVisited = %v", fresh)
	}

	lf := &linkFinder{req: &searchquery.Evaluation{Limits: searchquery.Limits{MaxLinkDepth: 2, MaxDocuments: 3}}}
	if err := lf.checkHierarchy("a.md", 2, 1, 3); err != nil {
		t.Fatalf("at boundary should succeed: %v", err)
	}
	if err := lf.checkHierarchy("a.md", 3, 0, 3); err != nil {
		t.Fatalf("zero fresh past depth should succeed: %v", err)
	}
	if err := lf.checkHierarchy("a.md", 3, 1, 3); !errors.Is(err, searchquery.ErrLimitExceeded) {
		t.Fatalf("past MaxLinkDepth should fail: %v", err)
	}
	if err := lf.checkHierarchy("a.md", 1, 1, 4); !errors.Is(err, searchquery.ErrLimitExceeded) {
		t.Fatalf("past MaxDocuments should fail: %v", err)
	}
}
