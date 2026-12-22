// Package core exposes the core to the mobile platform.
//
// One call starts a server on the loopback interface and returns its listening
// port. Every request to it must carry the token that Token returns as a bearer
// credential. The requests follow the schema in libs/shared/protocol, the same
// schema the desktop window uses.
package core

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jiva-studio/numen/apps/mobile/notes/internal/platform"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/audioinput"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/identityfile"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor"
	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifestjson"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
	agentsnumen "github.com/jiva-studio/numen/plugins/agents-numen"
	agentsservice "github.com/jiva-studio/numen/plugins/agents-numen/backend/service"
	vaulttools "github.com/jiva-studio/numen/plugins/agents-tools-vault"
	vaulttoolsservice "github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/service"
	embeddings "github.com/jiva-studio/numen/plugins/engines-embeddings"
	account "github.com/jiva-studio/numen/plugins/numen-account"
	accountapi "github.com/jiva-studio/numen/plugins/numen-account/backend/api"
	accountservice "github.com/jiva-studio/numen/plugins/numen-account/backend/service"
	numencompute "github.com/jiva-studio/numen/plugins/numen-compute"
	computeservice "github.com/jiva-studio/numen/plugins/numen-compute/backend/service"
	numensync "github.com/jiva-studio/numen/plugins/numen-sync"
	syncapi "github.com/jiva-studio/numen/plugins/numen-sync/backend/api"
	syncservice "github.com/jiva-studio/numen/plugins/numen-sync/backend/service"
	themespresets "github.com/jiva-studio/numen/plugins/themes-presets"
	taxonomy "github.com/jiva-studio/numen/plugins/tools-taxonomy"
	taxonomyservice "github.com/jiva-studio/numen/plugins/tools-taxonomy/backend/service"
	plexgraph "github.com/jiva-studio/numen/plugins/views-plex-graph"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
)

// mobileTarget is the target name plugins declare to run in the mobile application.
const mobileTarget = "mobile.notes"

// Core holds the one server the platform starts. Starting again while active
// answers with the port it already has.
type Core struct {
	mu       sync.Mutex
	running  *runningCore
	platform platform.Inputs
}

// NewCore returns a core with no server running.
func NewCore() *Core { return &Core{} }

type runningCore struct {
	lifecycles  []lifecycleCall
	inFlight    sync.WaitGroup
	port        int
	token       string
	isDown      atomic.Bool
	streams     *streamCanceler
	stop        context.CancelFunc
	opened      *editor.Installation
	server      *http.Server
	stopPlugins func(context.Context) error
	audio       *audioinput.Input
}

type mobilePlugins struct {
	execution         *container.PluginExecution
	preferences       *container.PluginPreferences
	endpoints         *container.PluginEndpoints
	lifecycleServices []string
	fileTextPluginID  string
	followAccount     func(context.Context)
	settingPlugins    phonePlugins
	stopSettings      func()
}

func (p mobilePlugins) stop(ctx context.Context) error {
	// A change delivered after the stop reads the settings file, and a read that finds the file gone writes the
	// defaults into its folder.
	p.stopSettings()
	return container.StopPlugins(p.execution.Watch, ctx)
}

// Start opens the vault under dir and serves it. It returns the port, which the
// server chooses.
//
// A server that still runs and still takes connections keeps its port. One whose
// serve ended, or whose port no longer takes a connection, is closed and opened
// again on a new port: the phone may take the socket of an application that was
// away from the screen a long time.
//
// dir is the folder the platform provides for application data. The vault, the
// index and the settings are stored under it.
func (c *Core) Start(dir string) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.running != nil && !c.running.isDown.Load() && isAccepting(c.running.port) {
		return c.running.port, nil
	}
	if err := c.closeServer(); err != nil {
		return 0, err
	}
	return c.openAndServe(dir)
}

func (c *Core) openAndServe(dir string) (int, error) {
	if err := setHomeFolders(dir); err != nil {
		return 0, err
	}

	cfg := makeConfig(dir)
	res := makeResources(os.Stderr)
	if keys := c.getKeyStore(); keys != nil {
		container.SetKeys(res, keys)
		// gomutants:disable-next-line STATEMENT_REMOVE reason="nothing follows the identity progress before the plugin host opens below, so the change reaches no listener"
		container.GetIdentityProgress(res).NotifyChange()
	}
	res.Stores.Chains = identityfile.Open(dir)
	if c.platform.DeviceName.GetInstanceName() != "" {
		res.Stores.Names = c.platform.DeviceName
	}
	// The first vault of the phone, the folder "vault", is on the list from the first start and is then the vault
	// shown last. The phone opens the vault it showed last.
	if err := registerFirstVault(cfg, res, dir); err != nil {
		return 0, err
	}
	toShow, err := cfg.OpenVaultToShow()
	if err != nil {
		return 0, err
	}
	first, err := toShow.Execute("")
	if err != nil {
		return 0, err
	}

	plugins, err := openPluginHost(dir, cfg, res)
	if err != nil {
		return 0, err
	}

	ctx, stop := context.WithCancel(context.Background())
	cfg, err = c.applySettingsFile(ctx, dir, cfg, plugins, res)
	if err != nil {
		stop()
		return 0, errors.Join(err, plugins.stop(context.Background()))
	}
	plugins.followAccount(ctx)
	// The themes come from the installation. If the themes folder cannot be
	// created, only the default theme is loaded. A theme named in the settings
	// that is missing from the catalog is reported on the platform log.
	opened, err := cfg.OpenEditor(plugins.execution, plugins.preferences, plugins.endpoints, res, ctx, container.WindowRequest{Vault: first, Out: os.Stderr})
	if err != nil {
		stop()
		return 0, errors.Join(err, plugins.stop(context.Background()))
	}

	listener, err := listenLocal(ctx)
	if err != nil {
		stop()
		return 0, errors.Join(err, plugins.stop(context.Background()), opened.Close())
	}

	return c.startLocalServer(listener, stop, opened, plugins, res, filepath.Join(dir, vaultsFolder))
}

func (c *Core) startLocalServer(
	listener localListener,
	stop context.CancelFunc,
	opened *editor.Installation,
	plugins mobilePlugins,
	res *container.Resources,
	vaultsDir string,
) (int, error) {
	// The phone shows the vault, its notes and the tree they are filed in, the search over their text, the list of its
	// vaults and the synced vaults it can open, the health items of the plugins, the calls of the operations of the
	// connections, which run the agent, the semantic search settings and vectors, file text commands and results,
	// the themes, and the services of the plugins of the phone. The socket is reachable by every process on the phone.
	handler, token := opened.NewLocalHandler(
		http.NotFoundHandler(),
		numenv1connect.VaultServiceName,
		numenv1connect.VaultsServiceName,
		numenv1connect.RemoteVaultServiceName,
		numenv1connect.NoteServiceName,
		numenv1connect.FileServiceName,
		numenv1connect.PluginHealthServiceName,
		numenv1connect.IdentityServiceName,
		numenv1connect.SearchServiceName,
		numenv1connect.ConnectionCallServiceName,
		numenv1connect.SettingsServiceName,
		numenv1connect.VectorRecipeServiceName,
		numenv1connect.CommandServiceName,
		numenv1connect.TextServiceName,
		numenv1connect.ThemeServiceName,
		editor.AllPluginServices,
	)
	streams := &streamCanceler{}
	// A vault is added, or made from a synced vault, only as a folder directly in vaultsDir, and the folder of a vault
	// that is added is made first: the phone has no folder picker. The phone renames no vault, and removes only the
	// copy of a synced vault.
	// The preflight of the browser carries no credentials, so the origin policy stands outside the
	// token check.
	limited := limitSettingsCalls(newPhoneSettingKeys(plugins.settingPlugins), token, limitVaultCalls(vaultsDir, token, handler))
	limited = limitFileTextCalls(token, plugins.fileTextPluginID, limited)
	httpServer := &http.Server{
		ReadHeaderTimeout: readHeaderTimeout,
		Handler:           allowOrigin(c.getPageOrigin(), withStreamCancel(streams, refuseIdentityCalls(limited))),
	}
	c.running = &runningCore{
		lifecycles:  collectLifecycles(plugins.lifecycleServices, handler, token),
		port:        listener.port,
		token:       token,
		streams:     streams,
		stop:        stop,
		opened:      opened,
		server:      httpServer,
		stopPlugins: plugins.stop,
		audio:       container.OpenAudioInput(plugins.endpoints),
	}
	current := c.running
	// Start has already returned the port, so a serve that ends on its own
	// leaves the caller with a port that has no listener. The error is written to
	// the stream the platform collects, and the port is reported as 0. Stop waits
	// for the serve to end, so nothing it reports comes after Stop.
	current.inFlight.Go(func() {
		err := httpServer.Serve(listener)
		if errors.Is(err, http.ErrServerClosed) {
			return
		}
		current.isDown.Store(true)
		res.ErrorHandler(err)
	})
	return c.running.port, nil
}

func setHomeFolders(dir string) error {
	for _, named := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME"} {
		if err := os.Setenv(named, dir); err != nil {
			return err
		}
	}
	return nil
}

// localListener is a listener on a loopback port, and the port.
type localListener struct {
	net.Listener
	port int
}

func listenLocal(ctx context.Context) (localListener, error) {
	var listenConfig net.ListenConfig
	listener, err := listenConfig.Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return localListener{}, err
	}
	addr, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		return localListener{}, errors.Join(fmt.Errorf("listening on %s, which is no TCP address", listener.Addr()), listener.Close())
	}
	return localListener{Listener: listener, port: addr.Port}, nil
}

// Stop closes the server and the vault behind it. Stopping what is not running
// does nothing.
func (c *Core) Stop() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.closeServer()
}

func openPluginHost(dir string, cfg container.Config, res *container.Resources) (mobilePlugins, error) {
	fileText, err := manifestjson.Read(bytes.NewReader(numencompute.Manifest))
	if err != nil {
		return mobilePlugins{}, fmt.Errorf("read the built-in file text handler: %w", err)
	}
	var followAccount func(context.Context)
	settingPlugins, err := readPhonePlugins()
	if err != nil {
		return mobilePlugins{}, err
	}
	management, supervision, err := container.OpenPluginRoles(res, container.PluginHostRequest{
		Target: mobileTarget, IndexPath: cfg.IndexPath, Report: res.ErrorHandler,
		OnAccount: func(follow func(context.Context)) { followAccount = follow },
		RegisterBuiltIn: func(registrar container.BuiltInRegistrar) error {
			return errors.Join(
				registrar.RegisterBuiltIn(account.Manifest, serveAccountPlugin, nil),
				registrar.RegisterBuiltIn(numensync.Manifest, serveSyncPlugin, nil),
				registrar.RegisterBuiltIn(agentsnumen.Manifest, serveAgentPlugin, nil),
				registrar.RegisterBuiltIn(vaulttools.Manifest, serveVaultToolsPlugin, nil),
				registrar.RegisterBuiltIn(numencompute.Manifest, serveComputePlugin, nil),
				registrar.RegisterBuiltIn(plexgraph.Manifest, nil, nil),
				registrar.RegisterBuiltIn(taxonomy.Manifest, taxonomyservice.ServeLinked, nil),
				registrar.RegisterBuiltIn(themespresets.Manifest, nil, themespresets.Files),
				(defaultOffRegistrar{inner: registrar}).RegisterBuiltIn(embeddings.Manifest, serveSearchPlugin, nil),
			)
		},
	})
	if err != nil {
		return mobilePlugins{}, err
	}
	execution, preferences, endpoints := container.CreatePluginHost(management, supervision)
	preferences.SetStorage(filepath.Join(dir, "plugin-cache"), filepath.Join(dir, "plugin-data"))
	execution, preferences, endpoints = container.PreparePluginHost(execution, preferences, endpoints, cfg.SafeMode)
	return mobilePlugins{
		execution:         execution,
		preferences:       preferences,
		endpoints:         endpoints,
		lifecycleServices: []string{syncapi.Service},
		fileTextPluginID:  fileText.ID,
		followAccount:     followAccount,
		settingPlugins:    settingPlugins,
		stopSettings:      container.OpenStopFollowingSettings(preferences, res).Execute,
	}, nil
}

func serveAccountPlugin(vars map[string]string) (http.Handler, error) {
	return server.NewLinkedHandler(vars, accountservice.NewApp().Mount)
}

func serveSyncPlugin(vars map[string]string) (http.Handler, error) {
	app := syncservice.NewApp()
	return server.NewLinkedHandlerWithOptions(vars, app.Mount, server.WithEventHandler(app.HandleEvent))
}

func serveAgentPlugin(vars map[string]string) (http.Handler, error) {
	return server.NewLinkedHandler(vars, agentsservice.Mount)
}

func serveVaultToolsPlugin(vars map[string]string) (http.Handler, error) {
	return server.NewLinkedHandler(vars, vaulttoolsservice.Mount)
}

func serveComputePlugin(vars map[string]string) (http.Handler, error) {
	app := computeservice.NewApp()
	return server.NewLinkedHandlerWithOptions(vars, app.Mount, server.WithEventHandler(app.HandleEvent))
}

func (c *Core) closeServer() error {
	if c.running == nil {
		return nil
	}
	current := c.running
	c.running = nil
	if current.streams != nil {
		current.streams.cancelAll()
	}
	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	err := shutdownServer(ctx, current.server)
	current.inFlight.Wait()
	current.stop()
	// The plugins take the changes still queued for them as they stop, and read them from the vault.
	if current.stopPlugins != nil {
		err = errors.Join(err, current.stopPlugins(context.Background()))
	}
	return errors.Join(err, current.opened.Close())
}

func shutdownServer(ctx context.Context, httpServer *http.Server) error {
	if err := httpServer.Shutdown(ctx); err != nil {
		return errors.Join(err, httpServer.Close())
	}
	return nil
}

type streamCanceler struct {
	mu      sync.Mutex
	closed  bool
	cancels map[*context.CancelFunc]struct{}
}

func (s *streamCanceler) add(cancel context.CancelFunc) func() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		cancel()
		return func() {}
	}
	key := &cancel
	if s.cancels == nil {
		s.cancels = make(map[*context.CancelFunc]struct{})
	}
	s.cancels[key] = struct{}{}
	s.mu.Unlock()
	return func() {
		s.mu.Lock()
		delete(s.cancels, key)
		s.mu.Unlock()
	}
}

func (s *streamCanceler) cancelAll() {
	s.mu.Lock()
	s.closed = true
	active := s.cancels
	s.cancels = nil
	s.mu.Unlock()
	for cancel := range active {
		(*cancel)()
	}
}

func withStreamCancel(streams *streamCanceler, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isStreamingRequest(r) {
			next.ServeHTTP(w, r)
			return
		}
		reqCtx, cancelReq := context.WithCancel(r.Context())
		remove := streams.add(cancelReq)
		defer func() {
			remove()
			cancelReq()
		}()
		next.ServeHTTP(w, r.WithContext(reqCtx))
	})
}

func isStreamingRequest(r *http.Request) bool {
	if mediaType, _, err := mime.ParseMediaType(r.Header.Get("Accept")); err == nil && mediaType == "text/event-stream" {
		return true
	}
	if isStream, found := isStreamingMethod(r.URL.Path); found {
		return isStream
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	return err == nil && strings.HasPrefix(mediaType, "application/connect+")
}

func isStreamingMethod(urlPath string) (isStream, found bool) {
	service, method, hasMethod := strings.Cut(strings.TrimPrefix(urlPath, "/"), "/")
	// gomutants:disable-next-line BRANCH_IF,EXPRESSION_REMOVE,INVERT_LOGICAL reason="each path this guard turns away gives a name with an empty part or a slash, which the registry never finds, so the lookup below answers false, false the same"
	if !hasMethod || service == "" || method == "" || strings.Contains(method, "/") {
		return false, false
	}
	desc, err := protoregistry.GlobalFiles.FindDescriptorByName(protoreflect.FullName(service + "." + method))
	// gomutants:disable-next-line BRANCH_IF reason="a name the registry does not find comes with a nil descriptor, which the method check below turns away with false, false the same"
	if err != nil {
		// gomutants:disable-next-line RETURN_TRUE reason="found is false on this line, so the caller ignores the first value and goes on to the content type"
		return false, false
	}
	m, ok := desc.(protoreflect.MethodDescriptor)
	if !ok {
		// gomutants:disable-next-line RETURN_TRUE reason="found is false on this line, so the caller ignores the first value and goes on to the content type"
		return false, false
	}
	return m.IsStreamingServer() || m.IsStreamingClient(), true
}

func collectLifecycles(services []string, handler http.Handler, token string) []lifecycleCall {
	// gomutants:disable-next-line BRANCH_IF,INTEGER_DECREMENT reason="without the early return an empty list gives an empty slice, which the suspend and resume loops range over the same as nil"
	if len(services) == 0 {
		return nil
	}
	calls := make([]lifecycleCall, 0, len(services))
	for _, service := range services {
		calls = append(calls, lifecycleCall{handler: handler, service: service, token: token})
	}
	return calls
}

// SyncService returns the RPC service name of the Numen Sync plugin, so the frontend carries no plugin id.
func (c *Core) SyncService() string {
	return syncapi.Service
}

// AccountService returns the RPC service name of the Numen Account plugin, so the frontend carries no plugin id.
func (c *Core) AccountService() string {
	return accountapi.Service
}

// Token returns the secret every request to the server must carry as a bearer credential, or the
// empty string when none is running. It is new on every start.
func (c *Core) Token() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.running == nil || c.running.isDown.Load() {
		return ""
	}
	return c.running.token
}

// Port returns the listening port of the server, or zero when none is running.
func (c *Core) Port() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.running == nil || c.running.isDown.Load() {
		return 0
	}
	return c.running.port
}

// phoneHistorySize is the bytes the contents of the history of the vaults take at most on a phone.
const phoneHistorySize = 100 << 20

func makeConfig(dir string) container.Config {
	return container.Config{
		Paths:       container.Paths{IndexPath: filepath.Join(dir, "index.db"), RegistryPath: filepath.Join(dir, "vaults.json"), ThemesPath: filepath.Join(dir, "themes")},
		Absent:      true,
		HistorySize: phoneHistorySize,
	}
}

func makeResources(out io.Writer) *container.Resources {
	res := container.NewResources()
	res.ErrorHandler = func(err error) {
		// gomutants:disable-next-line BRANCH_IF,CONDITIONALS_NEGATION reason="the branch returns where the function ends, so skipping it or inverting its condition ends the function at the same point"
		if _, writeErr := fmt.Fprintln(out, "numen:", err); writeErr != nil {
			return
		}
	}
	return res
}

func registerFirstVault(cfg container.Config, res *container.Resources, dir string) error {
	root := filepath.Join(dir, "vault")
	for _, folder := range []string{root, filepath.Join(dir, vaultsFolder)} {
		if err := os.MkdirAll(folder, 0o755); err != nil {
			return err
		}
	}
	_, err := registerVault(cfg, res, root)
	return err
}

func registerVault(cfg container.Config, res *container.Resources, root string) (string, error) {
	ensure, err := cfg.OpenEnsureRegistered(res)
	if err != nil {
		return "", err
	}
	registered, err := ensure.Execute(root, "numen", true)
	if err != nil {
		return "", err
	}
	return registered.Path, nil
}

// Page is the origin from which the platform serves this application's page:
// `androidScheme` in capacitor.config.ts, with no port. The core serves on the
// loopback interface, so requests from the page are cross-origin.
const Page = "http://localhost"

// startPluginHeader is the header of a call of a plugin service that must not start the plugin. The page reads the
// status of Numen Sync with it.
const startPluginHeader = "Numen-Start-Plugin"

// readHeaderTimeout is how long a client of the local service may take to send its request headers.
const readHeaderTimeout = 10 * time.Second

// shutdownTimeout is how long closeServer waits for open HTTP requests to finish.
const shutdownTimeout = 5 * time.Second

func (c *Core) getPageOrigin() string {
	if c.platform.PageOrigin == "" {
		return Page
	}
	return c.platform.PageOrigin
}

func allowOrigin(origin string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		head := w.Header()
		head.Set("Access-Control-Allow-Origin", origin)
		head.Set("Access-Control-Allow-Methods", "POST, GET, OPTIONS")
		head.Set("Access-Control-Allow-Headers", strings.Join([]string{
			"Authorization", "Content-Type", "Connect-Protocol-Version", "Connect-Timeout-Ms",
			"Connect-Accept-Encoding", "Connect-Content-Encoding", "X-User-Agent", startPluginHeader,
		}, ", "))
		head.Set("Access-Control-Expose-Headers", strings.Join([]string{
			"Connect-Content-Encoding", "Connect-Accept-Encoding",
			"Grpc-Status", "Grpc-Message", "Grpc-Status-Details-Bin",
		}, ", "))
		head.Set("Access-Control-Max-Age", "86400")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func readPhonePlugins() (phonePlugins, error) {
	syncID, syncErr := readPluginID(numensync.Manifest)
	agentID, agentErr := readPluginID(agentsnumen.Manifest)
	plexID, plexErr := readPluginID(plexgraph.Manifest)
	searchID, searchErr := readPluginID(embeddings.Manifest)
	return phonePlugins{sync: syncID, agent: agentID, plex: plexID, search: searchID}, errors.Join(syncErr, agentErr, plexErr, searchErr)
}

// acceptTimeout is how long Start waits for its own port to take a connection.
const acceptTimeout = time.Second

func isAccepting(port int) bool {
	ctx, cancel := context.WithTimeout(context.Background(), acceptTimeout)
	defer cancel()
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return false
	}
	return conn.Close() == nil
}
