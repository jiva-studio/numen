package windowlifecycle

import (
	"context"
	"maps"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/work"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/run"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

func openTaskStream(t *testing.T, tasks *run.Tasks) *connect.ServerStreamForClient[v1.WatchTasksResponse] {
	t.Helper()
	return openTaskStreamFor(t, tasks, &v1.WatchTasksRequest{WindowId: Editor})
}

func openTaskStreamFor(t *testing.T, tasks *run.Tasks, request *v1.WatchTasksRequest) *connect.ServerStreamForClient[v1.WatchTasksResponse] {
	t.Helper()

	route, handler := numenv1connect.NewWindowServiceHandler(&Window{Name: Editor, Tasks: tasks})
	mux := http.NewServeMux()
	mux.Handle(route, handler)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	ctx, stop := context.WithTimeout(t.Context(), 10*time.Second)
	t.Cleanup(stop)

	client := numenv1connect.NewWindowServiceClient(server.Client(), server.URL)
	stream, err := client.WatchTasks(ctx, connect.NewRequest(request))
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, stream)
	return stream
}

func TestWatchTasksFollowsOnlyTheRequestedText(t *testing.T) {
	tasks := run.NewTasks()
	wanted := work.TextSubject{VaultID: "notes", Path: "Talk.mp3", Kind: "transcript"}
	tasks.Set(work.Task{ID: "notice", About: wanted.Path})
	tasks.Set(work.Task{ID: "elsewhere", TextSubject: work.TextSubject{VaultID: "family", Path: wanted.Path, Kind: wanted.Kind}})
	tasks.Set(work.Task{ID: "other file", TextSubject: work.TextSubject{VaultID: wanted.VaultID, Path: "Other.mp3", Kind: wanted.Kind}})
	tasks.Set(work.Task{ID: "other kind", TextSubject: work.TextSubject{VaultID: wanted.VaultID, Path: wanted.Path, Kind: "summary"}})
	tasks.Set(work.Task{ID: "work", TextSubject: wanted})
	stream := openTaskStreamFor(t, tasks, &v1.WatchTasksRequest{
		WindowId: Editor, TextSubject: &v1.TextTaskSubject{VaultId: "notes", Path: "Talk.mp3", Kind: "transcript"},
	})
	list := receiveTasks(t, stream)
	if len(list) != 1 || list[0].GetId() != "work" || list[0].GetTextSubject().GetPath() != wanted.Path {
		t.Fatalf("got %v, want the one task of the requested text", list)
	}
	tasks.Remove("work")
	if list := receiveTasks(t, stream); len(list) != 0 {
		t.Fatalf("got %v after the task ended, want no tasks", list)
	}
	subject := stream.Msg().GetTextSubject()
	if subject.GetVaultId() != "notes" || subject.GetPath() != "Talk.mp3" || subject.GetKind() != "transcript" {
		t.Fatalf("empty snapshot confirms %v, want the requested text", subject)
	}
}

func TestWatchTasksRejectsAnIncompleteSubject(t *testing.T) {
	tasks := run.NewTasks()
	tasks.Set(work.Task{ID: "notice"})
	for _, subject := range []*v1.TextTaskSubject{
		{}, {Path: "Talk.mp3", Kind: "transcript"}, {VaultId: "notes", Kind: "transcript"}, {VaultId: "notes", Path: "Talk.mp3"},
	} {
		stream := openTaskStreamFor(t, tasks, &v1.WatchTasksRequest{WindowId: Editor, TextSubject: subject})
		if stream.Receive() || connect.CodeOf(stream.Err()) != connect.CodeInvalidArgument {
			t.Fatalf("incomplete subject %v answered %v, %v", subject, stream.Msg(), stream.Err())
		}
	}
}

func receiveTasks(t *testing.T, stream *connect.ServerStreamForClient[v1.WatchTasksResponse]) []*v1.Task {
	t.Helper()
	if !stream.Receive() {
		t.Fatalf("the stream ended: %v", stream.Err())
	}
	return stream.Msg().GetTasks()
}

// A client receives each list when the following write arrives, so a list with
// no write after it is never delivered. The stream repeats an unchanged
// snapshot, which clears finished work from the running display.
func TestTasksStream_RepeatsUnchangedSnapshot(t *testing.T) {
	tasks := run.NewTasks()
	stream := openTaskStream(t, tasks)

	if first := receiveTasks(t, stream); len(first) != 0 {
		t.Fatalf("expected 0 tasks, got %d", len(first))
	}

	tasks.Set(work.Task{ID: "recognition", Title: "Recognizing a scan"})
	for telling := range 2 {
		list := receiveTasks(t, stream)
		if len(list) != 1 || list[0].GetId() != "recognition" {
			t.Fatalf("telling %d said %v", telling+1, list)
		}
	}

	tasks.Remove("recognition")
	for telling := range 2 {
		if list := receiveTasks(t, stream); len(list) != 0 {
			t.Fatalf("telling %d said %v, and the work had ended", telling+1, list)
		}
	}
}

// Two windows can be open on the same vault, so a request identifies its
// window. A request naming another window is not answered with this window's
// list.
func TestTasksStream_RejectsOtherWindowName(t *testing.T) {
	route, handler := numenv1connect.NewWindowServiceHandler(
		&Window{Name: "another", Tasks: run.NewTasks()},
	)
	mux := http.NewServeMux()
	mux.Handle(route, handler)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	client := numenv1connect.NewWindowServiceClient(server.Client(), server.URL)
	stream, err := client.WatchTasks(t.Context(), connect.NewRequest(&v1.WatchTasksRequest{WindowId: Editor}))
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, stream)
	if stream.Receive() {
		t.Fatalf("another window answered for the editor: %v", stream.Msg().GetTasks())
	}
	if connect.CodeOf(stream.Err()) != connect.CodeNotFound {
		t.Errorf("the answer was %v", stream.Err())
	}

	if _, err := client.ReportPendingWork(t.Context(), connect.NewRequest(&v1.ReportPendingWorkRequest{
		WindowId: Editor,
		Token:    "0",
		Result:   v1.FlushResult_FLUSH_RESULT_WRITTEN,
	})); connect.CodeOf(err) != connect.CodeNotFound {
		t.Errorf("a flush for the editor was answered %v", err)
	}
}

func TestWatchTasksSendsThePluginOfEachTask(t *testing.T) {
	tasks := run.NewTasks()
	stream := openTaskStream(t, tasks)
	receiveTasks(t, stream)

	tasks.Set(work.Task{ID: "one", Title: "Reading", PluginID: "md.example.engine", PluginName: "Example Engine"})
	list := receiveTasks(t, stream)
	if len(list) != 1 || list[0].GetPluginId() != "md.example.engine" || list[0].GetPluginName() != "Example Engine" {
		t.Fatalf("got %v, want the task of md.example.engine named Example Engine", list)
	}
}

func TestWatchTasksSendsTheParamsOfEachTask(t *testing.T) {
	tasks := run.NewTasks()
	stream := openTaskStream(t, tasks)
	receiveTasks(t, stream)

	tasks.Set(work.Task{ID: "one", Title: "task.read", Params: map[string]string{"file": "tide.pdf"}, PluginID: "md.example.engine"})

	list := receiveTasks(t, stream)
	if len(list) != 1 || list[0].GetTitle() != "task.read" || !maps.Equal(list[0].GetParams(), map[string]string{"file": "tide.pdf"}) {
		t.Fatalf("got %v, want the task task.read with its file", list)
	}
}

// CancelTask cancels the context of the listed task and leaves the task in
// the list, which its work removes once it has stopped.
func TestCancelTaskCancelsTheTaskByID(t *testing.T) {
	tasks := run.NewTasks()
	running, cancel := context.WithCancel(t.Context())
	defer cancel()
	tasks.Set(work.Task{ID: "indexing", Title: "Indexing", Cancel: cancel})
	tasks.Set(work.Task{ID: "plugin:md.example.engine:one", Title: "Reading"})

	route, handler := numenv1connect.NewWindowServiceHandler(&Window{Name: Editor, Tasks: tasks})
	mux := http.NewServeMux()
	mux.Handle(route, handler)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	client := numenv1connect.NewWindowServiceClient(server.Client(), server.URL)

	stream := openTaskStream(t, tasks)
	list := receiveTasks(t, stream)
	if len(list) != 2 || !list[0].GetIsCancellable() || list[1].GetIsCancellable() {
		t.Fatalf("got %v, want the core task cancellable and the plugin task not", list)
	}

	if _, err := client.CancelTask(t.Context(), connect.NewRequest(&v1.CancelTaskRequest{
		WindowId: Editor, Id: "indexing",
	})); err != nil {
		t.Fatal(err)
	}
	if running.Err() == nil {
		t.Fatal("the task's context is not canceled")
	}

	for _, id := range []string{"plugin:md.example.engine:one", "missing"} {
		_, err := client.CancelTask(t.Context(), connect.NewRequest(&v1.CancelTaskRequest{WindowId: Editor, Id: id}))
		if connect.CodeOf(err) != connect.CodeNotFound {
			t.Errorf("canceling %q answered %v, want not found", id, err)
		}
	}
	_, err := client.CancelTask(t.Context(), connect.NewRequest(&v1.CancelTaskRequest{WindowId: "another", Id: "indexing"}))
	if connect.CodeOf(err) != connect.CodeNotFound {
		t.Errorf("a cancel naming another window answered %v", err)
	}
}
