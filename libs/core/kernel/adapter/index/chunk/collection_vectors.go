package chunk

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"math"
	"slices"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/sqlwrite"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vector"
)

type CollectionVectorQuery struct {
	Scope         CollectionScope
	Kind          string
	ExcludeID     string
	OnlyID        string
	BeforeGroupID string
	Recipe        string
	Vector        []float32
	Floor         float64
	Each          int
	Limit         int
}

func (q *Search) findCollectionVectors(ctx context.Context, query CollectionVectorQuery) ([]CollectionHit, error) {
	if !isValidCollectionCutoff(query.ExcludeID, query.OnlyID, query.BeforeGroupID) {
		return nil, ErrInvalidCollection
	}
	if query.Recipe == "" || len(query.Vector) == 0 {
		return nil, nil
	}
	if !query.Scope.isValid() || query.Kind == "" || query.Each <= 0 || query.Limit <= 0 || math.IsNaN(query.Floor) {
		return nil, ErrInvalidCollection
	}
	vault, err := getVaultRow(ctx, q.db, query.Scope.VaultID)
	if errors.Is(err, errNoVault) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	hits, err := q.readCollectionVectors(ctx, vault, query)
	if err != nil {
		return nil, err
	}
	return rankCollectionVectors(hits, query.Each, query.Limit), nil
}

func (q *Search) readCollectionVectors(ctx context.Context, vault int64, query CollectionVectorQuery) (_ []CollectionHit, err error) {
	s := query.Scope
	rows, err := q.db.QueryContext(ctx, getStatement("collection_vectors"), vault, s.PluginID, s.Collection,
		s.Generation, query.Kind, query.ExcludeID, query.Recipe, len(query.Vector), query.OnlyID, query.BeforeGroupID)
	if err != nil {
		return nil, err
	}
	defer func() { err = sqlwrite.JoinClose(err, rows.Close()) }()
	var hits []CollectionHit
	for rows.Next() {
		hit, err := readCollectionScore(rows, query.Vector)
		if err != nil {
			return nil, err
		}
		if hit.Score >= query.Floor {
			hits = append(hits, hit)
		}
	}
	return hits, rows.Err()
}

func readCollectionScore(rows *sql.Rows, query []float32) (CollectionHit, error) {
	var hit CollectionHit
	var stored []byte
	var writtenAt int64
	err := rows.Scan(&hit.Row, &hit.SourceID, &hit.Revision, &hit.Selector, &hit.Start, &hit.Length,
		&hit.Hash, &hit.Author, &writtenAt, &stored)
	if err != nil {
		return CollectionHit{}, err
	}
	if len(stored) != len(query) {
		return CollectionHit{}, ErrInvalidCollection
	}
	hit.At = ConvertNanosToTime(writtenAt).UTC()
	hit.Score = vector.ComputeSimilarityBytes(query, stored)
	return hit, nil
}

func rankCollectionVectors(hits []CollectionHit, each, limit int) []CollectionHit {
	slices.SortFunc(hits, func(a, b CollectionHit) int {
		if score := cmp.Compare(b.Score, a.Score); score != 0 {
			return score
		}
		return cmp.Compare(a.Row, b.Row)
	})
	counts := map[string]int{}
	kept := hits[:0]
	for _, hit := range hits {
		if counts[hit.SourceID] < each {
			counts[hit.SourceID]++
			kept = append(kept, hit)
			if len(kept) == limit {
				break
			}
		}
	}
	return kept
}
