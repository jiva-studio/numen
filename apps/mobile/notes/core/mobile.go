// Package core exposes the core to the mobile platform.
//
// One call starts a server on the loopback interface and returns its listening
// port. Every request to it must carry the token that Token returns as a bearer
// credential. The requests follow the schema in libs/shared/protocol, the same
// schema the desktop window uses.
package core

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"mime"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jiva-studio/numen/apps/mobile/notes/internal/corecalls"
	"github.com/jiva-studio/numen/apps/mobile/notes/internal/loopback"
	"github.com/jiva-studio/numen/apps/mobile/notes/internal/platform"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/audioinput"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/identityfile"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor"
	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	chathistory "github.com/jiva-studio/numen/plugins/agents-chat-history"
	chatapi "github.com/jiva-studio/numen/plugins/agents-chat-history/backend/api"
	chatservice "github.com/jiva-studio/numen/plugins/agents-chat-history/backend/service"
	agentsnumen "github.com/jiva-studio/numen/plugins/agents-numen"
	agentsservice "github.com/jiva-studio/numen/plugins/agents-numen/backend/service"
	vaulttools "github.com/jiva-studio/numen/plugins/agents-tools-vault"
	vaulttoolsservice "github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/service"
	"github.com/jiva-studio/numen/plugins/editor-callouts"
	"github.com/jiva-studio/numen/plugins/editor-embeds"
	"github.com/jiva-studio/numen/plugins/editor-images"
	"github.com/jiva-studio/numen/plugins/editor-math"
	"github.com/jiva-studio/numen/plugins/editor-mermaid"
	"github.com/jiva-studio/numen/plugins/editor-tables"
	embeddings "github.com/jiva-studio/numen/plugins/engines-embeddings"
	enginesspeech "github.com/jiva-studio/numen/plugins/engines-speech"
	speechservice "github.com/jiva-studio/numen/plugins/engines-speech/backend/service"
	"github.com/jiva-studio/numen/plugins/notes"
	account "github.com/jiva-studio/numen/plugins/numen-account"
	accountapi "github.com/jiva-studio/numen/plugins/numen-account/backend/api"
	accountservice "github.com/jiva-studio/numen/plugins/numen-account/backend/service"
	numencompute "github.com/jiva-studio/numen/plugins/numen-compute"
	computeapi "github.com/jiva-studio/numen/plugins/numen-compute/backend/api"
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
	ports       *loopback.Ports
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
// serve ended, or one of whose ports no longer takes a connection, is closed and
// opened again on a new port: the phone may take the socket of an application that was
// away from the screen a long time.
//
// dir is the folder the platform provides for application data. The vault, the
// index and the settings are stored under it.
func (c *Core) Start(dir string) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.running != nil && c.running.isAccepting() {
		return c.running.ports.Page(), nil
	}
	if err := c.closeServer(); err != nil {
		return 0, err
	}
	return c.openAndServe(dir)
}

func (c *Core) openAndServe(dir string) (int, error) {
	allowed, err := corecalls.ReadAllowed()
	if err != nil {
		return 0, err
	}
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
	// The first vault of the phone, the folder "vault", is put on the list at the first start and is then the vault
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

	plugins, err := openPluginHost(dir, c.platform.Build, cfg, res)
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

	listener, err := loopback.Listen(ctx)
	if err != nil {
		stop()
		return 0, errors.Join(err, plugins.stop(context.Background()), opened.Close())
	}

	return c.startLocalServer(listener, stop, opened, plugins, res, windowAccess{calls: allowed, vaultsDir: filepath.Join(dir, vaultsFolder)})
}

func (c *Core) startLocalServer(
	listener loopback.Listener,
	stop context.CancelFunc,
	opened *editor.Installation,
	plugins mobilePlugins,
	res *container.Resources,
	access windowAccess,
) (int, error) {
	// The socket is reachable by every process on the phone, so only the services the window calls are served, and of
	// the core only the calls corecalls allows.
	services := slices.AppendSeq([]string{editor.AllPluginServices}, maps.Keys(access.calls))
	handler, token := opened.NewLocalHandler(http.NotFoundHandler(), services...)
	streams := &streamCanceler{}
	// A vault is added, or made from a synced vault, only as a folder directly in access.vaultsDir, and the folder of a vault
	// that is added is made first: the phone has no folder picker.
	// The preflight of the browser carries no credentials, so the origin policy stands outside the
	// token check.
	limited := limitSettingsCalls(newPhoneSettingKeys(plugins.settingPlugins), token, limitVaultCalls(access.vaultsDir, token, handler))
	limited = limitFileTextCalls(token, limited)
	limited = limitPluginDataCalls(token, limited)
	limited = refuseUnlistedCalls(access.calls, listPluginServices(), limited)
	var current *runningCore
	ports := loopback.NewPorts(listener.Port)
	limited = serveStreamPorts(ports, func(added net.Listener) { current.serve(added, res.ErrorHandler) }, token, limited)
	httpServer := &http.Server{
		ReadHeaderTimeout: readHeaderTimeout,
		Handler:           allowOrigin(c.platform.GetPageOrigin(Page), withStreamCancel(streams, limited)),
	}
	current = &runningCore{
		lifecycles:  collectLifecycles(plugins.lifecycleServices, handler, token),
		ports:       ports,
		token:       token,
		streams:     streams,
		stop:        stop,
		opened:      opened,
		server:      httpServer,
		stopPlugins: plugins.stop,
		audio:       container.OpenAudioInput(plugins.endpoints),
	}
	c.running = current
	current.serve(listener, res.ErrorHandler)
	return c.running.ports.Page(), nil
}

func setHomeFolders(dir string) error {
	for _, named := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME"} {
		if err := os.Setenv(named, dir); err != nil {
			return err
		}
	}
	return nil
}

// Stop closes the server and the vault behind it. Stopping what is not running
// does nothing.
func (c *Core) Stop() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.closeServer()
}

func openPluginHost(dir, build string, cfg container.Config, res *container.Resources) (mobilePlugins, error) {
	speechID, err := readPluginID(enginesspeech.Manifest)
	if err != nil {
		return mobilePlugins{}, fmt.Errorf("read the default speech recognition: %w", err)
	}
	container.SetSettingDefaults(res, map[string]string{speechProviderKey: speechID})
	var followAccount func(context.Context)
	settingPlugins, err := readPhonePlugins()
	if err != nil {
		return mobilePlugins{}, err
	}
	management, supervision, err := container.OpenPluginRoles(res, container.PluginHostRequest{
		Target: mobileTarget, IndexPath: cfg.IndexPath, Report: res.ErrorHandler, Build: build, Libraries: getShippedLibraries(runtime.GOOS),
		OnAccount: func(follow func(context.Context)) { followAccount = follow },
		RegisterBuiltIn: func(registrar container.BuiltInRegistrar) error {
			return errors.Join(
				registrar.RegisterBuiltIn(account.Manifest, serveAccountPlugin, account.Files),
				registrar.RegisterBuiltIn(numensync.Manifest, serveSyncPlugin, numensync.Files),
				registrar.RegisterBuiltIn(chathistory.Manifest, serveChatHistoryPlugin, chathistory.Files),
				registrar.RegisterBuiltIn(agentsnumen.Manifest, serveAgentPlugin, agentsnumen.Files),
				registrar.RegisterBuiltIn(vaulttools.Manifest, serveVaultToolsPlugin, vaulttools.Files),
				registrar.RegisterBuiltIn(numencompute.Manifest, serveComputePlugin, numencompute.Files),
				registrar.RegisterBuiltIn(enginesspeech.Manifest, serveSpeechPlugin, enginesspeech.Files),
				registrar.RegisterBuiltIn(plexgraph.Manifest, nil, plexgraph.Files),
				registrar.RegisterBuiltIn(notes.Manifest, nil, notes.Files),
				registrar.RegisterBuiltIn(editortables.Manifest, nil, editortables.Files),
				registrar.RegisterBuiltIn(editorimages.Manifest, nil, editorimages.Files),
				registrar.RegisterBuiltIn(editormermaid.Manifest, nil, editormermaid.Files),
				registrar.RegisterBuiltIn(editormath.Manifest, nil, editormath.Files),
				registrar.RegisterBuiltIn(editorcallouts.Manifest, nil, editorcallouts.Files),
				registrar.RegisterBuiltIn(editorembeds.Manifest, nil, editorembeds.Files),
				registrar.RegisterBuiltIn(taxonomy.Manifest, taxonomyservice.ServeLinked, taxonomy.Files),
				registrar.RegisterBuiltIn(themespresets.Manifest, nil, themespresets.Files),
				(defaultOffRegistrar{inner: registrar}).RegisterBuiltIn(embeddings.Manifest, serveSearchPlugin, embeddings.Files),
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

func serveChatHistoryPlugin(vars map[string]string) (http.Handler, error) {
	app := &chatservice.App{}
	return server.NewLinkedHandlerWithOptions(vars, app.Mount, server.WithEventHandler(app.HandleEvent))
}

func serveAgentPlugin(vars map[string]string) (http.Handler, error) {
	return server.NewLinkedHandler(vars, agentsservice.Mount)
}

func serveVaultToolsPlugin(vars map[string]string) (http.Handler, error) {
	return server.NewLinkedHandler(vars, vaulttoolsservice.Mount)
}

func serveComputePlugin(vars map[string]string) (http.Handler, error) {
	app := computeservice.NewAppWithPermission()
	return server.NewLinkedHandlerWithOptions(vars, app.Mount, server.WithEventHandler(app.HandleEvent))
}

func serveSpeechPlugin(vars map[string]string) (http.Handler, error) {
	app := speechservice.NewApp()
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
	if current.ports != nil {
		current.ports.Close()
	}
	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	err := shutdownServer(ctx, current.server)
	current.inFlight.Wait()
	current.stop()
	err = errors.Join(err, current.leave(context.Background()))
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

// GetServiceName returns the service of a built-in plugin by its name on the phone.
// An unknown name gives "".
func (c *Core) GetServiceName(plugin string) string {
	return map[string]string{
		"sync":        syncapi.Service,
		"account":     accountapi.Service,
		"compute":     computeapi.Service,
		"chatHistory": chatapi.Service,
	}[plugin]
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
	return c.running.ports.Page()
}

// speechProviderKey is the setting of the application that names the plugin that recognizes speech.
const speechProviderKey = "speech.provider"

// phoneHistorySize is the bytes the contents of the history of the vaults take at most on a phone.
const phoneHistorySize = 100 << 20

func makeConfig(dir string) container.Config {
	return container.Config{
		Paths:       container.Paths{IndexPath: filepath.Join(dir, "index.db"), RegistryPath: filepath.Join(dir, "vaults.json"), ThemesPath: filepath.Join(dir, "themes")},
		Absent:      true,
		HasNoTrash:  true,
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
	if err := os.MkdirAll(filepath.Join(dir, vaultsFolder), 0o755); err != nil {
		return err
	}
	// A list that is there names every vault of the phone: a first vault the person deleted does not return.
	if _, err := os.Stat(cfg.RegistryPath); err == nil {
		return nil
	}
	root := filepath.Join(dir, "vault")
	if err := os.MkdirAll(root, 0o755); err != nil {
		return err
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

// startPluginHeader is the header of a call of a plugin service that must not start the plugin. The page reads the
// status of Numen Sync with it.
const startPluginHeader = "Numen-Start-Plugin"

// readHeaderTimeout is how long a client of the local service may take to send its request headers.
const readHeaderTimeout = 10 * time.Second

// shutdownTimeout is how long closeServer waits for open HTTP requests to finish.
const shutdownTimeout = 5 * time.Second

func allowOrigin(origin string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		head := w.Header()
		head.Set("Access-Control-Allow-Origin", origin)
		head.Set("Access-Control-Allow-Methods", "POST, GET, OPTIONS")
		head.Set("Access-Control-Allow-Headers", strings.Join([]string{
			"Authorization", "Content-Type", "Connect-Protocol-Version", "Connect-Timeout-Ms",
			"Connect-Accept-Encoding", "Connect-Content-Encoding", "X-User-Agent", startPluginHeader,
			"Numen-Vault",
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
	historyID, historyErr := readPluginID(chathistory.Manifest)
	plugins := phonePlugins{sync: syncID, agent: agentID, plex: plexID, search: searchID, history: historyID}
	for _, manifest := range [][]byte{
		editortables.Manifest, editorimages.Manifest, editormermaid.Manifest,
		editormath.Manifest, editorcallouts.Manifest, editorembeds.Manifest,
	} {
		id, err := readPluginID(manifest)
		if err != nil {
			return phonePlugins{}, err
		}
		plugins.editors = append(plugins.editors, id)
	}
	return plugins, errors.Join(syncErr, agentErr, plexErr, searchErr, historyErr)
}
