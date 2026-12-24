package chunk

import (
	"context"
	"errors"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/sqlwrite"
)

type CollectionQuery struct {
	Scope         CollectionScope
	Kind          string
	ExcludeID     string
	OnlyID        string
	BeforeGroupID string
	Text          string
	Each          int
	Limit         int
}

type CollectionHit struct {
	Row      int64     `json:"row"`
	SourceID string    `json:"sourceId"`
	Revision int64     `json:"revision"`
	Selector string    `json:"selector"`
	Start    int64     `json:"start"`
	Length   int64     `json:"length"`
	Hash     string    `json:"hash"`
	Author   string    `json:"author"`
	At       time.Time `json:"at"`
	Score    float64   `json:"score"`
}

func isValidCollectionCutoff(excludeID, onlyID, beforeGroupID string) bool {
	if onlyID == "" {
		return beforeGroupID == ""
	}
	return excludeID == "" && beforeGroupID != ""
}

func (q *Search) findCollectionPassages(ctx context.Context, query CollectionQuery) (_ []CollectionHit, err error) {
	scope := query.Scope
	if !scope.isValid() || query.Kind == "" || query.Each <= 0 || query.Limit <= 0 ||
		!isValidCollectionCutoff(query.ExcludeID, query.OnlyID, query.BeforeGroupID) {
		return nil, ErrInvalidCollection
	}
	expression := BuildExpression(query.Text, false)
	if expression == "" {
		return nil, nil
	}
	vault, err := getVaultRow(ctx, q.db, scope.VaultID)
	if errors.Is(err, errNoVault) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return q.readCollectionHits(ctx, vault, expression, query)
}

func (q *Search) readCollectionHits(ctx context.Context, vault int64, expression string, query CollectionQuery) (_ []CollectionHit, err error) {
	s := query.Scope
	rows, err := q.db.QueryContext(ctx, getStatement("collection_lexical"), expression, vault, s.PluginID,
		s.Collection, s.Generation, query.Kind, query.ExcludeID, query.Each, query.Limit, query.OnlyID, query.BeforeGroupID)
	if err != nil {
		return nil, err
	}
	defer func() { err = sqlwrite.JoinClose(err, rows.Close()) }()
	var hits []CollectionHit
	for rows.Next() {
		var p CollectionHit
		var writtenAt int64
		if err := rows.Scan(&p.Row, &p.SourceID, &p.Revision, &p.Selector, &p.Start, &p.Length,
			&p.Hash, &p.Author, &writtenAt, &p.Score); err != nil {
			return nil, err
		}
		p.At = ConvertNanosToTime(writtenAt).UTC()
		hits = append(hits, p)
	}
	return hits, rows.Err()
}
