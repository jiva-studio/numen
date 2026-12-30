package index

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strconv"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/sqlwrite"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vector"
)

// declaredWidth reads the width out of the statement the table was created by,
// which is where a virtual table keeps its shape.
var declaredWidth = regexp.MustCompile(`bit\[(\d+)]`)

// FitVectors makes the coarse index hold vectors of the width and recipe given
// and fills it from the vectors that recipe already holds, and records the name
// of the source the recipe is listed under.
// The coarse index is built for one width. Two models of one width write bits
// that mean different things, so the index records the recipe that filled it.
// A chunk the recipe holds no vector for gets no row until it is embedded.
func (d *VectorIndex) FitVectors(ctx context.Context, dims int, recipe, name string) error {
	if dims <= 0 {
		return fmt.Errorf("a vector of %d dimensions is not a vector", dims)
	}
	target, err := getVectorWidth(ctx, d.write)
	if err != nil {
		return err
	}
	filledBy, modelWidth, err := readCoarseRecipe(ctx, d.write)
	if err != nil {
		return err
	}
	coarseWidth := 8 * vector.GetCoarseByteCount(dims)
	if target == coarseWidth && modelWidth == dims && filledBy == recipe {
		if _, err := sqlwrite.Exec(ctx, d.write, recordRecipe, recipe, name, dims); err != nil {
			return fmt.Errorf("record the name of the recipe: %w", err)
		}
		return nil
	}

	return sqlwrite.RunInTransaction(ctx, d.write, func(tx *sqlwrite.Transaction) error {
		return rebuildCoarse(ctx, tx, dims, coarseWidth, recipe, name)
	})
}

func rebuildCoarse(ctx context.Context, tx *sqlwrite.Transaction, dims, coarseWidth int, recipe, name string) error {
	for _, statement := range []string{
		`DROP TABLE IF EXISTS chunks_vec`,
		fmt.Sprintf(`CREATE VIRTUAL TABLE chunks_vec USING vec0 (
			chunk_id integer primary key,
			vault_id integer,
			coarse   bit[%d]
		)`, coarseWidth),
	} {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("fit the vector index to %d dimensions: %w", dims, err)
		}
	}
	if err := fillCoarse(ctx, tx, dims, recipe); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO coarse_recipe (id, recipe) VALUES (1, ?)
		 ON CONFLICT (id) DO UPDATE SET recipe = excluded.recipe`, recipe); err != nil {
		return fmt.Errorf("record the recipe that filled the vector index: %w", err)
	}
	if _, err := tx.ExecContext(ctx, recordRecipe, recipe, name, dims); err != nil {
		return fmt.Errorf("record the name of the recipe: %w", err)
	}
	return nil
}

const recordRecipe = `INSERT INTO vector_recipes (recipe, name, width) VALUES (?, ?, ?)
	ON CONFLICT (recipe) DO UPDATE SET name = excluded.name, width = excluded.width`

func readCoarseRecipe(ctx context.Context, db *sql.DB) (string, int, error) {
	var recipe string
	var width int
	err := db.QueryRowContext(ctx, `SELECT c.recipe, COALESCE(r.width, 0)
		FROM coarse_recipe c LEFT JOIN vector_recipes r ON r.recipe = c.recipe
		WHERE c.id = 1`).Scan(&recipe, &width)
	if errors.Is(err, sql.ErrNoRows) {
		return "", 0, nil
	}
	if err != nil {
		return "", 0, fmt.Errorf("which recipe filled the vector index: %w", err)
	}
	return recipe, width, nil
}

func fillCoarse(ctx context.Context, tx *sqlwrite.Transaction, dims int, recipe string) (err error) {
	rows, err := tx.QueryContext(ctx,
		`SELECT c.id, c.vault_id, v.embedding
		 FROM vectors v JOIN chunks c ON unhex(c.hash) = v.hash
		 WHERE v.recipe = ? AND length(v.embedding) = ? AND c.parent_id IS NOT NULL`, recipe, dims)
	if err != nil {
		return fmt.Errorf("the vectors the recipe holds: %w", err)
	}
	defer func() { err = sqlwrite.JoinClose(err, rows.Close()) }()

	type coarse struct {
		chunk, vault int64
		bits         []byte
	}
	var target []coarse
	for rows.Next() {
		var one coarse
		var value []byte
		if err := rows.Scan(&one.chunk, &one.vault, &value); err != nil {
			return fmt.Errorf("the vectors the recipe holds: %w", err)
		}
		one.bits = vector.QuantizeCoarse(vector.ReadDimensions(value))
		target = append(target, one)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("the vectors the recipe holds: %w", err)
	}

	// `vec_bit` marks the blob as one bit per dimension; its length alone does not
	// distinguish it from float32.
	for _, one := range target {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO chunks_vec (chunk_id, vault_id, coarse) VALUES (?, ?, vec_bit(?))`,
			one.chunk, one.vault, one.bits); err != nil {
			return fmt.Errorf("fill the vector index for chunk %d: %w", one.chunk, err)
		}
	}
	return nil
}

func getVectorWidth(ctx context.Context, db *sql.DB) (int, error) {
	var created string
	err := db.QueryRowContext(ctx,
		`SELECT sql FROM sqlite_master WHERE type = 'table' AND name = 'chunks_vec'`).Scan(&created)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("what the vector index holds: %w", err)
	}
	found := declaredWidth.FindStringSubmatch(created)
	if found == nil {
		return 0, fmt.Errorf("the vector index does not say how wide it is: %s", created)
	}
	return strconv.Atoi(found[1])
}
