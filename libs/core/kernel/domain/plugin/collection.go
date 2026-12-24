package plugin

import (
	"errors"
	"time"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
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

// CollectionScope is one collection authorized by the host for the current call.
type CollectionScope struct {
	VaultID    domain.VaultID
	PluginID   string
	Collection string
	Generation int64
}

func (s CollectionScope) IsValid() bool {
	return s.VaultID != "" && s.PluginID != "" && s.Collection != "" && s.Generation > 0
}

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
	Row      int64
	SourceID string
	Revision int64
	Selector string
	Start    int64
	Length   int64
	Hash     string
	Author   string
	At       time.Time
	Score    float64
}

// CollectionText is an authorized passage read at the indexed revision.
type CollectionText struct {
	Title    string
	Text     string
	Revision uint64
	Offset   int
}

// CollectionVectorJob binds one passage to the scope and recipe under which it was selected.
type CollectionVectorJob struct {
	Scope  CollectionScope
	Hit    CollectionHit
	Recipe string
}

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
