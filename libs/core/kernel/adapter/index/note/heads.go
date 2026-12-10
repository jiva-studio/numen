package note

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strings"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/sqlwrite"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/frontmatter"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// GetHeads returns the type and the stored frontmatter of the notes at the paths, in one question.
// A path with no indexed note is absent from the result. Whole numbers of the frontmatter are returned as int
// and the others as float64, as the YAML of the file gives them.
func (q *Queries) GetHeads(ctx context.Context, vaultID domain.VaultID, paths []string) (_ map[string]frontmatter.Head, err error) {
	if len(paths) == 0 {
		return map[string]frontmatter.Head{}, nil
	}
	split, err := splitSyncedHeads(ctx, q.cache, vaultID, paths)
	if err != nil {
		return nil, err
	}
	gen, out, missing := split.generation, split.cached, split.missing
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
	rows, err := q.db.QueryContext(ctx, headsAtSQL, vault, string(wanted))
	if err != nil {
		return nil, err
	}
	defer func() { err = sqlwrite.JoinClose(err, rows.Close()) }()
	fetched := make(map[string]frontmatter.Head, len(missing))
	for rows.Next() {
		var path, noteType string
		var stored sql.NullString
		if err := rows.Scan(&path, &noteType, &stored); err != nil {
			return nil, err
		}
		values, err := readHeadValues(stored)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		fetched[path] = frontmatter.Head{Type: domain.NoteType(noteType), Values: values}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	q.cache.setHeads(gen, vaultID, missing, fetched)
	maps.Copy(out, fetched)
	return out, nil
}

func splitSyncedHeads(
	ctx context.Context, cache *Cache, vaultID domain.VaultID, paths []string,
) (headSplit, error) {
	if err := syncCacheDataVersion(ctx, cache); err != nil {
		return headSplit{}, err
	}
	return cache.splitHeads(vaultID, paths)
}

func readHeadValues(stored sql.NullString) (map[string]any, error) {
	if !stored.Valid {
		return nil, nil
	}
	decoder := json.NewDecoder(strings.NewReader(stored.String))
	decoder.UseNumber()
	var values map[string]any
	if err := decoder.Decode(&values); err != nil {
		return nil, fmt.Errorf("read the stored frontmatter: %w", err)
	}
	for key, value := range values {
		values[key] = convertNumbers(value)
	}
	return values, nil
}

func convertNumbers(value any) any {
	switch v := value.(type) {
	case json.Number:
		if whole, err := v.Int64(); err == nil {
			return int(whole)
		}
		if decimal, err := v.Float64(); err == nil {
			return decimal
		}
	case map[string]any:
		for key, one := range v {
			v[key] = convertNumbers(one)
		}
	case []any:
		for i, one := range v {
			v[i] = convertNumbers(one)
		}
	}
	return value
}

type headCacheRead struct {
	cached    map[string]frontmatter.Head
	missing   []string
	toDecode  []string
	raws      map[string]sql.NullString
	noteTypes map[string]domain.NoteType
}

func readCachedHeads(v *vaultCache, paths []string) headCacheRead {
	read := headCacheRead{cached: make(map[string]frontmatter.Head, len(paths)), raws: map[string]sql.NullString{}, noteTypes: map[string]domain.NoteType{}}
	seen := map[string]bool{}
	for _, path := range paths {
		if head, found, exists := getCachedHead(v, path); found {
			if exists {
				read.cached[path] = head
			}
			continue
		}
		if seen[path] {
			continue
		}
		seen[path] = true
		read.addHeadPath(v, path)
	}
	return read
}

func getCachedHead(v *vaultCache, path string) (frontmatter.Head, bool, bool) {
	entry, found := v.heads[path]
	if !found {
		return frontmatter.Head{}, false, false
	}
	if !entry.exists {
		return frontmatter.Head{}, true, false
	}
	return cloneHead(entry.head), true, true
}

func (r *headCacheRead) addHeadPath(v *vaultCache, path string) {
	if !v.isGraphLoaded {
		r.missing = append(r.missing, path)
		return
	}
	noteType, exists := v.types[path]
	if !exists {
		return
	}
	r.toDecode = append(r.toDecode, path)
	r.raws[path] = v.rawFrontmatter[path]
	r.noteTypes[path] = noteType.noteType
}

func decodeHeads(read headCacheRead) (map[string]frontmatter.Head, error) {
	decoded := make(map[string]frontmatter.Head, len(read.toDecode))
	for _, path := range read.toDecode {
		values, err := readHeadValues(read.raws[path])
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		decoded[path] = frontmatter.Head{Type: read.noteTypes[path], Values: values}
	}
	return decoded, nil
}

func cloneHead(head frontmatter.Head) frontmatter.Head {
	if head.Values != nil {
		head.Values = maps.Clone(head.Values)
	}
	return head
}
