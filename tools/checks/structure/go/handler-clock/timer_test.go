package handlerclock

import (
	"slices"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
)

// The rule rejects a raw timer in a use case or domain of a plugin or of the core and accepts a timer elsewhere.
func TestTimerRule_RejectsARawTimerInAUseCase(t *testing.T) {
	dir := writeFixture(t, map[string]string{
		"plugins/todos/backend/usecase/index/persist.go": `package index

import "time"

func Wait() { <-time.After(time.Second) }

func Later(f func()) { time.AfterFunc(time.Second, f) }
`,
		"plugins/todos/backend/domain/ticker.go": `package domain

import "time"

func Tick() *time.Ticker { return time.NewTicker(time.Second) }

func Timer() *time.Timer { return time.NewTimer(time.Second) }

func Channel() <-chan time.Time { return time.Tick(time.Second) }
`,
		"libs/core/kernel/usecase/watch/watch.go": `package watch

import "time"

func Wait() { <-time.After(time.Second) }
`,
		"plugins/todos/backend/service/service.go": `package service

import "time"

func Wait() { <-time.After(time.Second) }
`,
		"plugins/todos/backend/usecase/index/persist_test.go": `package index

import "time"

func wait() { <-time.After(time.Second) }
`,
		"plugins/todos/backend/usecase/index/format.go": `package index

import "time"

func Format(at time.Time) string { return at.Format(time.DateOnly) + time.Second.String() }
`,
	})
	uses, scanned := getTimerUses(load.LoadPackages(t, dir, []string{"GOWORK=off"}, "./..."))
	var got []string
	for _, one := range uses {
		got = append(got, relativize(dir, one.position)+" "+one.name)
	}
	want := []string{
		"libs/core/kernel/usecase/watch/watch.go:5 time.After",
		"plugins/todos/backend/domain/ticker.go:5 time.NewTicker",
		"plugins/todos/backend/domain/ticker.go:7 time.NewTimer",
		"plugins/todos/backend/domain/ticker.go:9 time.Tick",
		"plugins/todos/backend/usecase/index/persist.go:5 time.After",
		"plugins/todos/backend/usecase/index/persist.go:7 time.AfterFunc",
	}
	slices.Sort(got)
	if scanned != 4 {
		t.Errorf("scanned %d files, want 4", scanned)
	}
	if !slices.Equal(got, want) {
		t.Errorf("rejected %v, want %v", got, want)
	}
}
