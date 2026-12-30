package plugin

import "github.com/jiva-studio/numen/libs/core/kernel/domain/work"

// Task is one piece of a plugin's work, as shown to the user. ID is the
// plugin's own identifier, and Done and Total are counted in Unit.
type Task struct {
	ID            string
	TextSubject   work.TextSubject
	Title         string
	About         string
	Done          int64
	Total         int64
	Unit          TaskUnit
	Error         string
	Params        map[string]string
	IsUserStarted bool
}

// TaskUnit is what a task counts.
type TaskUnit int

const (
	TaskUnitThings TaskUnit = iota
	TaskUnitBytes
	TaskUnitSeconds
)
