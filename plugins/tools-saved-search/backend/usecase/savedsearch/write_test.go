package savedsearch

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock/clocktest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/domain/resultcache"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/searchnote"
)

const (
	vaultID  = "harbor"
	notePath = "Tides.md"
	query    = `words("tide")`
	oldNote  = "---\ntype: search\n---\n```numen-query\nold\n```\n"
)

type notes struct {
	*testsupport.Vault
	createErr error
	writeErr  error
	scanErr   error
}

func (n *notes) Create(ctx context.Context, path string, raw []byte) error {
	if n.createErr != nil {
		return n.createErr
	}
	return n.Vault.Create(ctx, path, raw)
}

func (n *notes) Write(ctx context.Context, path string, raw []byte, baseline domain.FileStat) (domain.FileStat, error) {
	if n.writeErr != nil {
		return domain.FileStat{}, n.writeErr
	}
	return n.Vault.Write(ctx, path, raw, baseline)
}

func (n *notes) Scan(ctx context.Context, paths []string) error {
	if n.scanErr != nil {
		return n.scanErr
	}
	return n.Vault.Scan(ctx, paths)
}

type runs struct {
	onCheck  func()
	checks   []string
	started  []string
	problems []resultcache.Problem
	checkErr error
	runErr   error
	record   resultcache.Record
}

func (r *runs) RunNow(_ context.Context, _ domain.VaultID, path string) (resultcache.Record, error) {
	r.started = append(r.started, path)
	return r.record, r.runErr
}

func (r *runs) StartRunNow(_ context.Context, _ domain.VaultID, path string) {
	r.started = append(r.started, path)
}

func (r *runs) CheckQuery(_ context.Context, _ domain.VaultID, text string) ([]resultcache.Problem, error) {
	r.checks = append(r.checks, text)
	return r.problems, r.checkErr
}

func (r *runs) CheckNoteQuery(ctx context.Context, id domain.VaultID, _ string, text string) ([]resultcache.Problem, error) {
	if r.onCheck != nil {
		r.onCheck()
	}
	return r.CheckQuery(ctx, id, text)
}

type entropy struct{}

func (entropy) Fill(b []byte) {
	for i := range b {
		b[i] = 255
	}
}

func newWriter() (*UseCase, *notes, *runs) {
	files := &notes{Vault: testsupport.NewVault()}
	runner := &runs{}
	clock := &clocktest.Fake{}
	clock.Set(time.Unix(0, 0))
	writer := New(Dependencies{
		Open:   func(domain.VaultID) ports.Notes { return files },
		Runner: runner, GetSettings: func() Settings { return Settings{} }, Clock: clock, Entropy: entropy{},
	})
	return writer, files, runner
}

func TestCreateWithoutAQueryWritesANoteWithAnIDAndStartsNoSearch(t *testing.T) {
	writer, files, runner := newWriter()
	out, err := writer.Create(t.Context(), vaultID, CreateInput{Title: "Tides", Query: " "})
	if err != nil || out.Path != notePath || out.ResultCount != 0 || len(runner.started) != 0 || len(runner.checks) != 0 {
		t.Fatalf("created = %+v, err = %v, checks = %v, runs = %v", out, err, runner.checks, runner.started)
	}
	raw, ok := files.ReadContent(notePath)
	definition, _ := searchnote.Read(domain.FileStat{Path: notePath}, []byte(raw))
	if !ok || definition.ID != "0000000000ZZZZZZZZZZZZZZZZ" {
		t.Errorf("note = %q, want the ID made from the supplied entropy", raw)
	}
}

func TestCreateReturnsFailuresBeforeTheFirstRun(t *testing.T) {
	failure := errors.New("the host is unavailable")
	for name, arrange := range map[string]func(*notes, *runs){
		"check":  func(_ *notes, r *runs) { r.checkErr = failure },
		"create": func(n *notes, _ *runs) { n.createErr = failure },
		"scan":   func(n *notes, _ *runs) { n.scanErr = failure },
	} {
		t.Run(name, func(t *testing.T) {
			writer, files, runner := newWriter()
			arrange(files, runner)
			out, err := writer.Create(t.Context(), vaultID, CreateInput{Title: "Tides", Query: query})
			if !errors.Is(err, failure) || out.Path != "" || len(runner.started) != 0 {
				t.Errorf("created = %+v, err = %v, runs = %v", out, err, runner.started)
			}
		})
	}
	writer, files, runner := newWriter()
	if _, err := writer.Create(t.Context(), vaultID, CreateInput{Title: "two\nlines", Query: query}); err == nil {
		t.Error("a title with two lines was accepted")
	}
	if len(files.ListScans()) != 0 || len(runner.started) != 0 {
		t.Error("an invalid title started a scan or run")
	}
}

func TestARejectedQueryReturnsProblemsAndNoResults(t *testing.T) {
	writer, files, runner := newWriter()
	runner.problems = []resultcache.Problem{{Message: "bad query"}}
	out, err := writer.Create(t.Context(), vaultID, CreateInput{Title: "Tides", Query: query})
	if err != nil || out.ResultCount != 0 || len(out.Errors) != 1 || len(files.ListScans()) != 0 {
		t.Errorf("created = %+v, err = %v, scans = %v", out, err, files.ListScans())
	}
}

func TestFirstRunReportsProblemsAndFailuresOfTheRun(t *testing.T) {
	writer, _, runner := newWriter()
	runner.record.Errors = []resultcache.Problem{{Line: 2, Column: 3, Message: "bad name"}, {Message: "offline", Suggestion: "words"}}
	out, err := writer.runFirst(t.Context(), vaultID, notePath)
	want := []string{"2:3 bad name", "0:0 offline: did you mean words?", "the run failed: the query has problems"}
	if err != nil || !slices.Equal(out.Warnings, want) {
		t.Errorf("warnings = %v, err = %v, want %v", out.Warnings, err, want)
	}
	runner.record.Errors = []resultcache.Problem{{Message: "offline"}, {Message: "not ready"}}
	out, err = writer.runFirst(t.Context(), vaultID, notePath)
	if err != nil || !slices.Contains(out.Warnings, "the run failed: offline; not ready") {
		t.Errorf("warnings = %v, err = %v", out.Warnings, err)
	}
	runner.record.Errors = []resultcache.Problem{{Line: 1, Column: 1, Message: "bad name"}}
	out, err = writer.runFirst(t.Context(), vaultID, notePath)
	if err != nil || !slices.Contains(out.Warnings, "the run failed: the query has problems") {
		t.Errorf("one problem on the first line gave %v, %v", out.Warnings, err)
	}
	runner.record.Errors = nil
	runner.runErr = errors.New("the search stopped")
	out, err = writer.runFirst(t.Context(), vaultID, notePath)
	if err != nil || !slices.Equal(out.Warnings, []string{"the run failed: the search stopped"}) {
		t.Errorf("warnings = %v, err = %v", out.Warnings, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := writer.runFirst(ctx, vaultID, notePath); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled run returned %v", err)
	}
	runner.runErr = nil
	if _, err := writer.runFirst(ctx, vaultID, notePath); err != nil {
		t.Errorf("a run that already finished returned %v", err)
	}
}

func TestUpdateWithoutAQueryReportsTheNoteError(t *testing.T) {
	writer, files, _ := newWriter()
	input := UpdateInput{Path: notePath}
	if _, err := writer.Update(t.Context(), vaultID, input); !errors.Is(err, host.ErrNotExist) {
		t.Errorf("missing note returned %v", err)
	}
	files.WriteFile(notePath, "ordinary note")
	if _, err := writer.Update(t.Context(), vaultID, input); !errors.Is(err, searchnote.ErrNotASearch) {
		t.Errorf("ordinary note returned %v", err)
	}
	files.WriteFile(notePath, oldNote)
	if _, err := writer.Update(t.Context(), vaultID, input); !errors.Is(err, errNoQuery) {
		t.Errorf("saved search returned %v", err)
	}
}

func TestWriteReturnsErrorsWithoutStartingARun(t *testing.T) {
	failure := errors.New("the host is unavailable")
	for name, test := range map[string]struct {
		arrange func(*notes, *runs)
		want    error
	}{
		"check":      {func(_ *notes, r *runs) { r.checkErr = failure }, failure},
		"changed":    {func(n *notes, _ *runs) { n.writeErr = host.ErrStale }, ErrChanged},
		"write":      {func(n *notes, _ *runs) { n.writeErr = failure }, failure},
		"scan":       {func(n *notes, _ *runs) { n.scanErr = failure }, failure},
		"two blocks": {func(n *notes, _ *runs) { n.WriteFile(notePath, oldNote+"```numen-query\nsecond\n```\n") }, nil},
	} {
		t.Run(name, func(t *testing.T) {
			writer, files, runner := newWriter()
			files.WriteFile(notePath, oldNote)
			test.arrange(files, runner)
			_, err := writer.Write(t.Context(), vaultID, notePath, query)
			if err == nil || test.want != nil && !errors.Is(err, test.want) || len(runner.started) != 0 {
				t.Errorf("err = %v, runs = %v, want the failure and no run", err, runner.started)
			}
		})
	}
}

func TestWriteDistinguishesAReplacedEditFromACanceledCall(t *testing.T) {
	writer, files, runner := newWriter()
	files.WriteFile(notePath, oldNote)
	runner.checkErr = context.Canceled
	problems, err := writer.Write(t.Context(), vaultID, notePath, query)
	if err != nil || problems == nil || len(problems) != 0 {
		t.Errorf("replaced edit returned %v, %v, want an empty list", problems, err)
	}
	text := query
	if _, err := writer.Update(t.Context(), vaultID, UpdateInput{Path: notePath, Query: &text}); !errors.Is(err, ErrSuperseded) {
		t.Errorf("replaced update returned %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	runner.onCheck = cancel
	if _, err := writer.write(ctx, vaultID, notePath, query); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled check returned %v", err)
	}
	if _, err := writer.Write(ctx, vaultID, notePath, query); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled call returned %v", err)
	}
	if raw, _ := files.ReadContent(notePath); raw != oldNote || len(runner.started) != 0 {
		t.Errorf("note = %q, runs = %v, want no change", raw, runner.started)
	}
}

func TestWriteKeepsProblemsAndReturnsAnEmptyListOnSuccess(t *testing.T) {
	writer, files, runner := newWriter()
	files.WriteFile(notePath, oldNote)
	runner.problems = []resultcache.Problem{{Message: "bad query"}}
	problems, err := writer.Write(t.Context(), vaultID, notePath, query)
	if err != nil || len(problems) != 1 || len(runner.started) != 0 {
		t.Errorf("problems = %v, err = %v, runs = %v", problems, err, runner.started)
	}
	runner.problems = nil
	problems, err = writer.Write(t.Context(), vaultID, notePath, query)
	if err != nil || problems == nil || len(problems) != 0 || !slices.Equal(runner.started, []string{notePath}) {
		t.Errorf("problems = %v, err = %v, runs = %v", problems, err, runner.started)
	}
}
