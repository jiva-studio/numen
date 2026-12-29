// Package resultcache is the file the plugin keeps for each saved search: the last good results, the hash
// of the query that produced them, and the marks of a run that is due or failed.
package resultcache

import "time"

// Record is the cache of one saved search. ComputedAt is the time of the last good run, zero before the
// first; StaleSince the time the index changed after it; FailedAt and Failure the time and reason of a
// run that failed after it. Floor, Order, Reranker and IndexGeneration are what the core reported for the
// last good run: Reranker is the connection that reranked, empty in fused order. Errors are the problems
// of the last run, counted from the first line of the query; the results stay those of the last good run.
type Record struct {
	Path            string
	QueryHash       string
	Floor           float64
	ComputedAt      time.Time
	StaleSince      *time.Time
	FailedAt        *time.Time
	Failure         string
	Order           Order
	Reranker        string
	IndexGeneration string
	Results         []Result
	Warnings        []Warning
	Errors          []Problem
}
