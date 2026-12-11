// Package service is the backend of the todos plugin: it serves the tasks of the notes to the
// plugin's frontend.
package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/todos/backend/api"
	"github.com/jiva-studio/numen/plugins/todos/backend/internal/adapter/clock"
	hostadapter "github.com/jiva-studio/numen/plugins/todos/backend/internal/adapter/host"
	"github.com/jiva-studio/numen/plugins/todos/backend/internal/adapter/lock"
	logadapter "github.com/jiva-studio/numen/plugins/todos/backend/internal/adapter/log"
	"github.com/jiva-studio/numen/plugins/todos/backend/internal/adapter/snapshot"
	"github.com/jiva-studio/numen/plugins/todos/backend/ports"
	"github.com/jiva-studio/numen/plugins/todos/backend/usecase/complete"
	"github.com/jiva-studio/numen/plugins/todos/backend/usecase/edit"
	"github.com/jiva-studio/numen/plugins/todos/backend/usecase/persist"
	"github.com/jiva-studio/numen/plugins/todos/backend/usecase/query"
	"github.com/jiva-studio/numen/plugins/todos/backend/usecase/scan"
	getday "github.com/jiva-studio/numen/plugins/todos/backend/usecase/today"
	"github.com/jiva-studio/numen/plugins/todos/backend/wire/queryfns"
	"github.com/jiva-studio/numen/plugins/todos/backend/wire/tasktools"
	"github.com/jiva-studio/numen/plugins/todos/backend/wire/todos"
)

const (
	defaultLimit = 500
	maxLimit     = 2000
	ignoredKey   = "ignoredFolders"
	flushTimeout = 5 * time.Second
)

func getSummary(tasks *query.Query) func(context.Context, api.GetSummaryRequest) (api.Summary, error) {
	return func(_ context.Context, req api.GetSummaryRequest) (api.Summary, error) {
		summary := tasks.Summarize(req.Today)
		return api.Summary{
			IsReady:            summary.IsReady,
			OverdueCount:       summary.OverdueCount,
			TodayCount:         summary.TodayCount,
			NextSevenDaysCount: summary.NextSevenDaysCount,
			NoDateCount:        summary.NoDateCount,
			UnreadableCount:    summary.UnreadableCount,
		}, nil
	}
}

func listTasks(tasks *query.Query) func(context.Context, api.ListTasksRequest) (api.ListTasksResponse, error) {
	return func(_ context.Context, req api.ListTasksRequest) (api.ListTasksResponse, error) {
		f, err := todos.DecodeFilter(req.Filter)
		if err != nil {
			return api.ListTasksResponse{}, server.NewAPIError(server.CodeInvalidArgument, err.Error())
		}
		listing := tasks.List(req.Today, f, todos.ClampLimit(req.Limit, defaultLimit, maxLimit))
		encoded := make([]api.Task, 0, len(listing.Tasks))
		for _, task := range listing.Tasks {
			encoded = append(encoded, todos.EncodeTask(task))
		}
		return api.ListTasksResponse{Tasks: encoded, Total: listing.Total, Revision: listing.Revision}, nil
	}
}

func listFields(tasks *query.Query) func(context.Context, api.ListFieldsRequest) (api.ListFieldsResponse, error) {
	return func(_ context.Context, _ api.ListFieldsRequest) (api.ListFieldsResponse, error) {
		return todos.EncodeFields(tasks.ListFields()), nil
	}
}

func refreshIndex(tasks *scan.Scanner) func(context.Context, api.RefreshIndexRequest) (api.RefreshIndexResponse, error) {
	return func(ctx context.Context, req api.RefreshIndexRequest) (api.RefreshIndexResponse, error) {
		if err := tasks.Refresh(ctx, req.Paths, todos.DecodeRenames(req.Renamed)); err != nil {
			return api.RefreshIndexResponse{}, convertError("refresh the index", err)
		}
		return api.RefreshIndexResponse{}, nil
	}
}

func watchTasks(tasks *query.Query) func(context.Context, api.WatchTasksRequest, func(api.WatchTasksMessage) error) error {
	return func(ctx context.Context, _ api.WatchTasksRequest, send func(api.WatchTasksMessage) error) error {
		return tasks.Watch(ctx, func(revision uint64, isReady bool) error {
			return send(api.WatchTasksMessage{Revision: revision, IsReady: isReady})
		})
	}
}

func convertError(action string, err error) error {
	switch {
	case errors.Is(err, host.ErrNoVault), errors.Is(err, host.ErrUnknownVault):
		return server.NewAPIError(server.CodeFailedPrecondition, err.Error())
	case errors.Is(err, host.ErrPermissionDenied):
		return server.NewAPIError(server.CodePermissionDenied, err.Error())
	}
	return fmt.Errorf("%s: %w", action, err)
}

func startBackgroundIndex(ctx context.Context, stop context.CancelFunc, s *server.Server, keeper *persist.Keeper, scanner *scan.Scanner, log ports.Log) {
	s.AddCloser(func() error {
		flushCtx, cancelFlush := context.WithTimeout(context.WithoutCancel(ctx), flushTimeout)
		defer cancelFlush()
		return keeper.Flush(flushCtx)
	})
	exitCh := make(chan struct{})
	go func() {
		defer close(exitCh)
		startIndex(ctx, keeper, scanner, log)
	}()
	s.AddCloser(func() error {
		stop()
		<-exitCh
		return nil
	})
}

func setTaskDone(done *complete.SetTaskDone) func(context.Context, api.SetTaskDoneRequest) (api.SetTaskDoneResponse, error) {
	return func(ctx context.Context, req api.SetTaskDoneRequest) (api.SetTaskDoneResponse, error) {
		result, err := done.Execute(ctx, complete.Request{
			Path: req.Path, Line: req.Line, IsProseLine: req.IsProseLine, Raw: req.Raw, IsDone: req.IsDone, Today: req.Today,
		})
		if errors.Is(err, complete.ErrInvalidToday) {
			return api.SetTaskDoneResponse{}, server.NewAPIError(server.CodeInvalidArgument, err.Error())
		}
		if err != nil {
			return api.SetTaskDoneResponse{}, convertError("change the task", err)
		}
		return todos.EncodeResult(result), nil
	}
}

func mountAgentSurface(s *server.Server, vaults *Vaults, getToday getday.GetToday) error {
	functions, err := queryfns.New(vaults, getToday)
	if err != nil {
		return err
	}
	registry, err := tasktools.New(vaults, getToday).BuildRegistry()
	if err != nil {
		return err
	}
	functions.Mount(s)
	registry.Mount(s)
	return nil
}

// taskIndex is the use cases that fill the index of the tasks and read it.
type taskIndex struct {
	scanner *scan.Scanner
	query   *query.Query
}

func mount(ctx context.Context, s *server.Server, tasks taskIndex, done *complete.SetTaskDone, log ports.Log) error {
	s.SetUpdateConfig(func(values map[string]string) {
		encoded, isSet := values[ignoredKey]
		if !isSet {
			return
		}
		var folders []string
		if err := json.Unmarshal([]byte(encoded), &folders); err != nil {
			log.Error("read the ignored folders", err)
			return
		}
		if err := tasks.scanner.SetIgnoredFolders(ctx, folders); err != nil {
			log.Error("apply the ignored folders", err)
		}
	})
	a := s.NewAPI(api.Service)
	server.Handle(a, api.MethodGetSummary, getSummary(tasks.query))
	server.Handle(a, api.MethodListTasks, listTasks(tasks.query))
	server.Handle(a, api.MethodListFields, listFields(tasks.query))
	server.Handle(a, api.MethodRefreshIndex, refreshIndex(tasks.scanner))
	server.Handle(a, api.MethodSetTaskDone, setTaskDone(done))
	server.Stream(a, api.MethodWatchTasks, watchTasks(tasks.query))
	return a.Err()
}

func startIndex(ctx context.Context, keeper *persist.Keeper, scanner *scan.Scanner, log ports.Log) {
	err := keeper.Start(ctx)
	if err == nil || ctx.Err() != nil {
		return
	}
	log.Error("start the task index", err)
	if err := scanner.Scan(ctx); err != nil && ctx.Err() == nil {
		log.Error("scan the notes for tasks", err)
	}
}

// Mount registers the service on s and starts reading the notes of the vault the host shows.
func Mount(s *server.Server) error {
	vault, err := hostadapter.NewFromEnv()
	if err != nil {
		return err
	}
	log := logadapter.Slog{}
	store := todos.NewIndex()
	saver := persist.NewSaver(store, snapshot.New(""), clock.System{}.StartTimer, log)
	revision := todos.NewRevision(saver.Schedule)
	scanner := scan.New(scan.Sources{Files: vault, Notes: vault, Front: vault, Parse: todos.ParseNote}, store, revision)
	tasks := taskIndex{scanner: scanner, query: query.New(store, revision)}
	keeper := persist.NewKeeper(saver, revision, scanner, persist.Feed{Changes: vault, Cursors: snapshot.NewCursorStore})
	writeLock := lock.New()
	done := complete.New(vault, vault, scanner, writeLock)
	editor := edit.New(vault, vault, scanner, writeLock)
	getToday := getday.New(clock.System{})
	listed := complete.NewSetListedTaskDone(editor, done, getToday)
	vaults := NewVaults(vault.GetVaultID, tasks.query, tasktools.Scope{Tasks: tasks.query, Editor: editor, Completer: listed})
	ctx, stop := context.WithCancel(context.Background())
	if err := mount(ctx, s, tasks, done, log); err != nil {
		stop()
		return err
	}
	if err := mountAgentSurface(s, vaults, getToday); err != nil {
		stop()
		return err
	}
	startBackgroundIndex(ctx, stop, s, keeper, scanner, log)
	return nil
}
