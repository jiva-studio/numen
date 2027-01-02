package hostendpoint

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint/connections"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint/help"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint/logwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
)

const (
	Address                       = "127.0.0.1:0"
	hostEndpointHeaderTimeout     = 10 * time.Second
	hostEndpointShutdownTolerance = 5 * time.Second
	bearerPrefix                  = "Bearer "
)

var (
	errUnknownCaller = errors.New("the token names no plugin that runs or starts")
	errNotTCP        = errors.New("the host endpoint has no TCP address")
	errNotLoopback   = errors.New("the host endpoint is not bound to the loopback interface")
)

// Endpoint serves the calls plugins make to the host. It binds the loopback
// interface and serves a call only for the token the host issued to a plugin that
// runs or starts.
type Endpoint struct {
	callers     Callers
	tasks       taskLeases
	server      *http.Server
	serveResult chan error
	connections *connections.Tracker
}

// Open starts serving the host service on the address, which is a
// free loopback port by default, with the identity calls of accounts.
func Open(ctx context.Context, address string, callers Callers, accounts AccountCalls) (*Endpoint, error) {
	if err := checkLoopback(address); err != nil {
		return nil, err
	}
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", address)
	if err != nil {
		return nil, fmt.Errorf("listen for plugins: %w", err)
	}
	linked, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		return nil, errors.Join(fmt.Errorf("%w: %s", errNotTCP, listener.Addr()), listener.Close())
	}
	endpoint := &Endpoint{callers: callers, serveResult: make(chan error, 1), connections: connections.NewTracker()}

	gate := endpoint.newPermissionOption()
	mux := http.NewServeMux()
	mux.Handle(numenv1connect.NewHostDependencyServiceHandler(&dependencyEndpoint{endpoint: endpoint}, gate))
	mux.Handle(numenv1connect.NewConnectionCallServiceHandler(newConnectionCalls(endpoint, callers.CallCancels), gate))
	vault.Mount(mux, endpoint, callers.Lent, gate)
	mux.Handle(numenv1connect.NewHostAccountServiceHandler(&accountEndpoint{auth: endpoint, calls: accounts}, gate))
	help.Mount(mux, endpoint, callers.Lent, gate)
	mux.Handle(numenv1connect.NewHostStoreServiceHandler(&storeEndpoint{endpoint: endpoint}, gate))
	mux.Handle(numenv1connect.NewHostTextServiceHandler(&textEndpoint{endpoint: endpoint}, gate))
	mux.Handle(numenv1connect.NewHostCollectionServiceHandler(&collectionEndpoint{endpoint: endpoint}, gate))
	mux.Handle(numenv1connect.NewHostQueueServiceHandler(&queueEndpoint{endpoint: endpoint}, gate))
	mux.Handle(numenv1connect.NewHostAudioServiceHandler(&audioEndpoint{endpoint: endpoint}, gate))
	mux.Handle(numenv1connect.NewHostSearchServiceHandler(&searchEndpoint{endpoint: endpoint}, gate))
	mux.Handle(numenv1connect.NewHostSearchRunServiceHandler(&searchRunEndpoint{searchEndpoint: searchEndpoint{endpoint: endpoint}}, gate))
	mux.Handle(numenv1connect.NewSearchServiceHandler(&searchTextEndpoint{searchEndpoint: searchEndpoint{endpoint: endpoint}}, gate))
	mux.Handle(numenv1connect.NewPluginToolServiceHandler(&toolEndpoint{endpoint: endpoint}, gate))
	mux.Handle(numenv1connect.NewHostToolServiceHandler(&hostToolEndpoint{endpoint: endpoint}, gate))
	mux.Handle(numenv1connect.NewHostWindowServiceHandler(&windowEndpoint{endpoint: endpoint}, gate))
	mux.Handle(numenv1connect.NewPluginHealthServiceHandler(&healthEndpoint{endpoint: endpoint}, gate))
	mux.Handle(numenv1connect.NewHostProcessServiceHandler(&processEndpoint{endpoint: endpoint}, gate))
	logwriter.Mount(mux, endpoint, endpoint.getLogWriter, gate)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		endpoint.connections.StartCall(r.Context())
		if pluginID, err := endpoint.Authenticate(r.Header.Get("Authorization")); err == nil {
			caller := plugin.Caller{PluginID: pluginID}
			r = r.WithContext(plugin.WithCallingProcess(plugin.WithCaller(r.Context(), caller), pluginID))
		}
		mux.ServeHTTP(w, r)
	})
	endpoint.server = &http.Server{
		Addr: linked.String(), Handler: handler, ReadHeaderTimeout: hostEndpointHeaderTimeout,
		ConnState: endpoint.connections.Track, ConnContext: endpoint.connections.AddToContext,
	}
	go func() {
		defer close(endpoint.serveResult)
		// Serve returns http.ErrServerClosed after Close.
		if err := endpoint.server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
			endpoint.serveResult <- err
		}
	}()
	return endpoint, nil
}

// GetPort returns the loopback port the endpoint serves on.
func (e *Endpoint) GetPort() int {
	address, err := netip.ParseAddrPort(e.server.Addr)
	if err != nil {
		return 0
	}
	return int(address.Port())
}

// Close stops the endpoint and waits for the calls being served to end, up to
// the context. A connection that serves no call is closed at once.
func (e *Endpoint) Close(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, hostEndpointShutdownTolerance)
	defer cancel()
	e.connections.CloseWithoutCall()
	if err := e.server.Shutdown(ctx); err != nil {
		return fmt.Errorf("close host endpoint: %w", errors.Join(err, e.server.Close()))
	}
	if err := <-e.serveResult; err != nil {
		return fmt.Errorf("serve host endpoint: %w", err)
	}
	return nil
}

func (e *Endpoint) getVault(header http.Header) (*vault.Access, error) {
	return vault.Select(e.callers.Lent.GetPluginVault(), header)
}

func (e *Endpoint) getLogWriter() logwriter.Writer {
	if e.callers.Lent == nil {
		return nil
	}
	return e.callers.Lent.GetPluginLogs()
}

func (e *Endpoint) Authenticate(header string) (string, error) {
	token, found := strings.CutPrefix(header, bearerPrefix)
	pluginID, recognized := e.callers.Activation.GetPluginIDByToken(token)
	if !found || !recognized {
		return "", connect.NewError(connect.CodeUnauthenticated, errUnknownCaller)
	}
	return pluginID, nil
}

func (e *Endpoint) isStoppingCaller(header string) bool {
	token, found := strings.CutPrefix(header, bearerPrefix)
	return found && e.callers.Processes != nil && e.callers.Processes.IsStoppingProcess(token)
}

// IsTakingFile reports whether the plugin takes the file at the path, as the manifests of the plugins declare.
func (e *Endpoint) IsTakingFile(pluginID, path string, noteTypes []domain.NoteType) bool {
	return e.callers.Manifests == nil || e.callers.Manifests.IsTakingFile(pluginID, path, noteTypes)
}

// IsVaultProvider reports whether the manifest of the plugin declares the capability vault.provider.
func (e *Endpoint) IsVaultProvider(pluginID string) bool {
	return e.callers.Manifests != nil && e.callers.Manifests.IsVaultProvider(pluginID)
}

func checkLoopback(address string) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("host endpoint address %q: %w", address, err)
	}
	ip, err := netip.ParseAddr(host)
	if err != nil || !ip.IsLoopback() {
		return fmt.Errorf("%w: %q", errNotLoopback, address)
	}
	return nil
}

// ClearPluginTasks forgets the tasks a plugin reported once its process has ended.
func (e *Endpoint) ClearPluginTasks(pluginID string) {
	e.tasks.clear(pluginID)
}
