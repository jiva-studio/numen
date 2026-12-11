package note

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"maps"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/sqlwrite"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// GetNotes returns the data needed to display each of the given paths. An empty
// path is skipped.
func (q *Queries) GetNotes(ctx context.Context, vaultID domain.VaultID, paths []string) (_ map[string]domain.NoteRef, err error) {
	if len(paths) == 0 {
		return map[string]domain.NoteRef{}, nil
	}
	if err := syncCacheDataVersion(ctx, q.cache); err != nil {
		return nil, err
	}
	gen, out, missing := q.cache.splitNotes(vaultID, paths)
	if len(missing) == 0 {
		return out, nil
	}
	vault, err := q.getVaultRow(ctx, vaultID)
	if errors.Is(err, errNoVault) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	wanted, err := json.Marshal(missing)
	if err != nil {
		return nil, err
	}

	rows, err := q.db.QueryContext(ctx, notesAtSQL, vault, string(wanted))
	if err != nil {
		return nil, err
	}
	defer func() { err = sqlwrite.JoinClose(err, rows.Close()) }()

	fetched := make(map[string]domain.NoteRef, len(missing))
	for rows.Next() {
		var ref domain.NoteRef
		if err := rows.Scan(&ref.Path, &ref.Title, &ref.ID); err != nil {
			return nil, err
		}
		fetched[ref.Path] = ref
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	q.cache.setNotes(gen, vaultID, missing, fetched)
	maps.Copy(out, fetched)
	return out, nil
}

func queryEachPath[T any](
	ctx context.Context, db *sql.DB, vaultID domain.VaultID, paths []string, query string,
	read func(statement *sql.Stmt, vault int64, path string) (T, bool, error),
) (_ map[string]T, err error) {
	out := map[string]T{}
	if len(paths) == 0 {
		return out, nil
	}
	vault, err := getVaultRow(ctx, db, vaultID)
	if errors.Is(err, errNoVault) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}

	statement, err := prepareStatement(ctx, db, query)
	if err != nil {
		return nil, err
	}
	defer func() { err = sqlwrite.JoinClose(err, statement.Close()) }()

	for _, path := range paths {
		found, ok, err := read(statement, vault, path)
		if err != nil {
			return nil, err
		}
		if ok {
			out[path] = found
		}
	}
	return out, nil
}

// GetTypes returns the type of each of the given paths. A path with no indexed
// note is omitted, so a listing shows it as a plain file.
func (q *Queries) GetTypes(ctx context.Context, vaultID domain.VaultID, paths []string) (_ map[string]domain.NoteType, err error) {
	if len(paths) == 0 {
		return map[string]domain.NoteType{}, nil
	}
	if err := syncCacheDataVersion(ctx, q.cache); err != nil {
		return nil, err
	}
	gen, out, missing := q.cache.splitTypes(vaultID, paths)
	if len(missing) == 0 {
		return out, nil
	}
	vault, err := q.getVaultRow(ctx, vaultID)
	if errors.Is(err, errNoVault) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	// The paths travel as a JSON array, so the statement is one the database
	// can keep whatever number of them arrive.
	wanted, err := json.Marshal(missing)
	if err != nil {
		return nil, err
	}

	rows, err := q.db.QueryContext(ctx, typesAtSQL, vault, string(wanted))
	if err != nil {
		return nil, err
	}
	defer func() { err = sqlwrite.JoinClose(err, rows.Close()) }()

	fetched := make(map[string]domain.NoteType, len(missing))
	for rows.Next() {
		var path, target string
		if err := rows.Scan(&path, &target); err != nil {
			return nil, err
		}
		fetched[path] = domain.NoteType(target)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	q.cache.setTypes(gen, vaultID, missing, fetched)
	maps.Copy(out, fetched)
	return out, nil
}

// ListPathsOfType is every note of one type the vault holds, by path.
func (q *Queries) ListPathsOfType(ctx context.Context, vaultID domain.VaultID, of domain.NoteType) (_ []string, err error) {
	vault, err := getVaultRow(ctx, q.db, vaultID)
	if errors.Is(err, errNoVault) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	rows, err := q.db.QueryContext(ctx, notesOfTypeSQL, vault, string(of))
	if err != nil {
		return nil, err
	}
	defer func() { err = sqlwrite.JoinClose(err, rows.Close()) }()

	var out []string
	for rows.Next() {
		var path string
		if err := rows.Scan(&path); err != nil {
			return nil, err
		}
		out = append(out, path)
	}
	return out, rows.Err()
}

func (q *Queries) GetHeadings(ctx context.Context, vaultID domain.VaultID, paths []string) (map[string][]domain.Heading, error) {
	return queryEachPath(ctx, q.db, vaultID, paths, headingsOfSQL, func(statement *sql.Stmt, vault int64, path string) ([]domain.Heading, bool, error) {
		found, err := getHeadingsAt(ctx, statement, vault, path)
		return found, len(found) > 0, err
	})
}

func getHeadingsAt(
	ctx context.Context,
	statement *sql.Stmt,
	vault int64,
	path string,
) (_ []domain.Heading, err error) {
	rows, err := statement.QueryContext(ctx, vault, path)
	if err != nil {
		return nil, err
	}
	defer func() { err = sqlwrite.JoinClose(err, rows.Close()) }()

	var out []domain.Heading
	for rows.Next() {
		var h domain.Heading
		if err := rows.Scan(&h.Line, &h.Level, &h.Text); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// GetOpeningNote is the note a vault is shown at when nothing else has been chosen.
func (q *Queries) GetOpeningNote(ctx context.Context, vaultID domain.VaultID) (domain.NoteRef, bool, error) {
	var ref domain.NoteRef
	vault, err := getVaultRow(ctx, q.db, vaultID)
	if errors.Is(err, errNoVault) {
		return ref, false, nil
	}
	if err != nil {
		return ref, false, err
	}

	err = q.db.QueryRowContext(ctx, openingSQL, vault).
		Scan(&ref.Path, &ref.Title, &ref.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return ref, false, nil
	}
	return ref, err == nil, err
}
