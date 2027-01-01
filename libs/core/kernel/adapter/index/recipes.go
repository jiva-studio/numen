package index

import (
	"context"
	"fmt"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/changefeed"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/sqlwrite"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchsource"
)

// DeleteVectorsOfOtherRecipes deletes every vector stored under a recipe other than the
// current one and returns the number deleted.
// A vector is addressed by its source text and its recipe, so a changed recipe
// leaves the old vectors on disk; they stay for a user who restores the old
// model and are deleted only on an explicit full rebuild.
func (d *VectorIndex) DeleteVectorsOfOtherRecipes(ctx context.Context, recipe string) (int64, error) {
	if recipe == "" {
		return 0, nil
	}
	// The files of vectors are read again, so the recipes they hold return.
	if _, err := sqlwrite.Exec(ctx, d.write, `UPDATE vector_file SET size = -1 WHERE recipe <> ?`, recipe); err != nil {
		return 0, fmt.Errorf("forget the vectors of every other recipe: %w", err)
	}
	res, err := sqlwrite.Exec(ctx, d.write, `DELETE FROM vectors WHERE recipe <> ?`, recipe)
	if err != nil {
		return 0, fmt.Errorf("forget the vectors of every other recipe: %w", err)
	}
	return res.RowsAffected()
}

// Shrink returns unused pages to the filesystem.
//
// SQLite reuses a freed page for later rows, so a file that contained twice the
// vectors retains its size until it is rewritten. VACUUM rewrites the whole file,
// so it runs only on an explicit full rebuild of the index.
func (d *VectorIndex) Shrink(ctx context.Context) error {
	if _, err := sqlwrite.Exec(ctx, d.write, `VACUUM`); err != nil {
		return fmt.Errorf("give back the space the index no longer holds: %w", err)
	}
	return nil
}

// ApplyMinChunkLength sets the shortest small chunk that gets a vector and returns how many coarse rows it removed.
// Shorter chunks lose their coarse row and their vector under the recipe given and stay searchable by their words.
// The vectors of other recipes stay, so a source switched back to finds them. A large chunk is not touched.
// Asked again with the length and recipe in force it removes nothing; a process that starts
// with a length above zero removes on its first call, as it cannot know what an earlier process left.
func (d *VectorIndex) ApplyMinChunkLength(ctx context.Context, length int, recipe string) (int64, error) {
	length = max(length, 0)
	d.applied.mu.Lock()
	defer d.applied.mu.Unlock()
	before := d.minimum.Swap(int64(length))
	if before == int64(length) && d.applied.recipe == recipe {
		return 0, nil
	}
	var removed int64
	if length > 0 {
		var err error
		removed, err = d.deleteShortVectors(ctx, length, recipe)
		if err != nil {
			d.minimum.Swap(before)
			return 0, err
		}
	}
	if d.feed != nil {
		d.feed.SetSearchModel(changefeed.SearchModel{Recipe: recipe, Minimum: length})
	}
	if d.feed != nil && d.applied.recipe != "" {
		if err := d.feed.RecheckIndexed(ctx, d.write); err != nil {
			d.minimum.Swap(before)
			d.feed.SetSearchModel(changefeed.SearchModel{Recipe: d.applied.recipe, Minimum: int(before)})
			return 0, err
		}
	}
	d.applied.recipe = recipe
	return removed, nil
}

func (d *VectorIndex) deleteShortVectors(ctx context.Context, length int, recipe string) (removed int64, err error) {
	err = sqlwrite.RunInTransaction(ctx, d.write, func(tx *sqlwrite.Transaction) error {
		coarse, err := tx.ExecContext(ctx,
			`DELETE FROM chunks_vec WHERE chunk_id IN (SELECT id FROM chunks WHERE parent_id IS NOT NULL AND length < ?)`, length)
		if err != nil {
			return fmt.Errorf("forget the coarse rows of the chunks shorter than %d: %w", length, err)
		}
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM vectors WHERE recipe = ? AND hash IN (SELECT unhex(hash) FROM chunks WHERE parent_id IS NOT NULL AND length < ?)`, recipe, length); err != nil {
			return fmt.Errorf("forget the vectors of the chunks shorter than %d: %w", length, err)
		}
		removed, err = coarse.RowsAffected()
		return err
	})
	return removed, err
}

// ListRecipes returns every recipe the index keeps vectors of or was fitted to, with the bytes its
// vectors take, and marks the one that filled the coarse index. A recipe the index holds vectors of
// and has no record for takes its width from the length of its vectors, one byte a dimension.
func (d *VectorIndex) ListRecipes(ctx context.Context) (_ []searchsource.RecipeUsage, err error) {
	rows, err := d.write.QueryContext(ctx, listRecipes)
	if err != nil {
		return nil, fmt.Errorf("list the recipes of the vectors: %w", err)
	}
	defer func() { err = sqlwrite.JoinClose(err, rows.Close()) }()
	var recipes []searchsource.RecipeUsage
	for rows.Next() {
		var one searchsource.RecipeUsage
		if err := rows.Scan(&one.Recipe, &one.Name, &one.Width, &one.Bytes, &one.IsCurrent); err != nil {
			return nil, fmt.Errorf("list the recipes of the vectors: %w", err)
		}
		recipes = append(recipes, one)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list the recipes of the vectors: %w", err)
	}
	return recipes, nil
}

const listRecipes = `WITH kept AS (
	SELECT recipe, sum(length(hash) + length(embedding)) AS bytes, max(length(embedding)) AS width
	FROM vectors GROUP BY recipe
), listed AS (
	SELECT r.recipe, r.name, r.width, coalesce(k.bytes, 0) AS bytes
	FROM vector_recipes r LEFT JOIN kept k ON k.recipe = r.recipe
	UNION ALL
	SELECT k.recipe, '', k.width, k.bytes
	FROM kept k WHERE k.recipe NOT IN (SELECT recipe FROM vector_recipes)
)
SELECT l.recipe, l.name, l.width, l.bytes, EXISTS (SELECT 1 FROM coarse_recipe c WHERE c.recipe = l.recipe)
FROM listed l ORDER BY l.name, l.recipe`

// DeleteRecipe deletes the vectors and the similarity floors kept under the recipe, and its record.
// The recipe that filled the coarse index is refused with searchsource.ErrCurrentRecipe; the check runs
// in the deleting transaction, so a fit that makes the recipe current lands before or after it.
// The space the vectors took is reused by later rows; the file keeps its size until a full rebuild.
func (d *VectorIndex) DeleteRecipe(ctx context.Context, recipe string) error {
	return sqlwrite.RunInTransaction(ctx, d.write, func(tx *sqlwrite.Transaction) error {
		var current bool
		if err := tx.QueryRowContext(ctx,
			`SELECT EXISTS (SELECT 1 FROM coarse_recipe WHERE recipe = ?)`, recipe).Scan(&current); err != nil {
			return fmt.Errorf("delete the vectors of recipe %q: %w", recipe, err)
		}
		if current {
			return fmt.Errorf("delete the vectors of recipe %q: %w", recipe, searchsource.ErrCurrentRecipe)
		}
		for _, statement := range []string{
			`DELETE FROM vectors WHERE recipe = ?`,
			`DELETE FROM search_floors WHERE recipe = ?`,
			`DELETE FROM vector_recipes WHERE recipe = ?`,
		} {
			if _, err := tx.ExecContext(ctx, statement, recipe); err != nil {
				return fmt.Errorf("delete the vectors of recipe %q: %w", recipe, err)
			}
		}
		return nil
	})
}
