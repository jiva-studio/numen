package chunk

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/sqlwrite"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vector"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"golang.org/x/text/unicode/norm"
)

// Search finds the chunks of a vault that match words or a meaning.
type Search struct{ db *sql.DB }

// NewSearch creates the search over the read pool.
func NewSearch(db *sql.DB) *Search { return &Search{db: db} }

// FindLexical is a word search: the chunks of one vault whose text matches the
// query, best first, each with its word score. A raw query FTS5 cannot parse
// returns source.ErrInvalidWords.
//
// The result is the large chunk enclosing each hit, which is what a result
// displays.
func (q *Search) FindLexical(ctx context.Context, vaultID domain.VaultID, query source.LexicalQuery) ([]domain.SearchResult, error) {
	if query.Limit <= 0 {
		// How many candidates to keep is a retrieval decision. The caller makes
		// it, and arriving here without one is a mistake in the caller.
		return nil, fmt.Errorf("a search by words needs a positive limit, got %d", query.Limit)
	}
	return q.findResults(ctx, vaultID, query, resultStatements{all: lexicalSQL, kinds: lexicalKindsSQL, hasWordScore: true})
}

// GetNamedSections returns the sections of one vault whose names match the
// query, best first.
//
// A section is represented by the chunk it opens, so a result is the chapter
// about the query and not the paragraph that repeats the name most often.
func (q *Search) GetNamedSections(ctx context.Context, vaultID domain.VaultID, query source.LexicalQuery) ([]domain.SearchResult, error) {
	if query.Limit <= 0 {
		return nil, fmt.Errorf("a search by name needs a positive limit, got %d", query.Limit)
	}
	return q.findResults(ctx, vaultID, query, resultStatements{all: sectionsSQL, kinds: sectionsKindsSQL})
}

// resultStatements is a full-text statement over every source, its variant
// limited to sources of some kinds, and whether its last column is a word score.
type resultStatements struct {
	all          string
	kinds        string
	hasWordScore bool
}

func getExpression(query source.LexicalQuery) string {
	if query.IsRaw {
		return strings.TrimSpace(query.Text)
	}
	return BuildExpression(query.Text, query.IsGrowing)
}

func (q *Search) findResults(ctx context.Context, vaultID domain.VaultID, query source.LexicalQuery, search resultStatements) ([]domain.SearchResult, error) {
	expression := getExpression(query)
	if expression == "" {
		return nil, nil
	}
	vault, err := getVaultRow(ctx, q.db, vaultID)
	if errors.Is(err, errNoVault) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	found, err := q.readResults(ctx, vault, expression, query, search)
	if query.IsRaw && isQueryError(err) {
		return nil, fmt.Errorf("%w: %w", source.ErrInvalidWords, err)
	}
	return found, err
}

func (q *Search) readResults(ctx context.Context, vault int64, expression string, query source.LexicalQuery, search resultStatements) (_ []domain.SearchResult, err error) {
	var rows *sql.Rows
	out := source.NewCandidates[domain.SearchResult](query.Limit, query.Kinds)
	composed, decomposed := norm.NFC.String(query.PathPrefix), norm.NFD.String(query.PathPrefix)
	if len(query.Kinds) == 0 {
		rows, err = q.db.QueryContext(ctx, search.all, expression, vault, query.Limit, composed, decomposed)
	} else {
		kindFilter := formatKinds(query.Kinds)
		rows, err = q.db.QueryContext(ctx, search.kinds, expression, vault, kindFilter, out.GetRowLimit(), composed, decomposed, query.PluginPrefix, query.ExcludePrefix)
	}
	if err != nil {
		return nil, err
	}
	defer func() { err = sqlwrite.JoinClose(err, rows.Close()) }()

	for rows.Next() {
		var p domain.SearchResult
		var row int64
		var score float64
		if err := rows.Scan(&row, &p.Path, &p.Kind, &p.VersionID, &p.FileHash, &p.Start, &p.Length, &p.PlaceLabel, &p.MatchOffset, &score); err != nil {
			return nil, err
		}
		p.ChunkID = FormatID(row)
		if search.hasWordScore {
			p.WordScore = &score
		}
		if !out.Add(p.Path, p) {
			break
		}
	}
	return out.GetItems(), rows.Err()
}

func isQueryError(err error) bool {
	// The statement is fixed and the expression is bound, so SQLITE_ERROR comes from the expression.
	var response *sqlite.Error
	return errors.As(err, &response) && response.Code()&0xff == sqlite3.SQLITE_ERROR
}

// FindCoarseCandidates returns the chunks of one vault whose one-bit vectors are nearest the query
// vector, nearest first. It fails with source.ErrOtherRecipe where the failure comes from vectors
// kept under another recipe.
func (q *Search) FindCoarseCandidates(ctx context.Context, vaultID domain.VaultID, query source.CoarseQuery) ([]domain.ChunkID, error) {
	if len(query.Vector) == 0 {
		return nil, nil
	}
	vault, err := getVaultRow(ctx, q.db, vaultID)
	if errors.Is(err, errNoVault) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	rows, err := q.findNearestWithPrefix(ctx, vault, query)
	if err != nil {
		if q.hasOtherCoarseRecipe(ctx, query.Recipe) {
			return nil, fmt.Errorf("%w: %w", source.ErrOtherRecipe, err)
		}
		return nil, err
	}
	ids := make([]domain.ChunkID, len(rows))
	for i, row := range rows {
		ids[i] = FormatID(row)
	}
	return ids, nil
}

func (q *Search) hasOtherCoarseRecipe(ctx context.Context, recipe string) bool {
	var currentRecipe string
	err := q.db.QueryRowContext(ctx, `SELECT recipe FROM coarse_recipe WHERE id = 1`).Scan(&currentRecipe)
	return err == nil && currentRecipe != "" && currentRecipe != recipe
}

func (q *Search) findNearestWithPrefix(ctx context.Context, vault int64, scope source.CoarseQuery) (_ []int64, err error) {
	query, k, pathPrefix := scope.Vector, scope.Limit, scope.PathPrefix
	if pathPrefix == "" && scope.PluginPrefix == "" && len(scope.Kinds) == 0 {
		return q.findNearestByBits(ctx, vault, query, k)
	}
	ctx, err = sqlwrite.DetachCancel(ctx)
	if err != nil {
		return nil, err
	}
	composed, decomposed := norm.NFC.String(pathPrefix), norm.NFD.String(pathPrefix)
	kept := source.NewCandidates[int64](k, scope.Kinds)
	rows, err := q.db.QueryContext(ctx, coarsePrefixSQL, vector.QuantizeBits(query), vault, composed, kept.GetRowLimit(), getUpperBound(composed),
		decomposed, getUpperBound(decomposed), formatKinds(scope.Kinds), scope.PluginPrefix, scope.ExcludePrefix)
	if err != nil {
		return nil, err
	}
	defer func() { err = sqlwrite.JoinClose(err, rows.Close()) }()

	for rows.Next() {
		var chunk int64
		var path string
		if err := rows.Scan(&chunk, &path); err != nil {
			return nil, err
		}
		if !kept.Add(path, chunk) {
			break
		}
	}
	return kept.GetItems(), rows.Err()
}

func getUpperBound(prefix string) any {
	end := []byte(prefix)
	for len(end) > 0 && end[len(end)-1] == 0xFF {
		end = end[:len(end)-1]
	}
	if len(end) == 0 {
		return []byte{0xFF}
	}
	end[len(end)-1]++
	return string(end)
}

func (q *Search) findNearestByBits(ctx context.Context, vault int64, query []float32, k int) (_ []int64, err error) {
	ctx, err = sqlwrite.DetachCancel(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := q.db.QueryContext(ctx, coarseSQL, vector.QuantizeBits(query), vault, k, vault)
	if err != nil {
		return nil, err
	}
	defer func() { err = sqlwrite.JoinClose(err, rows.Close()) }()

	var val []int64
	for rows.Next() {
		var chunk int64
		var distance float64
		if err := rows.Scan(&chunk, &distance); err != nil {
			return nil, err
		}
		val = append(val, chunk)
	}
	return val, rows.Err()
}

// GetEnclosingResults returns the search result that encloses each chunk of one vault, in the order of
// the chunks, leaving out a chunk the vault does not hold.
func (q *Search) GetEnclosingResults(ctx context.Context, vaultID domain.VaultID, ids []domain.ChunkID) (_ []domain.SearchResult, err error) {
	if len(ids) == 0 {
		return nil, nil
	}
	vault, err := getVaultRow(ctx, q.db, vaultID)
	if errors.Is(err, errNoVault) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	enclosing, err := q.db.PrepareContext(ctx, enclosingSQL)
	if err != nil {
		return nil, err
	}
	defer func() { err = sqlwrite.JoinClose(err, enclosing.Close()) }()

	out := make([]domain.SearchResult, 0, len(ids))
	for _, id := range ids {
		chunk, err := ParseRow(id)
		if err != nil {
			return nil, err
		}
		p := domain.SearchResult{ChunkID: id}
		err = enclosing.QueryRowContext(ctx, chunk, vault).
			Scan(&p.Path, &p.Kind, &p.VersionID, &p.FileHash, &p.Start, &p.Length, &p.PlaceLabel, &p.MatchOffset)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}
