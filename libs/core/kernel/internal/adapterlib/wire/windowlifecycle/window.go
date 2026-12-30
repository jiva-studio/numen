package windowlifecycle

import (
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/work"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/locales"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/textwire"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/watchstream"
)

// Editor is the name of the editor window. A request names its target window,
// and a window serves only requests naming it.
const Editor = "editor"

// ErrAnotherWindow is a question naming a window other than the one it reached.
var ErrAnotherWindow = errors.New("that is another window")

// ErrNoCancellableTask is a cancel naming a task that is not listed or cannot
// be canceled.
var ErrNoCancellableTask = errors.New("no cancellable task has that id")

// Window is one window of this application, as the schema describes it: the
// running tasks and the connected clients that take part in the flush at quit.
//
// Both windows share this implementation, so tasks have one wire shape and the
// quit drain is implemented once.
//
// HandleError receives the cause of each failed task.
type Window struct {
	Name string

	Tasks TaskList

	GetVault func() string

	HandleError func(error)

	clients flushCoordinator
}

// WatchTasks streams the running tasks until the client disconnects.
// The full list is sent on every change, and the first message is sent
// immediately: a stream silent until the next change is indistinguishable from
// one that never opened.
func (w *Window) WatchTasks(
	ctx context.Context,
	r *connect.Request[v1.WatchTasksRequest],
	out *connect.ServerStream[v1.WatchTasksResponse],
) error {
	if err := w.checkWindowName(r.Msg.GetWindowId()); err != nil {
		return err
	}
	filter := r.Msg.GetTextSubject()
	subject := textwire.ReadTaskSubject(filter)
	if filter != nil && !subject.IsComplete() {
		return connect.NewError(connect.CodeInvalidArgument, errors.New("a text subject requires a vault, path and kind"))
	}
	if w.Tasks == nil {
		// A window that does nothing behind itself still answers, so a client
		// has one thing to listen to.
		return out.Send(&v1.WatchTasksResponse{TextSubject: filter})
	}

	keepalive := func(last *v1.WatchTasksResponse) *v1.WatchTasksResponse {
		if last == nil {
			return &v1.WatchTasksResponse{TextSubject: filter}
		}
		return last
	}
	return watchstream.RunWatch(ctx, out, watchstream.ResendInterval, keepalive, func(ctx context.Context, send func(*v1.WatchTasksResponse) error) error {
		return sendTaskUpdates(ctx, w.Tasks.Watch(ctx), subject, send)
	})
}

func sendTaskUpdates(
	ctx context.Context, watch <-chan []work.Task, subject work.TextSubject, send func(*v1.WatchTasksResponse) error,
) error {
	filter := textwire.WriteTaskSubject(subject)
	for {
		select {
		case <-ctx.Done():
			return nil
		case list, ok := <-watch:
			if !ok {
				return nil
			}
			if err := send(&v1.WatchTasksResponse{TextSubject: filter, Tasks: describeTasks(subject.SelectTasks(list))}); err != nil {
				return err
			}
		}
	}
}

// WatchWindowClose streams quit notifications until the client disconnects.
func (w *Window) WatchWindowClose(
	ctx context.Context,
	r *connect.Request[v1.WatchWindowCloseRequest],
	out *connect.ServerStream[v1.WatchWindowCloseResponse],
) error {
	if err := w.checkWindowName(r.Msg.GetWindowId()); err != nil {
		return err
	}
	token, notified, isDone := w.clients.registerClient()
	defer isDone()

	// The token is resent as the keepalive, and a client without one cannot respond to a flush
	// request, so it is sent first: a stream silent until quit is indistinguishable from one that never
	// opened.
	resendToken := func(*v1.WatchWindowCloseResponse) *v1.WatchWindowCloseResponse {
		return &v1.WatchWindowCloseResponse{Token: token}
	}
	return watchstream.RunWatch(ctx, out, watchstream.ResendInterval, resendToken, func(ctx context.Context, send func(*v1.WatchWindowCloseResponse) error) error {
		if err := send(&v1.WatchWindowCloseResponse{Token: token}); err != nil {
			return err
		}
		return sendFlushRequests(ctx, notified, send)
	})
}

func sendFlushRequests(
	ctx context.Context, notified <-chan string, send func(*v1.WatchWindowCloseResponse) error,
) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		case request, isOpen := <-notified:
			if !isOpen {
				return nil
			}
			if err := send(&v1.WatchWindowCloseResponse{Token: request, IsFlushRequired: true}); err != nil {
				return err
			}
		}
	}
}

// ReportPendingWork records the flush state a client reports.
func (w *Window) ReportPendingWork(
	_ context.Context,
	r *connect.Request[v1.ReportPendingWorkRequest],
) (*connect.Response[v1.ReportPendingWorkResponse], error) {
	if err := w.checkWindowName(r.Msg.GetWindowId()); err != nil {
		return nil, err
	}
	w.clients.recordFlush(r.Msg.GetToken(), parseFlushResult(r.Msg.GetResult()))
	return connect.NewResponse(&v1.ReportPendingWorkResponse{}), nil
}

// GetCurrentVault returns the identity of the vault open in this window.
func (w *Window) GetCurrentVault(
	_ context.Context,
	r *connect.Request[v1.GetCurrentVaultRequest],
) (*connect.Response[v1.GetCurrentVaultResponse], error) {
	if err := w.checkWindowName(r.Msg.GetWindowId()); err != nil {
		return nil, err
	}
	out := &v1.GetCurrentVaultResponse{}
	if w.GetVault != nil {
		out.VaultId = w.GetVault()
	}
	return connect.NewResponse(out), nil
}

// CancelTask stops the listed task with the id the request names.
func (w *Window) CancelTask(
	_ context.Context,
	r *connect.Request[v1.CancelTaskRequest],
) (*connect.Response[v1.CancelTaskResponse], error) {
	if err := w.checkWindowName(r.Msg.GetWindowId()); err != nil {
		return nil, err
	}
	if w.Tasks == nil || !w.Tasks.Cancel(r.Msg.GetId()) {
		return nil, connect.NewError(connect.CodeNotFound, ErrNoCancellableTask)
	}
	return connect.NewResponse(&v1.CancelTaskResponse{}), nil
}

func (w *Window) checkWindowName(named string) error {
	if named == w.Name {
		return nil
	}
	return connect.NewError(connect.CodeNotFound, ErrAnotherWindow)
}

// AddTask puts one piece of work in the list.
func (w *Window) AddTask(pos work.Task) {
	if w == nil || w.Tasks == nil {
		return
	}
	if pos.Cause != nil && w.HandleError != nil {
		w.HandleError(fmt.Errorf("%s: %w", locales.GetEnglishText(pos.Title, pos.Params), pos.Cause))
	}
	w.Tasks.Set(pos)
}

// RemoveTask takes one piece of work out of the list.
func (w *Window) RemoveTask(id string) {
	if w != nil && w.Tasks != nil {
		w.Tasks.Remove(id)
	}
}

// RequestFlush requests every client to write its unsaved work and waits for
// the request to end. It returns false when a client holds work awaiting a user
// decision, or when another request superseded this one.
func (w *Window) RequestFlush(ctx context.Context) bool {
	request := w.clients.startRequest()
	select {
	case <-request.allWritten:
	case <-request.questionRaised:
	case <-request.superseded:
	case <-ctx.Done():
	}
	return !request.isPending() && w.clients.getRunningRequest() == request
}

// IsQuestionOpen reports whether the running request has a client awaiting a user decision with
// its work unwritten.
func (w *Window) IsQuestionOpen() bool {
	request := w.clients.getRunningRequest()
	return request != nil && request.isPending() && !request.isWritten()
}

// WaitForFlush waits for the running request to end with every client written.
func (w *Window) WaitForFlush(ctx context.Context) bool {
	request := w.clients.getRunningRequest()
	if request == nil {
		return false
	}
	select {
	case <-request.allWritten:
		return true
	case <-request.superseded:
		return false
	case <-ctx.Done():
		return false
	}
}

// CancelFlush ends the running request and releases its waiters.
func (w *Window) CancelFlush() { w.clients.endRequest() }

func describeTasks(list []work.Task) []*v1.Task {
	out := make([]*v1.Task, 0, len(list))
	for _, item := range list {
		out = append(out, &v1.Task{
			Id:             item.ID,
			TextSubject:    textwire.WriteTaskSubject(item.TextSubject),
			Title:          item.Title,
			Detail:         item.About,
			CompletedCount: item.Count,
			TotalCount:     item.Total,
			FailureReason:  item.Error,
			Params:         item.Params,
			IsUserStarted:  item.IsUserStarted,
			Unit:           convertUnit(item.Unit),
			PluginId:       item.PluginID,
			PluginName:     item.PluginName,
			IsCancellable:  item.Cancel != nil,
			Kind:           convertKind(item.Kind),
		})
	}
	return out
}

func convertUnit(in work.Unit) v1.Unit {
	switch in {
	case work.Bytes:
		return v1.Unit_UNIT_BYTES
	case work.Seconds:
		return v1.Unit_UNIT_SECONDS
	case work.Things:
		return v1.Unit_UNIT_THINGS
	}
	return v1.Unit_UNIT_THINGS
}

func convertKind(in work.Kind) v1.TaskKind {
	if in == work.KindNotice {
		return v1.TaskKind_TASK_KIND_NOTICE
	}
	return v1.TaskKind_TASK_KIND_UNSPECIFIED
}

// TaskList is the list of what the window is doing, which the window shows and lets the user cancel from.
type TaskList interface {
	Watch(ctx context.Context) <-chan []work.Task
	Cancel(id string) bool
	Set(task work.Task)
	Remove(id string)
	List() []work.Task
}
