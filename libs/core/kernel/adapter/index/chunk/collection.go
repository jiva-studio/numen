package chunk

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"time"
	"unicode/utf8"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/sqlwrite"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

var (
	ErrInvalidCollection = errors.New("invalid collection passage")
	ErrCollectionChanged = errors.New("collection generation or source revision changed")
)

// CollectionScope is one collection authorized by the host for the current call.
type CollectionScope struct {
	VaultID    domain.VaultID
	PluginID   string
	Collection string
	Generation int64
}

func (s CollectionScope) isValid() bool {
	return s.VaultID != "" && s.PluginID != "" && s.Collection != "" && s.Generation > 0
}

// CollectionPassage locates a byte range within a selector. Chat messages use
// the zero-based turn of their run. A title has no run and uses turn -1.
type CollectionPassage struct {
	Selector string    `json:"selector"`
	RunID    string    `json:"runId"`
	Turn     int       `json:"turn"`
	Start    int64     `json:"start"`
	Author   string    `json:"author"`
	At       time.Time `json:"at"`
	Text     string    `json:"text"`
}

func (p CollectionPassage) isValid() bool {
	length := int64(len(p.Text))
	return length > 0 && utf8.ValidString(p.Text) && utf8.ValidString(p.Selector) &&
		p.Start >= 0 && p.Start <= math.MaxInt64-length && utf8.ValidString(p.Author)
}

// An empty set of passages leaves a revision watermark for a removed source.
type CollectionSource struct {
	ID           string              `json:"id"`
	Kind         string              `json:"kind"`
	Revision     int64               `json:"revision"`
	BaseRevision int64               `json:"baseRevision"`
	Passages     []CollectionPassage `json:"passages"`
}

func (s CollectionSource) isValid() bool {
	return s.ID != "" && s.Kind != "" && s.Revision > 0 && utf8.ValidString(s.ID) && utf8.ValidString(s.Kind) &&
		s.BaseRevision >= 0 && s.BaseRevision < s.Revision
}

func (s CollectionSource) getDigest() (string, error) {
	if !s.isValid() {
		return "", ErrInvalidCollection
	}
	if len(s.Passages) == 0 {
		s.Passages = nil
		s.BaseRevision = 0
	}
	for _, p := range s.Passages {
		if !p.isValid() || s.Kind == "chat" && !p.hasChatTurn() {
			return "", ErrInvalidCollection
		}
	}
	data, err := json.Marshal(s)
	if err != nil {
		return "", err
	}
	return computeHash(string(data)), nil
}

func (p CollectionPassage) hasChatTurn() bool {
	if p.Selector == "" {
		return p.RunID == "" && p.Turn == -1
	}
	return p.RunID != "" && utf8.ValidString(p.RunID) && p.Turn >= 0
}

func replaceCollectionSource(ctx context.Context, db *sql.DB, scope CollectionScope, source CollectionSource) error {
	if !scope.isValid() {
		return ErrInvalidCollection
	}
	digest, err := source.getDigest()
	if err != nil {
		return err
	}
	return sqlwrite.RunInTransaction(ctx, db, func(tx *sqlwrite.Transaction) error {
		vault, err := getVaultRow(ctx, tx, scope.VaultID)
		if err != nil {
			return err
		}
		return writeCollectionSource(ctx, tx, vault, scope, source, digest)
	})
}

func writeCollectionSource(ctx context.Context, tx *sqlwrite.Transaction, vault int64, scope CollectionScope, source CollectionSource, digest string) error {
	var row int64
	err := tx.QueryRowContext(ctx, getStatement("replace_collection_source"),
		vault, scope.PluginID, scope.Collection, scope.Generation, source.ID, source.Kind, source.Revision, digest, source.BaseRevision,
	).Scan(&row)
	if errors.Is(err, sql.ErrNoRows) {
		return checkCollectionRetry(ctx, tx, vault, scope, source, digest)
	}
	if err != nil {
		return err
	}
	hashes, err := readCollectionHashes(ctx, tx, "source_passage_hashes", row)
	if err != nil {
		return err
	}
	if err := replaceCollectionPassages(ctx, tx, row, source); err != nil {
		return err
	}
	return deleteCollectionOrphans(ctx, tx, hashes)
}

func replaceCollectionPassages(ctx context.Context, tx *sqlwrite.Transaction, row int64, source CollectionSource) error {
	if source.BaseRevision != 0 && len(source.Passages) != 0 {
		return replaceCollectionSelectors(ctx, tx, row, source.Passages)
	}
	if err := exec(ctx, tx, "clear_collection_fts", row); err != nil {
		return err
	}
	if err := exec(ctx, tx, "clear_collection_passages", row); err != nil {
		return err
	}
	return writeCollectionPassages(ctx, tx, row, source.Passages)
}

func checkCollectionRetry(ctx context.Context, tx *sqlwrite.Transaction, vault int64, scope CollectionScope, source CollectionSource, digest string) error {
	var matches bool
	err := tx.QueryRowContext(ctx, getStatement("check_collection_retry"),
		vault, scope.PluginID, scope.Collection, scope.Generation, source.ID, source.Revision, digest,
	).Scan(&matches)
	if err != nil {
		return err
	}
	if !matches {
		return checkCollectionSnapshot(ctx, tx, vault, scope, source)
	}
	return nil
}

func writeCollectionPassages(ctx context.Context, tx *sqlwrite.Transaction, source int64, passages []CollectionPassage) error {
	for _, p := range passages {
		var row int64
		err := tx.QueryRowContext(ctx, getStatement("insert_collection_passage"),
			source, p.Selector, p.Start, len(p.Text), computeHash(p.Text), p.Author, ConvertTimeToNanos(p.At),
			p.RunID, p.Turn,
		).Scan(&row)
		if err != nil {
			return err
		}
		if err := exec(ctx, tx, "insert_collection_fts", row, p.Text); err != nil {
			return err
		}
	}
	return nil
}

// Clearing a collection invalidates every outstanding write before removing its rows.
func (c *Collections) Clear(ctx context.Context, scope CollectionScope) error {
	if !scope.isValid() || scope.Generation == math.MaxInt64 {
		return ErrInvalidCollection
	}
	return sqlwrite.RunInTransaction(ctx, c.write, func(tx *sqlwrite.Transaction) error {
		vault, err := getVaultRow(ctx, tx, scope.VaultID)
		if err != nil {
			return err
		}
		return clearCollectionRows(ctx, tx, vault, scope)
	})
}

func clearCollectionRows(ctx context.Context, tx *sqlwrite.Transaction, vault int64, scope CollectionScope) error {
	var generation int64
	err := tx.QueryRowContext(ctx, getStatement("disable_collection"),
		vault, scope.PluginID, scope.Collection, scope.Generation).Scan(&generation)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrCollectionChanged
	}
	if err != nil {
		return err
	}
	hashes, err := readCollectionHashes(ctx, tx, "collection_passage_hashes", vault, scope.PluginID, scope.Collection)
	if err != nil {
		return err
	}
	for _, name := range []string{"clear_collection_terms", "clear_collection_rows", "clear_collection_sources"} {
		if err := exec(ctx, tx, name, vault, scope.PluginID, scope.Collection); err != nil {
			return err
		}
	}
	return deleteCollectionOrphans(ctx, tx, hashes)
}
