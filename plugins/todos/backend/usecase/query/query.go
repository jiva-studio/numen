// Package query answers which tasks of the index a filter accepts, and counts the open ones.
package query

import (
	"slices"

	"github.com/jiva-studio/numen/plugins/todos/backend/filter"
	"github.com/jiva-studio/numen/plugins/todos/backend/todo"
	"github.com/jiva-studio/numen/plugins/todos/backend/usecase/index"
)

// Summary counts the open tasks.
type Summary struct {
	IsReady            bool
	OverdueCount       int
	TodayCount         int
	NextSevenDaysCount int
	NoDateCount        int
	UnreadableCount    int
}

// TaskList is the tasks a filter accepts, limited to a count. Total is the count before the limit.
type TaskList struct {
	Tasks    []todo.Task
	Total    int
	Revision uint64
}

// PathList is the paths of the notes that hold a task a filter accepts, sorted.
type PathList struct {
	Paths   []string
	IsReady bool
}

// Entries is the entries of the index the queries read.
type Entries interface {
	ListEntries() map[string]index.Entry
}

// States tells the revision and the readiness of the index.
type States interface {
	GetState() index.State
}

// Query reads the tasks of the index. It reads the state before the entries, so the revision it
// reports is never newer than the tasks it returns.
type Query struct {
	entries Entries
	states  States
}

// New returns the queries over the entries of an index and its state.
func New(entries Entries, states States) *Query {
	return &Query{entries: entries, states: states}
}

// List returns the tasks that the filter accepts at today.
func (q *Query) List(today string, f filter.Filter, limit int) TaskList {
	revision := q.states.GetState().Revision
	var all []todo.Task
	for _, one := range q.entries.ListEntries() {
		all = append(all, one.Tasks...)
	}
	accepted := filter.Apply(all, f, today)
	total := len(accepted)
	if limit > 0 && total > limit {
		accepted = accepted[:limit]
	}
	return TaskList{Tasks: accepted, Total: total, Revision: revision}
}

// ListPaths returns the paths of the notes with at least one task the filter accepts at today.
func (q *Query) ListPaths(today string, f filter.Filter) PathList {
	listing := PathList{Paths: []string{}, IsReady: q.states.GetState().IsReady}
	for path, one := range q.entries.ListEntries() {
		if filter.IsMatch(one.Tasks, f, today) {
			listing.Paths = append(listing.Paths, path)
		}
	}
	slices.Sort(listing.Paths)
	return listing
}

// MatchPaths returns the asked paths of the notes with at least one task the filter accepts at
// today, in the order they were asked.
func (q *Query) MatchPaths(today string, f filter.Filter, asked []string) PathList {
	listing := PathList{Paths: []string{}, IsReady: q.states.GetState().IsReady}
	entries := q.entries.ListEntries()
	for _, path := range asked {
		if filter.IsMatch(entries[path].Tasks, f, today) {
			listing.Paths = append(listing.Paths, path)
		}
	}
	return listing
}

// Summarize counts the open tasks at today.
func (q *Query) Summarize(today string) Summary {
	summary := Summary{IsReady: q.states.GetState().IsReady, OverdueCount: 0, TodayCount: 0, NextSevenDaysCount: 0, NoDateCount: 0, UnreadableCount: 0}
	for _, one := range q.entries.ListEntries() {
		if one.IsUnreadable {
			summary.UnreadableCount++
		}
		for _, task := range one.Tasks {
			switch {
			case task.Status != todo.StatusOpen:
			case task.Due == "":
				summary.NoDateCount++
			case task.Due < today:
				summary.OverdueCount++
			case task.Due == today:
				summary.TodayCount++
			case filter.IsDueMatched(filter.DueNextSevenDays, task.Due, today):
				summary.NextSevenDaysCount++
			}
		}
	}
	return summary
}
