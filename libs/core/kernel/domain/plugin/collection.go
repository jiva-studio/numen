package plugin

import (
	"errors"
	"time"
)

var ErrCollectionChanged = errors.New("collection generation or source revision changed")

// CollectionSource is a snapshot or a change against the named base revision.
type CollectionSource struct {
	Collection   string
	Generation   int64
	ID           string
	Kind         string
	Revision     int64
	BaseRevision int64
	Passages     []CollectionPassage
}

type CollectionPassage struct {
	Selector string
	GroupID  string
	Ordinal  int
	Start    int64
	Author   string
	At       time.Time
	Text     string
}
