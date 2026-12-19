// Package service is the composition root of Numen Account: it builds the adapters and the use cases, keeps the restore,
// the link and the chain of this device carried to the account server, and answers the methods of the views.
package service

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/account/backend/api"
	"github.com/jiva-studio/numen/plugins/account/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/account/backend/internal/adapter/besthealth"
	"github.com/jiva-studio/numen/plugins/account/backend/internal/adapter/clock"
	"github.com/jiva-studio/numen/plugins/account/backend/internal/adapter/datafile"
	"github.com/jiva-studio/numen/plugins/account/backend/internal/adapter/hostidentity"
	"github.com/jiva-studio/numen/plugins/account/backend/internal/adapter/supervisor"
	"github.com/jiva-studio/numen/plugins/account/backend/ports"
	"github.com/jiva-studio/numen/plugins/account/backend/wire/errorwire"
)

const (
	requestTimeout = 30 * time.Second
	settingServer  = "server"
)

var errNoServer = session.ErrNoServer

// parts are the adapters of the host the runtime builds the work of an address from.
type parts struct {
	identity *hostidentity.Identity
	core     *account.Client
	health   ports.Health
	clock    ports.Clock
	data     *datafile.File
}

// runtime keeps the work of Numen Account running against the account server of the setting server, and runs it again
// when that address changes.
type runtime struct {
	parts      parts
	supervisor *supervisor.Supervisor
	failures   *errorwire.Failures

	mu      sync.Mutex
	backend *Backend
}

func newRuntime(p parts) *runtime {
	r := &runtime{parts: p, supervisor: nil, failures: errorwire.NewFailures(), mu: sync.Mutex{}, backend: nil}
	r.supervisor = supervisor.New(r.start)
	return r
}

func (r *runtime) configure(values map[string]string) { r.supervisor.Configure(values[settingServer]) }

func (r *runtime) stop() { r.supervisor.Stop() }

func (r *runtime) getBackend() (*Backend, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.backend == nil {
		return nil, errNoServer
	}
	return r.backend, nil
}

func (r *runtime) start(ctx context.Context, address string) map[string]func(context.Context) error {
	backend, flows := newWork(r.parts, address)
	r.mu.Lock()
	r.backend = backend
	r.mu.Unlock()
	go func() {
		<-ctx.Done()
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.backend == backend {
			r.backend = nil
		}
	}()
	return flows
}

// App is the backend of Numen Account: Mount registers its methods and keeps its work running.
type App struct {
	runtime *runtime
}

// NewApp returns the backend, not yet mounted.
func NewApp() *App { return &App{runtime: nil} }

// Mount registers the methods of the views, and keeps the restore, the link and the chain of this device carried to the
// account server of the setting server from the moment the host configures the plugin. It starts again over the new
// address when the setting changes.
func (a *App) Mount(s *server.Server) error {
	endpoint, err := s.GetHostEndpoint()
	if err != nil {
		return err
	}
	core := account.NewClient(endpoint)
	a.runtime = newRuntime(parts{
		identity: hostidentity.New(core), core: core, health: besthealth.New(health.NewClient(endpoint)), clock: clock.System{}, data: datafile.New(),
	})
	service := s.NewAPI(api.Service)
	mountMethods(service, a.runtime)
	if err := service.Err(); err != nil {
		return err
	}
	s.SetUpdateConfig(a.runtime.configure)
	s.AddCloser(func() error {
		a.runtime.stop()
		return nil
	})
	return nil
}

func handle[T any](ctx context.Context, r *runtime, operation string, call func(b *Backend) (T, error)) (T, error) {
	backend, err := r.getBackend()
	if err == nil {
		var result T
		if result, err = call(backend); err == nil {
			return result, nil
		}
	}
	var none T
	code, text := r.failures.Describe(ctx, operation, err)
	return none, server.NewAPIError(code, text)
}

func mountCall[G, Q, R any](service *server.API, r *runtime, method string, group func(*Backend) G, call func(G, context.Context, Q) (R, error)) {
	server.Handle(service, method, func(ctx context.Context, request Q) (R, error) {
		return handle(ctx, r, method, func(b *Backend) (R, error) { return call(group(b), ctx, request) })
	})
}

func newHTTPClient() *http.Client { return &http.Client{Timeout: requestTimeout} }
