package plugin_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint"
	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/wiretest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/pluginhost"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/run"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

func openHostEndpoint(t *testing.T, host *pluginhost.Host) (*run.Tasks, string) {
	t.Helper()
	tasks := run.NewTasks()
	lender, _ := lendEndpoint(host, hostendpoint.Address)
	lender.Update(func(l *hostendpoint.Lent) { l.Work = run.NewPluginWork(&run.Lock{}, tasks, nil) })
	port, err := host.Supervision.Services.OpenHostEndpoint(t.Context())
	if err != nil || port == 0 {
		t.Fatalf("the host endpoint is not serving: port %d, %v", port, err)
	}
	return tasks, "http://127.0.0.1:" + strconv.Itoa(port)
}

func reportOpenTask(ctx context.Context, address, token string) error {
	client := numenv1connect.NewHostQueueServiceClient(http.DefaultClient, address, connect.WithInterceptors(transport.CreateAuthInterceptor(token)))
	_, err := client.ReportTask(ctx, connect.NewRequest(&v1.ReportTaskRequest{Task: &v1.Task{Id: "scan.sample", TotalCount: 4}}))
	return err
}

func TestATaskReportedBeforeTheReadyLineBlocksIdleEviction(t *testing.T) {
	host := newDiscoveredHost(t)
	_, address := openHostEndpoint(t, host)
	launches := holdLaunches(t, host)
	result := startInBackground(t, host, workingPlugin)
	launch := receive(t, "the launch", launches)

	if err := reportOpenTask(t.Context(), address, launch.token); err != nil {
		t.Errorf("the report of the starting plugin was refused: %v", err)
	}
	close(launch.proceed)

	started := receive(t, "the end of the start", result)
	if started.err != nil {
		t.Fatalf("EnsureActive() = %v", started.err)
	}
	host.Management.Activation.Release(workingPlugin, started.endpoint.Token, getTestHolder())
	if evicted := host.Management.Teardown.EvictIdle(t.Context(), 0, 50*time.Millisecond); len(evicted) != 0 {
		t.Errorf("evicted %v while the task of the start is open", evicted)
	}
}

func TestAStartingPluginHasThePermissionsOfItsManifest(t *testing.T) {
	host := newDiscoveredHost(t)
	_, address := openHostEndpoint(t, host)
	launches := holdLaunches(t, host)
	result := startInBackground(t, host, workingPlugin)
	launch := receive(t, "the launch", launches)
	client := numenv1connect.NewHostAccountServiceClient(
		http.DefaultClient, address, connect.WithInterceptors(transport.CreateAuthInterceptor(launch.token)))

	_, err := client.GetPublicIdentity(t.Context(), connect.NewRequest(&v1.GetPublicIdentityRequest{}))
	close(launch.proceed)

	if connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Errorf("a starting plugin whose manifest does not declare the identity got %v, want permission denied", err)
	}
	if started := receive(t, "the end of the start", result); started.err != nil {
		t.Fatalf("EnsureActive() = %v", started.err)
	}
}

func TestAFailedStartClearsTheTasksAndTheTokenOfThePlugin(t *testing.T) {
	errNoBinary := errors.New("no such binary")
	for name, output := range map[string]func(t *testing.T) (io.ReadCloser, error){
		"the launch fails": func(*testing.T) (io.ReadCloser, error) { return nil, errNoBinary },
		"no ready line":    func(*testing.T) (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("")), nil },
		"another protocol": func(t *testing.T) (io.ReadCloser, error) {
			t.Helper()
			return wiretest.GetReadyOutput(wiretest.ServePing(t, manifest.ProtocolVersion+1)), nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			host := newDiscoveredHost(t)
			tasks, address := openHostEndpoint(t, host)
			stdout, launchErr := output(t)
			var token string
			host.Supervision.Processes.SetLauncher(func(ctx context.Context, _ manifest.DiscoveredPlugin, _ int, given string) (*os.Process, io.ReadCloser, error) {
				token = given
				if err := reportOpenTask(ctx, address, given); err != nil {
					t.Errorf("the report of the starting plugin was refused: %v", err)
				}
				if launchErr != nil {
					return nil, nil, launchErr
				}
				cmd := wiretest.NewIdleCommand(context.WithoutCancel(ctx))
				if err := cmd.Start(); err != nil {
					return nil, nil, err
				}
				return cmd.Process, stdout, nil
			})

			if _, err := host.Management.Activation.EnsureActive(t.Context(), workingPlugin, getTestHolder()); err == nil {
				t.Fatal("the start succeeded")
			}

			if err := reportOpenTask(t.Context(), address, token); connect.CodeOf(err) != connect.CodeUnauthenticated {
				t.Errorf("a call with the token of the failed start got %v, want unauthenticated", err)
			}
			if listed := tasks.List(); len(listed) != 0 {
				t.Errorf("the tasks of the failed start are listed: %+v", listed)
			}
		})
	}
}

func TestABuiltInPluginCallsTheHostWhileItIsMounted(t *testing.T) {
	host := newBuiltInHost(t)
	_, address := openHostEndpoint(t, host)
	backend := newBuiltInBackend()
	serve := backend.serve("first tools")
	registerBuiltIn(t, host.Management, newBuiltInManifest(firstBuiltInID), func(vars map[string]string) (http.Handler, error) {
		if err := reportOpenTask(t.Context(), address, vars["NUMEN_PLUGIN_TOKEN"]); err != nil {
			t.Errorf("the report of the mounted plugin was refused: %v", err)
		}
		return serve(vars)
	})

	if _, err := host.Management.Activation.EnsureActive(t.Context(), firstBuiltInID, getTestHolder()); err != nil {
		t.Fatalf("EnsureActive() = %v", err)
	}
}

func TestAPluginThatCallsItselfDuringItsStartIsRefusedAtOnce(t *testing.T) {
	host := newDiscoveredHost(t)
	launches := holdLaunches(t, host)
	result := startInBackground(t, host, workingPlugin)
	launch := receive(t, "the launch", launches)

	// A call that waited for the start would wait for as long as the launch is held.
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	_, err := host.Management.Activation.EnsureActive(plugindomain.WithCallingProcess(ctx, workingPlugin), workingPlugin, getTestHolder())
	close(launch.proceed)

	if unavailable, ok := errors.AsType[*plugindomain.UnavailableError](err); !ok || unavailable.Reason != plugindomain.NotStarted {
		t.Errorf("EnsureActive() of the starting plugin itself = %v, want that it is not started", err)
	}
	if started := receive(t, "the end of the start", result); started.err != nil {
		t.Fatalf("EnsureActive() = %v", started.err)
	}
}

func TestAReleaseAskedDuringTheStartIsDropped(t *testing.T) {
	host := newDiscoveredHost(t)
	launches := holdLaunches(t, host)
	result := startInBackground(t, host, workingPlugin)
	launch := receive(t, "the launch", launches)

	host.Management.Teardown.ReleaseProcess(t.Context(), workingPlugin)
	close(launch.proceed)

	started := receive(t, "the end of the start", result)
	if started.err != nil {
		t.Fatalf("EnsureActive() = %v", started.err)
	}
	if endpointOf(host.Management, workingPlugin).Token != launch.token {
		t.Error("the plugin does not run after its start")
	}
}

func TestTheEndOfAStoppedBuiltInPluginKeepsTheTasksOfItsNextStart(t *testing.T) {
	host := newBuiltInHost(t)
	tasks, address := openHostEndpoint(t, host)
	stopping := &drainingLifecycle{asked: make(chan struct{}), answer: make(chan struct{})}
	next := newBuiltInBackend().serve("first tools")
	isStarted := false
	registerBuiltIn(t, host.Management, newBuiltInManifest(firstBuiltInID), func(vars map[string]string) (http.Handler, error) {
		if !isStarted {
			isStarted = true
			mux := http.NewServeMux()
			mux.Handle(numenv1connect.NewPluginLifecycleServiceHandler(stopping))
			return mux, nil
		}
		if err := reportOpenTask(t.Context(), address, vars["NUMEN_PLUGIN_TOKEN"]); err != nil {
			t.Errorf("the report of the next start was refused: %v", err)
		}
		return next(vars)
	})
	if _, err := host.Management.Activation.EnsureActive(t.Context(), firstBuiltInID, getTestHolder()); err != nil {
		t.Fatalf("EnsureActive() = %v", err)
	}
	stopped := make(chan error, 1)
	go func() { stopped <- host.Management.Teardown.StopPlugin(t.Context(), firstBuiltInID) }()
	receive(t, "the request to shut down", stopping.asked)

	_, err := host.Management.Activation.EnsureActive(t.Context(), firstBuiltInID, getTestHolder())
	close(stopping.answer)
	if stopErr := receive(t, "the end of the stop", stopped); err != nil || stopErr != nil {
		t.Fatalf("the next start: %v, the stop: %v", err, stopErr)
	}

	if listed := tasks.List(); len(listed) != 1 {
		t.Errorf("the tasks are %+v, want the one of the next start", listed)
	}
}
