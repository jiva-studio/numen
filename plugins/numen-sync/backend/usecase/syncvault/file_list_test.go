package syncvault

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault/report"
)

type statedTimes struct{ Times []time.Time }

func (*statedTimes) PutFileList(context.Context, domain.VaultID) error { return nil }

func (f *statedTimes) ReportFileList(_ context.Context, _ domain.VaultID, at time.Time) error {
	f.Times = append(f.Times, at)
	return nil
}

// passReports keeps the warnings with the real reporter.
type passReports struct {
	*report.Reporter
	*statedTimes
}

var errBrokenPass = errors.New("the server is away")

func getCompletePull() restore.PullResult {
	return restore.PullResult{Verdict: restore.Same, IsComplete: true}
}

func (f *passFixture) sendNote() {
	f.scan.Changes = []transfer.Change{{Path: "a.md", Size: 2}}
	f.addSmallFile("a.md", []byte("hi"))
	f.commit.Outcomes = []ports.CommitOutcome{{
		Path: "a.md", Status: transfer.Committed, Record: transfer.FileRecord{FileID: []byte{1}, Path: "a.md", BaseHash: note.Hash([]byte("hi"))},
	}}
}

func TestPass_StatesTheListOfFilesAtItsStart(t *testing.T) {
	for name, run := range map[string]func(f *passFixture, ctx context.Context) error{
		"after a pass that sends": func(f *passFixture, ctx context.Context) error { return f.use.run(ctx, f.p) },
		"after a pass that pulls": func(f *passFixture, ctx context.Context) error { return f.use.pullOnly(ctx, f.p) },
	} {
		t.Run(name, func(t *testing.T) {
			f := newPassFixture(t)
			startedAt := f.p.startedAt
			f.pull.Answer = func(int, ports.PullInput) (restore.PullResult, error) {
				f.clock.Time = f.clock.Time.Add(time.Minute)
				return getCompletePull(), nil
			}

			if err := run(f, t.Context()); err != nil {
				t.Fatal(err)
			}

			if !slices.Equal(f.fileList.Times, []time.Time{startedAt}) {
				t.Errorf("the list was stated complete at %v, want the start %v once", f.fileList.Times, startedAt)
			}
		})
	}
}

func TestPass_StatesNoListOfFilesWhenItDidNotReadOrSendEverything(t *testing.T) {
	for name, set := range map[string]func(f *passFixture){
		"the pull left a change out": func(f *passFixture) { f.pull.Result.IsComplete = false },
		"the pull failed":            func(f *passFixture) { f.pull.Err = errBrokenPass },
		"the second pull failed": func(f *passFixture) {
			f.sendNote()
			f.pull.Answer = func(call int, _ ports.PullInput) (restore.PullResult, error) {
				if call == 2 {
					return restore.PullResult{}, errBrokenPass
				}
				return getCompletePull(), nil
			}
		},
		"the second pull left a change out": func(f *passFixture) {
			f.sendNote()
			f.pull.Answer = func(call int, _ ports.PullInput) (restore.PullResult, error) {
				return restore.PullResult{Verdict: restore.Same, IsComplete: call == 1}, nil
			}
		},
		"the upload failed": func(f *passFixture) {
			f.sendNote()
			f.commit.Err = errBrokenPass
		},
		"the removals of the server wait for an answer": func(f *passFixture) { f.pauses.Paused = true },
		"the status was not written":                    func(f *passFixture) { f.progress.WriteErr = errBrokenPass },
	} {
		t.Run(name, func(t *testing.T) {
			f := newPassFixture(t)
			f.pull.Result = getCompletePull()
			set(f)

			if err := f.use.run(t.Context(), f.p); err != nil && !errors.Is(err, errBrokenPass) {
				t.Fatal(err)
			}

			if len(f.fileList.Times) != 0 {
				t.Errorf("the list was stated complete at %v, want nothing stated", f.fileList.Times)
			}
		})
	}
}
