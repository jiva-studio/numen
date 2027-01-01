package index

import (
	"database/sql"
	"sync"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/changefeed"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/chunk"
)

// VectorIndex is the store of vectors as a whole: its width, the recipes it
// holds vectors of and the shortest chunk that gets a vector. It writes, so it
// takes the write pool.
type VectorIndex struct {
	write   *sql.DB
	feed    *changefeed.Changes
	minimum *chunk.Minimum
	applied *appliedMinimum
}

// appliedMinimum is the recipe whose short vectors the minimum in force has removed.
type appliedMinimum struct {
	mu     sync.Mutex
	recipe string
}
