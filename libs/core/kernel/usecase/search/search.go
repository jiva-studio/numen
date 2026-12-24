package search

import (
	"context"
	"errors"
	"slices"

	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"

	"golang.org/x/sync/errgroup"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/port/textport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

// defaultLimit is how many results a caller that names no number gets.
const defaultLimit = 20

// defaultExtractors is how many sources a search extracts at once when no limit
// is set. Each one holds its decoded text until its search results are cut, so it is
// also the most decoded sources a search holds.
const defaultExtractors = 4

// lexicalCandidates is how many candidates the words keep for every result
// the search returns, so the answer is among what it ranks.
const lexicalCandidates = 5

// DefaultFloor is the minimum cosine similarity at which a search result counts as an
// answer where neither the query, a stored floor nor the search source names one.
// The similarity a source assigns to texts about different subjects is specific
// to the source, so the value is a starting point.
const DefaultFloor = 0.30

// Parameters selects the participants of a search, the number of candidates each keeps
// and the floor the query names. A participant with no candidates does not run; when none is
// configured, all of them run. Lexical is the words of the index, Named the names of its sections,
// and Sources every search source a plugin provides.
type Parameters struct {
	ChatScope  domain.ChatScope
	Limit      int
	Each       int
	Lexical    int
	Sources    int
	Named      int
	Floor      float64
	IsGrowing  bool
	Kinds      []domain.SourceKind
	PathPrefix string
}

func (p Parameters) fill() Parameters {
	if p.Limit <= 0 {
		p.Limit = defaultLimit
	}
	if p.Each <= 0 {
		p.Each = 1
	}
	if p.Lexical <= 0 && p.Sources <= 0 && p.Named <= 0 {
		p.Lexical = p.Limit * lexicalCandidates
		p.Sources = p.Limit
		p.Named = p.Limit
	}
	return p
}

// Query is what a search asks one participant: the text, the filters, how many search results to rank and
// the floor the query names, zero where the participant applies its own.
type Query struct {
	Text       string
	Kinds      []domain.SourceKind
	PathPrefix string
	Limit      int
	IsGrowing  bool
	Floor      float64
}

// ParticipantResults is the answer of one participant: search results best first. In a leading ranking the first
// search result of a source is shown before the other search results of that source.
type ParticipantResults struct {
	Results   []domain.SearchResult
	IsLeading bool
}

// Participant answers a query with a ranking of search results. The words and the section names of the index
// are participants of the core; a search source of a plugin is another, and all are merged the same way.
type Participant interface {
	Rank(ctx context.Context, v domain.Vault, q Query) (ParticipantResults, error)
}

// VaultPreparer prepares a Search for a vault once it has been found.
type VaultPreparer = func(ctx context.Context, v domain.Vault) (Search, error)

// Search answers a query within one vault. Without a search source only the participants of the core run.
// Extractors is how many sources are extracted at once; the default holds where it is not positive.
type Search struct {
	Collections CollectionRanker
	lookup      vaultport.VaultLookup
	prepare     VaultPreparer
	words       Participant
	names       Participant
	sources     []externalSource
	readers     vaultport.VaultReaders
	texts       textport.Readers
	status      SourceStatus
	Extractors  int
}

// SourceStatus is where a search reports the error a search source answered with, and each answer of a source.
// A source that misses the timeout of one search is neither: the search answers without it. A nil function is
// not called.
type SourceStatus struct {
	ReportFailure  func(error)
	ReportAnswered func()
}

// NewByName creates a Search that resolves the vault and prepares the search over it.
func NewByName(lookup vaultport.VaultLookup, prepare VaultPreparer) Search {
	base := Search{lookup: lookup}
	if prepare == nil {
		prepare = func(context.Context, domain.Vault) (Search, error) { return base, nil }
	}
	base.prepare = prepare
	return base
}

// ExecuteByName resolves the vault and runs the search.
func (u Search) ExecuteByName(ctx context.Context, nameOrPath, query string, p Parameters) ([]domain.SearchResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	v, err := vaultdomain.FindByName(nameOrPath, u.lookup.FindVault)
	if err != nil {
		return nil, err
	}
	runner, err := u.prepare(ctx, v)
	if err != nil {
		return nil, err
	}
	return runner.Execute(ctx, v, query, p)
}

// New returns a search over one vault's index: its words and section names, and the search sources given.
// No source means the installation has none, and the participants of the core answer alone.
// A nil `texts` means only notes return their text.
// `status` receives whether the search sources answer.
func New(queries LexicalQueries, readers vaultport.VaultReaders, texts textport.Readers, sources []Participant, status SourceStatus) Search {
	if status.ReportFailure == nil {
		status.ReportFailure = func(error) {}
	}
	if status.ReportAnswered == nil {
		status.ReportAnswered = func() {}
	}
	if texts == nil {
		texts = noTextReaders{}
	}
	return Search{
		words:      NewWords(queries),
		names:      NewNames(queries),
		sources:    newExternalSources(sources),
		readers:    readers,
		texts:      texts,
		status:     status,
		Extractors: defaultExtractors,
	}
}

// Execute asks the participants the parameters name, merges their rankings by rank,
// and returns one search result per document.
// A chunk that two of them place well outranks one that any of them placed first alone. The rankings are
// fused by reciprocal rank fusion, which does not know which participant answered which ranking. The answer
// keeps at most p.Each search results of one source and p.Limit in all. Each search result carries the
// best similarity and the best word score of every hit at its place, in any ranking.
func (u Search) Execute(ctx context.Context, v domain.Vault, query string, p Parameters) ([]domain.SearchResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	p = p.fill()

	rankings, err := u.rankSources(ctx, v, query, p)
	if err != nil {
		return nil, err
	}
	places := getCollectionPlaces(v.ID, rankings)
	return u.readForQuery(ctx, v, query, places.selectPassages(rankings, p.Each, p.Limit))
}

// CollectionRanker supplies separate rankings for lexical and semantic results.
type CollectionRanker interface {
	RankCollection(context.Context, domain.Vault, string, Parameters) ([]ParticipantResults, error)
}

func (u Search) rankSources(ctx context.Context, v domain.Vault, query string, p Parameters) ([]ParticipantResults, error) {
	if !slices.Contains(p.Kinds, domain.KindChat) {
		return u.rankAll(ctx, v, query, p)
	}
	if u.Collections == nil {
		return nil, errors.New("chat index unavailable")
	}
	rankings, err := u.Collections.RankCollection(ctx, v, query, p)
	if err != nil {
		return nil, err
	}
	p.Kinds = slices.DeleteFunc(slices.Clone(p.Kinds), func(kind domain.SourceKind) bool {
		return kind == domain.KindChat
	})
	if len(p.Kinds) == 0 {
		return rankings, nil
	}
	files, err := u.rankAll(ctx, v, query, p)
	if err != nil {
		return nil, err
	}
	return append(files, rankings...), nil
}

// participantRun is one participant a search asks, with the number of search results it ranks and whether its failure
// fails the search.
type participantRun struct {
	participant Participant
	limit       int
	source      *externalSource
}

func (u Search) getAskedParticipants(p Parameters) []participantRun {
	var out []participantRun
	if p.Lexical > 0 {
		out = append(out, participantRun{participant: u.words, limit: p.Lexical})
	}
	if p.Named > 0 {
		out = append(out, participantRun{participant: u.names, limit: p.Named})
	}
	if p.Sources > 0 {
		for i := range u.sources {
			out = append(out, participantRun{source: &u.sources[i], limit: p.Sources})
		}
	}
	return out
}

func (u Search) rankAll(ctx context.Context, v domain.Vault, query string, p Parameters) ([]ParticipantResults, error) {
	asks := u.getAskedParticipants(p)
	answers := make([]*ParticipantResults, len(asks))
	g, gctx := errgroup.WithContext(ctx)
	for i, one := range asks {
		g.Go(func() error {
			ranking, err := u.rank(gctx, v, one, Query{
				Text: query, Kinds: p.Kinds, PathPrefix: p.PathPrefix, Limit: one.limit, IsGrowing: p.IsGrowing,
				Floor: p.Floor,
			})
			answers[i] = ranking
			return err
		})
	}
	if err := g.Wait(); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	out := make([]ParticipantResults, 0, len(answers))
	for _, one := range answers {
		if one != nil {
			out = append(out, *one)
		}
	}
	return out, nil
}

func (u Search) rank(ctx context.Context, v domain.Vault, one participantRun, q Query) (*ParticipantResults, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if one.source == nil {
		ranking, err := one.participant.Rank(ctx, v, q)
		return &ranking, err
	}
	return u.rankSource(ctx, v, one.source, q)
}

// errUnreadable marks a source that exists but yields no usable text. It is not
// a search failure: the search result is dropped and the others are returned.
var errUnreadable = errors.New("nothing could be read from the source")

// Mode selects one ranking of a search. A hybrid search fuses the rankings of
// all modes into one.
type Mode int

const (
	// Hybrid: all of them, fused into one ranking.
	Hybrid Mode = iota
	// Lexical: what is written, matched as words.
	Lexical
	// Sources: the search sources plugins provide.
	Sources
	// ByName: the names of the sections a source divides into.
	ByName
)

// GetTypingParameters returns the parameters for a search in the given mode
// while the query is being typed: the last word is matched as a prefix.
//
// Every mode other than the given one gets no candidates and does not run.
func GetTypingParameters(mode Mode, limit int) Parameters {
	p := Parameters{Limit: limit, IsGrowing: true}.fill()
	switch mode {
	case Lexical:
		p.Sources, p.Named = 0, 0
	case Sources:
		p.Lexical, p.Named = 0, 0
	case ByName:
		p.Lexical, p.Sources = 0, 0
	case Hybrid:
	}
	return p
}
