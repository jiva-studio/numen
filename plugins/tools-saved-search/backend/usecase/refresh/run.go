package refresh

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/domain/resultcache"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/textplace"
)

const (
	searchWait      = 30 * time.Second
	staleDebounce   = 2 * time.Second
	searchPageSize  = 100
	scoreKindRerank = "rerank"
	failureProblems = "error.queryProblems"
)

// job is one run of a saved search: the vault, the note, and the priority of its search and whether the
// core shows no task for it.
type job struct {
	vaultID      domain.VaultID
	vault        Vault
	path         string
	priority     host.SearchPriority
	isBackground bool
}

// found is a search that ended: its last state and every page of its results.
type found struct {
	state   host.SearchState
	results []host.SearchResult
}

// runWatch tells the watches of a note that a run of it starts and ends.
type runWatch interface {
	begin(key watchKey)
	end(key watchKey, computedAt time.Time)
}

// runner runs one saved search on the search of the core and writes its result, or the reason it has
// none, into the cache file of its note. records keeps two writes of one cache file apart.
type runner struct {
	log     ports.Log
	clock   ports.Clock
	records *recordLock
	watches runWatch
	tasks   *refreshTasks
}

// recordLock orders invalidation and writes. Each vault has at most one run in flight.
type recordLock struct {
	sync.Mutex
	generations map[domain.VaultID]uint64
}

func (l *recordLock) getGeneration(vault domain.VaultID) uint64 {
	l.Lock()
	defer l.Unlock()
	return l.generations[vault]
}

func (r *runner) run(ctx context.Context, one job) (resultcache.Record, error) {
	r.watches.begin(watchKey{vault: one.vaultID, path: one.path})
	return r.runBegun(ctx, one)
}

func (r *runner) runBegun(ctx context.Context, one job) (resultcache.Record, error) {
	key := watchKey{vault: one.vaultID, path: one.path}
	var written resultcache.Record
	defer func() { r.watches.end(key, written.ComputedAt) }()

	raw, stat, err := one.vault.Notes.Read(ctx, one.path)
	if err != nil {
		written = r.recordFailure(ctx, one, r.findFileName(ctx, one), err)
		return written, err
	}
	want := readTarget(stat, raw)
	name := resultcache.GetFileName(want.definition.ID, one.path)
	if len(want.problems) > 0 {
		written, err = r.recordProblems(ctx, one, name, want, want.problems)
		return written, err
	}
	start := host.SearchStart{Query: want.definition.Query, Priority: one.priority, IsBackground: one.isBackground}
	generation := r.records.getGeneration(one.vaultID)
	result, err := r.runSearch(ctx, one.vault.Search, start)
	switch {
	case err != nil:
		written = r.recordFailure(ctx, one, name, err)
		return written, err
	case len(result.state.Errors) > 0:
		written, err = r.recordProblems(ctx, one, name, want, convertSearchProblems(result.state.Errors))
		return written, err
	}
	written, err = r.write(ctx, one, name, newRecord(one.path, want, result, getNow(r.clock)), generation)
	if err == nil && !one.isBackground {
		if clearErr := r.tasks.clear(context.WithoutCancel(ctx), one.vaultID, one.path); clearErr != nil {
			r.log.Debug("saved search: clear the failed refresh", "vault", one.vaultID, "path", one.path, "error", clearErr)
		}
	}
	return written, err
}

func (r *runner) runSearch(ctx context.Context, search ports.Search, start host.SearchStart) (found, error) {
	id, err := search.StartSearch(ctx, start)
	if err != nil {
		return found{}, err
	}
	defer func() {
		if err := search.DeleteSearch(context.WithoutCancel(ctx), id); err != nil {
			r.log.Debug("saved search: remove a search", "id", id, "error", err)
		}
	}()
	read := host.SearchRead{Wait: searchWait, PageSize: searchPageSize, PageToken: ""}
	state, err := search.GetSearch(ctx, id, read)
	for err == nil && state.IsRunning {
		state, err = search.GetSearch(ctx, id, read)
	}
	if err != nil {
		return found{}, err
	}
	if len(state.Errors) > 0 {
		return found{state: state, results: nil}, nil
	}
	results := slices.Clone(state.Results)
	for token := state.NextPageToken; token != ""; {
		page, err := search.GetSearch(ctx, id, host.SearchRead{Wait: 0, PageSize: searchPageSize, PageToken: token})
		if err != nil {
			return found{}, err
		}
		results = append(results, page.Results...)
		state.IsStale = state.IsStale || page.IsStale
		token = page.NextPageToken
	}
	return found{state: state, results: results}, nil
}

func (r *runner) findFileName(ctx context.Context, one job) string {
	refs, err := one.vault.Lookup.GetNotes(ctx, []string{one.path})
	if err != nil {
		return resultcache.GetFileName("", one.path)
	}
	return resultcache.GetFileName(refs[one.path].ID, one.path)
}

func (r *runner) markStale(ctx context.Context, vault domain.VaultID, v Vault, searches []search) error {
	now := getNow(r.clock)
	r.records.Lock()
	defer r.records.Unlock()
	r.records.generations[vault]++
	for _, one := range searches {
		record, hasRecord, err := readRecord(ctx, v, one.name)
		if err != nil {
			return err
		}
		if !hasRecord || record.StaleSince != nil {
			continue
		}
		record.StaleSince = &now
		if err := writeRecord(ctx, v, one.name, record); err != nil {
			return err
		}
	}
	return nil
}

func (r *runner) write(ctx context.Context, one job, name string, record resultcache.Record, generation uint64) (resultcache.Record, error) {
	r.records.Lock()
	defer r.records.Unlock()
	if r.records.generations[one.vaultID] != generation {
		record.StaleSince = &record.ComputedAt
	}
	if err := writeRecord(ctx, one.vault, name, record); err != nil {
		return resultcache.Record{}, err
	}
	return record, nil
}

func (r *runner) recordProblems(ctx context.Context, one job, name string, want target, problems []resultcache.Problem) (resultcache.Record, error) {
	r.records.Lock()
	defer r.records.Unlock()
	record, hasRecord, err := readRecord(ctx, one.vault, name)
	if err != nil {
		return resultcache.Record{}, err
	}
	if !hasRecord {
		record = newEmptyRecord(one.path)
	}
	now := getNow(r.clock)
	record.QueryHash, record.Errors = want.queryHash, problems
	record.FailedAt, record.Failure = &now, failureProblems
	if record.StaleSince == nil {
		record.StaleSince = &now
	}
	if err := writeRecord(ctx, one.vault, name, record); err != nil {
		return resultcache.Record{}, err
	}
	return record, nil
}

func (r *runner) recordFailure(ctx context.Context, one job, name string, failure error) resultcache.Record {
	if ctx.Err() != nil || errors.Is(failure, context.Canceled) || errors.Is(failure, host.ErrNotExist) {
		return resultcache.Record{}
	}
	r.records.Lock()
	defer r.records.Unlock()
	record, hasRecord, err := readRecord(ctx, one.vault, name)
	if err != nil {
		return resultcache.Record{}
	}
	// gomutants:disable-next-line EXPRESSION_REMOVE reason="a missing record has a zero computation time"
	if !hasRecord || record.ComputedAt.IsZero() {
		record = newEmptyRecord(one.path)
	}
	now := getNow(r.clock)
	record.FailedAt, record.Failure = &now, failure.Error()
	if record.StaleSince == nil {
		record.StaleSince = &now
	}
	if err := writeRecord(ctx, one.vault, name, record); err != nil {
		return resultcache.Record{}
	}
	return record
}

func writeRecord(ctx context.Context, vault Vault, name string, record resultcache.Record) error {
	raw, err := vault.Records.Encode(record)
	if err != nil {
		return err
	}
	return vault.Store.Write(ctx, name, raw)
}

func newEmptyRecord(notePath string) resultcache.Record {
	return resultcache.Record{
		Path: notePath, QueryHash: "", Floor: 0, ComputedAt: time.Time{}, StaleSince: nil, FailedAt: nil, Failure: "",
		Order: "", Reranker: "", IndexGeneration: "", Results: []resultcache.Result{}, Warnings: []resultcache.Warning{}, Errors: []resultcache.Problem{},
	}
}

func newRecord(notePath string, want target, result found, now time.Time) resultcache.Record {
	record := newEmptyRecord(notePath)
	record.QueryHash, record.ComputedAt = want.queryHash, now
	record.Floor, record.IndexGeneration = result.state.Floor, result.state.IndexGeneration
	record.Order = resultcache.OrderFused
	if result.state.ScoreKind == scoreKindRerank {
		record.Order = resultcache.OrderReranked
	}
	if len(result.state.Reranks) > 0 {
		record.Reranker = result.state.Reranks[0].ConnectionName
	}
	if result.state.IsStale {
		record.StaleSince = &now
	}
	for _, one := range result.results {
		record.Results = append(record.Results, newResult(one))
	}
	for _, one := range result.state.Warnings {
		record.Warnings = append(record.Warnings, resultcache.Warning(one))
	}
	return record
}

func newResult(one host.SearchResult) resultcache.Result {
	result := resultcache.Result{
		Path: one.Path, Title: one.Title, Kind: one.Kind, Place: nil, Text: one.Text, Start: one.Start, Length: one.Length,
		Line: one.MatchLine + 1, URI: textplace.FormatNoteAddress(one.Path), Score: one.Score, IsWholeFile: one.IsWholeFile,
	}
	if !one.IsWholeFile {
		result.URI = textplace.FormatAddress(one.Path, one.Start, one.Length)
		result.Place = newPlace(one)
	}
	return result
}

func newPlace(one host.SearchResult) *resultcache.Place {
	s := textplace.GetSelector(one.Selector)
	if s.IsEmpty() {
		return nil
	}
	place := &resultcache.Place{Page: s.Page, PositionSeconds: nil, EndSeconds: nil, CFI: s.CFI, Chapter: ""}
	if s.CFI != "" {
		place.Chapter = one.PlaceLabel
	}
	if len(s.T) > 0 {
		place.PositionSeconds = &s.T[0]
	}
	if len(s.T) > 1 {
		place.EndSeconds = &s.T[1]
	}
	return place
}

func convertSearchProblems(problems []host.SearchProblem) []resultcache.Problem {
	converted := make([]resultcache.Problem, len(problems))
	for i, problem := range problems {
		converted[i] = resultcache.Problem(problem)
	}
	return converted
}
