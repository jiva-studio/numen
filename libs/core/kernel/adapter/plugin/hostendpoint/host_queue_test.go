package hostendpoint

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/work"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/run"
)

func newQueueClient(t *testing.T, work *run.PluginWork, token string) numenv1connect.HostQueueServiceClient {
	t.Helper()
	return newQueueClientOver(t, newCallers(), work, token)
}

func newQueueClientOver(t *testing.T, fakeCallers *callers, work *run.PluginWork, token string) numenv1connect.HostQueueServiceClient {
	t.Helper()
	fakeCallers.work = work
	mux := http.NewServeMux()
	mux.Handle(numenv1connect.NewHostQueueServiceHandler(&queueEndpoint{endpoint: &Endpoint{callers: fakeCallers.asCallers()}}))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return numenv1connect.NewHostQueueServiceClient(server.Client(), server.URL, connect.WithInterceptors(transport.CreateAuthInterceptor(token)))
}

func openWork(
	t *testing.T, ctx context.Context, client numenv1connect.HostQueueServiceClient, isUserStarted bool, want v1.WorkState,
) *connect.ServerStreamForClient[v1.EnqueueWorkResponse] {
	t.Helper()
	stream, err := client.EnqueueWork(ctx, connect.NewRequest(&v1.EnqueueWorkRequest{IsUserStarted: isUserStarted}))
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, stream)
	readState(t, stream, want)
	return stream
}

func readState(t *testing.T, stream *connect.ServerStreamForClient[v1.EnqueueWorkResponse], want v1.WorkState) {
	t.Helper()
	if !stream.Receive() {
		t.Fatalf("the stream ended before %s: %v", want, stream.Err())
	}
	if got := stream.Msg().GetState(); got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

type queueError struct{ WorkQueue }

func (queueError) EnqueueWork(context.Context, string, bool, func()) (*run.Lease, error) {
	return nil, errors.New("queue failure")
}

func TestQueueFailureAndCancellationReleaseProcessLease(t *testing.T) {
	fake := newCallers()
	fake.work = queueError{}
	endpoint := &queueEndpoint{endpoint: &Endpoint{callers: fake.asCallers()}}
	req := authorizeAsA(connect.NewRequest(&v1.EnqueueWorkRequest{}))
	ctx, cancel := context.WithCancel(t.Context())
	err := endpoint.EnqueueWork(ctx, req, nil)
	cancel()
	if connect.CodeOf(err) != connect.CodeAborted {
		t.Errorf("queue error = %v, want aborted", err)
	}
	err = endpoint.EnqueueWork(ctx, req, nil)
	if connect.CodeOf(err) != connect.CodeCanceled {
		t.Errorf("queue error = %v, want canceled", err)
	}
	if got := fake.getAcquireCount("md.numen.a"); got != 0 {
		t.Errorf("leases after queue errors = %d, want 0", got)
	}
}

func TestQueueRequiresAuthenticationAndAWorkService(t *testing.T) {
	endpoint := &queueEndpoint{endpoint: &Endpoint{callers: newCallers().asCallers()}}
	ctx := t.Context()
	work := connect.NewRequest(&v1.EnqueueWorkRequest{})
	finish := connect.NewRequest(&v1.FinishTaskRequest{})
	enqueueErr := endpoint.EnqueueWork(ctx, work, nil)
	_, finishErr := endpoint.FinishTask(ctx, finish)
	checkHostCodes(t, connect.CodeUnauthenticated, map[string]error{"enqueue": enqueueErr, "finish": finishErr})
	enqueueErr = endpoint.EnqueueWork(ctx, authorizeAsA(work), nil)
	_, finishErr = endpoint.FinishTask(ctx, authorizeAsA(finish))
	checkHostCodes(t, connect.CodeUnavailable, map[string]error{"enqueue": enqueueErr, "finish": finishErr})
}

func TestTaskLeasePerProcessAndTask(t *testing.T) {
	fake := newCallers()
	fake.work = run.NewPluginWork(&run.Lock{}, run.NewTasks(), nil)
	host := &Endpoint{callers: fake.asCallers()}
	endpoint := &queueEndpoint{endpoint: host}
	ctx := t.Context()
	const id = "md.numen.a"
	report := func(token, taskID string, count, total int64, want int) {
		t.Helper()
		req := connect.NewRequest(&v1.ReportTaskRequest{Task: &v1.Task{Id: taskID, Title: "Read", CompletedCount: count, TotalCount: total}})
		req.Header().Set("Authorization", "Bearer "+token)
		if _, err := endpoint.ReportTask(ctx, req); err != nil {
			t.Fatal(err)
		}
		if got := fake.getAcquireCount(id); got != want {
			t.Fatalf("token %q task %q: leases = %d, want %d", token, taskID, got, want)
		}
	}
	report("token-a", "scan", 0, 1, 1)
	report("token-a", "scan", 1, 1, 0)
	report("token-a", "scan", 1, 1, 0)
	report("token-a", "scan", 0, 0, 1)
	report("token-a", "scan", 1, 0, 1)
	report("token-a", "read", 1, 3, 2)
	fake.plugins["token-new"] = id
	report("token-new", "read", 2, 3, 3)
	host.ClearPluginTasks(id)
	report("token-new", "read", 2, 3, 4)
}

func TestEnqueueWorkRunsUserWorkFirst(t *testing.T) {
	lock := &run.Lock{}
	work := run.NewPluginWork(lock, run.NewTasks(), nil)
	release, err := lock.Acquire(t.Context(), true, nil)
	if err != nil {
		t.Fatal(err)
	}

	background := openWork(t, t.Context(), newQueueClient(t, work, "token-a"), false, v1.WorkState_WORK_STATE_WAITING)
	requestedCtx, closeRequested := context.WithCancel(t.Context())
	requested := openWork(t, requestedCtx, newQueueClient(t, work, "token-b"), true, v1.WorkState_WORK_STATE_WAITING)

	release()
	readState(t, requested, v1.WorkState_WORK_STATE_RUNNING)
	readState(t, requested, v1.WorkState_WORK_STATE_CONTENDED)

	closeRequested()
	readState(t, background, v1.WorkState_WORK_STATE_RUNNING)
}

func TestEnqueueWorkEndsStreamOfClearedPlugin(t *testing.T) {
	work := run.NewPluginWork(&run.Lock{}, run.NewTasks(), nil)
	stream := openWork(t, t.Context(), newQueueClient(t, work, "token-a"), false, v1.WorkState_WORK_STATE_RUNNING)

	work.ClearPlugin("md.numen.a")
	ended := make(chan bool, 1)
	go func() { ended <- stream.Receive() }()
	select {
	case isMore := <-ended:
		if isMore {
			t.Fatalf("the stream went on with %s", stream.Msg().GetState())
		}
	case <-time.After(time.Second):
		t.Fatal("the stream of a stopped plugin did not end")
	}
	openWork(t, t.Context(), newQueueClient(t, work, "token-c"), false, v1.WorkState_WORK_STATE_RUNNING)
}

func TestReportTaskUsesCallerPluginID(t *testing.T) {
	tasks := run.NewTasks()
	client := newQueueClient(t, run.NewPluginWork(&run.Lock{}, tasks, nil), "token-a")

	_, err := client.ReportTask(t.Context(), connect.NewRequest(&v1.ReportTaskRequest{Task: &v1.Task{
		Id: "scan.pdf", Title: "Recognizing", Detail: "scan.pdf", CompletedCount: 2, TotalCount: 9, Unit: v1.Unit_UNIT_BYTES,
		IsUserStarted: true, PluginId: "md.numen.other", Params: map[string]string{"file": "scan.pdf"},
		TextSubject: &v1.TextTaskSubject{VaultId: "notes", Path: "scan.pdf", Kind: "recognition"},
	}}))
	if err != nil {
		t.Fatal(err)
	}
	want := work.Task{
		ID: "plugin:md.numen.a:scan.pdf", Title: "Recognizing", About: "scan.pdf", Count: 2, Total: 9,
		Unit: work.Bytes, IsUserStarted: true, PluginID: "md.numen.a", Params: map[string]string{"file": "scan.pdf"},
		TextSubject: work.TextSubject{VaultID: "notes", Path: "scan.pdf", Kind: "recognition"},
	}
	if got := tasks.List(); len(got) != 1 || !reflect.DeepEqual(got[0], want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}

	if _, err := client.FinishTask(t.Context(), connect.NewRequest(&v1.FinishTaskRequest{Id: "scan.pdf"})); err != nil {
		t.Fatal(err)
	}
	if got := tasks.List(); len(got) != 0 {
		t.Fatalf("got %+v after finishing, want none", got)
	}
}

func TestQueueRejectsCallerWithoutToken(t *testing.T) {
	client := newQueueClient(t, run.NewPluginWork(&run.Lock{}, run.NewTasks(), nil), "token-unknown")
	_, err := client.ReportTask(t.Context(), connect.NewRequest(&v1.ReportTaskRequest{Task: &v1.Task{Id: "a"}}))
	if code := readCode(t, err); code != connect.CodeUnauthenticated {
		t.Fatalf("got %s, want unauthenticated", code)
	}
}

func TestEnqueueWorkAcquiresPluginForStream(t *testing.T) {
	work := run.NewPluginWork(&run.Lock{}, run.NewTasks(), nil)
	fakeCallers := newCallers()
	fakeCallers.releases = make(chan string, 1)
	ctx, closeStream := context.WithCancel(t.Context())
	openWork(t, ctx, newQueueClientOver(t, fakeCallers, work, "token-a"), true, v1.WorkState_WORK_STATE_RUNNING)

	if got := fakeCallers.getAcquireCount("md.numen.a"); got != 1 {
		t.Fatalf("the plugin is held %d times during its turn, want 1", got)
	}
	closeStream()
	select {
	case <-fakeCallers.releases:
	case <-time.After(5 * time.Second):
		t.Fatal("the plugin was not released after its turn ended")
	}
	if got := fakeCallers.getAcquireCount("md.numen.a"); got != 0 {
		t.Fatalf("the plugin is still held %d times after its turn ended", got)
	}
}
