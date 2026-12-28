package plugin_test

import (
	"context"
	"net/http"
	"os"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/pluginhost"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/lifecycle"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/wiretest"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/run"
)

// taskHost is a running, idle host whose plugin reports tasks through the host endpoint.
type taskHost struct {
	host    *pluginhost.Host
	process *os.Process
	client  numenv1connect.HostQueueServiceClient
}

func newTaskHost(t *testing.T) taskHost {
	t.Helper()
	host := newDiscoveredHost(t)
	var started atomic.Int32
	var procs []*os.Process
	host.Supervision.Processes.SetLauncher(startSleepLauncher(t, &started, &procs))
	lender, _ := lendEndpoint(host, hostendpoint.Address)
	lender.Update(func(l *hostendpoint.Lent) { l.Work = run.NewPluginWork(&run.Lock{}, run.NewTasks(), nil) })
	if _, err := host.Management.Activation.EnsureActive(t.Context(), workingPlugin, getTestHolder()); err != nil {
		t.Fatal(err)
	}
	host.Management.Activation.Release(workingPlugin, endpointOf(host.Management, workingPlugin).Token, getTestHolder())
	return taskHost{host: host, process: procs[0], client: newTaskClient(t, host)}
}

func newTaskClient(t *testing.T, host *pluginhost.Host) numenv1connect.HostQueueServiceClient {
	t.Helper()
	port, err := host.Supervision.Services.OpenHostEndpoint(t.Context())
	if err != nil || port == 0 {
		t.Fatalf("the host endpoint is not serving: port %d, %v", port, err)
	}
	token := endpointOf(host.Management, workingPlugin).Token
	return numenv1connect.NewHostQueueServiceClient(
		http.DefaultClient, "http://127.0.0.1:"+strconv.Itoa(port), connect.WithInterceptors(transport.CreateAuthInterceptor(token)))
}

func (w taskHost) reportTask(t *testing.T, id string, done, total int64) {
	t.Helper()
	_, err := w.client.ReportTask(t.Context(), connect.NewRequest(&v1.ReportTaskRequest{Task: &v1.Task{Id: id, CompletedCount: done, TotalCount: total}}))
	if err != nil {
		t.Fatal(err)
	}
}

func (w taskHost) finishTask(t *testing.T, id string) {
	t.Helper()
	if _, err := w.client.FinishTask(t.Context(), connect.NewRequest(&v1.FinishTaskRequest{Id: id})); err != nil {
		t.Fatal(err)
	}
}

func (w taskHost) listEvictedIDs(t *testing.T) []string {
	t.Helper()
	return w.host.Management.Teardown.EvictIdle(t.Context(), 0, 50*time.Millisecond)
}

func TestAnOpenTaskBlocksIdleEviction(t *testing.T) {
	w := newTaskHost(t)
	w.reportTask(t, "scan.sample", 1, 5)

	if evicted := w.listEvictedIDs(t); len(evicted) != 0 {
		t.Fatalf("evicted %v while a task is open", evicted)
	}
	w.reportTask(t, "scan.sample", 3, 5)
	if evicted := w.listEvictedIDs(t); len(evicted) != 0 {
		t.Fatalf("evicted %v while a task is open after a second report", evicted)
	}

	w.finishTask(t, "scan.sample")
	if evicted := w.listEvictedIDs(t); len(evicted) != 1 || evicted[0] != workingPlugin {
		t.Fatalf("evicted %v after the task finished, want the plugin", evicted)
	}
}

func TestAnOpenTaskHoldsThePluginForItsTitleAndParams(t *testing.T) {
	w := newTaskHost(t)
	task := &v1.Task{Id: "scan.sample", Title: "task.scan", Params: map[string]string{"file": "mill.pdf"}, TotalCount: 5}
	if _, err := w.client.ReportTask(t.Context(), connect.NewRequest(&v1.ReportTaskRequest{Task: task})); err != nil {
		t.Fatal(err)
	}

	sup, _ := w.host.Management.Activation.GetSupervisor(workingPlugin)
	usage, _ := sup.GetUsage()

	if len(usage.Holders) != 1 || usage.Holders[0].Why != "task.scan" || usage.Holders[0].Params["file"] != "mill.pdf" {
		t.Errorf("the holders are %+v, want the task with its file", usage.Holders)
	}
}

func TestATaskEndedByItsReportAllowsIdleEviction(t *testing.T) {
	for name, report := range map[string]*v1.Task{
		"counted to its total": {Id: "scan.sample", CompletedCount: 5, TotalCount: 5},
		"failed":               {Id: "scan.sample", CompletedCount: 1, TotalCount: 5, FailureReason: "disk full"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newTaskHost(t)
			w.reportTask(t, "scan.sample", 0, 0)
			if evicted := w.listEvictedIDs(t); len(evicted) != 0 {
				t.Fatalf("evicted %v while a task with nothing to count is open", evicted)
			}
			if _, err := w.client.ReportTask(t.Context(), connect.NewRequest(&v1.ReportTaskRequest{Task: report})); err != nil {
				t.Fatal(err)
			}
			if evicted := w.listEvictedIDs(t); len(evicted) != 1 {
				t.Fatalf("evicted %v after the task ended, want the plugin", evicted)
			}
		})
	}
}

func TestTwoOpenTasksNeedTwoFinishes(t *testing.T) {
	w := newTaskHost(t)
	w.reportTask(t, "first", 0, 4)
	w.reportTask(t, "second", 0, 4)

	w.finishTask(t, "first")
	if evicted := w.listEvictedIDs(t); len(evicted) != 0 {
		t.Fatalf("evicted %v with one task still open", evicted)
	}
	w.finishTask(t, "first")
	if evicted := w.listEvictedIDs(t); len(evicted) != 0 {
		t.Fatalf("evicted %v after the same task finished twice", evicted)
	}

	w.finishTask(t, "second")
	if evicted := w.listEvictedIDs(t); len(evicted) != 1 {
		t.Fatalf("evicted %v after both tasks finished, want the plugin", evicted)
	}
}

func TestARunningQueueTurnBlocksIdleEviction(t *testing.T) {
	w := newTaskHost(t)
	ctx, closeStream := context.WithCancel(t.Context())
	defer closeStream()
	stream, err := w.client.EnqueueWork(ctx, connect.NewRequest(&v1.EnqueueWorkRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if !stream.Receive() || stream.Msg().GetState() != v1.WorkState_WORK_STATE_RUNNING {
		t.Fatalf("the turn did not start: %v", stream.Err())
	}
	if evicted := w.listEvictedIDs(t); len(evicted) != 0 {
		t.Fatalf("evicted %v during a running turn", evicted)
	}

	closeStream()
	wiretest.WaitUntil(t, "the plugin is evictable after its turn", func() bool {
		return len(w.listEvictedIDs(t)) == 1
	})
}

func TestACrashClearsTheOpenTasks(t *testing.T) {
	w := newTaskHost(t)
	w.reportTask(t, "scan.sample", 0, 4)

	wiretest.KillProcess(t, w.process)
	waitForProcessExit(t, supervisorOf(w.host.Management, workingPlugin).GetExitSignal())

	if _, err := w.host.Management.Activation.EnsureActive(t.Context(), workingPlugin, getTestHolder()); err != nil {
		t.Fatalf("restart after the crash: %v", err)
	}
	w.host.Management.Activation.Release(workingPlugin, endpointOf(w.host.Management, workingPlugin).Token, getTestHolder())
	if evicted := w.listEvictedIDs(t); len(evicted) != 1 || evicted[0] != workingPlugin {
		t.Fatalf("evicted %v, want the restarted plugin without the crashed process's task", evicted)
	}
}
func TestATaskReportedAfterTheReleaseDoesNotCancelIt(t *testing.T) {
	w := newTaskHost(t)
	w.reportTask(t, "first", 0, 4)
	w.host.Management.Teardown.ReleaseProcess(t.Context(), workingPlugin)
	w.reportTask(t, "second", 0, 4)

	w.finishTask(t, "first")
	if state := supervisorOf(w.host.Management, workingPlugin).GetState(); state == lifecycle.StateDormant {
		t.Fatal("the released plugin stopped while a task is open")
	}
	w.finishTask(t, "second")

	wiretest.WaitUntil(t, "the released plugin to stop once its tasks finished", func() bool {
		return supervisorOf(w.host.Management, workingPlugin).GetState() == lifecycle.StateDormant
	})
}

func TestAQueueTurnTakenAfterTheReleaseDoesNotCancelIt(t *testing.T) {
	w := newTaskHost(t)
	w.reportTask(t, "first", 0, 4)
	w.host.Management.Teardown.ReleaseProcess(t.Context(), workingPlugin)
	ctx, closeStream := context.WithCancel(t.Context())
	defer closeStream()
	stream, err := w.client.EnqueueWork(ctx, connect.NewRequest(&v1.EnqueueWorkRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if !stream.Receive() || stream.Msg().GetState() != v1.WorkState_WORK_STATE_RUNNING {
		t.Fatalf("the turn did not start: %v", stream.Err())
	}
	w.finishTask(t, "first")

	closeStream()

	wiretest.WaitUntil(t, "the released plugin to stop once its turn ended", func() bool {
		return supervisorOf(w.host.Management, workingPlugin).GetState() == lifecycle.StateDormant
	})
}
