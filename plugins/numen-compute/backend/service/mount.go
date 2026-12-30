// Package service is the backend of Numen Compute: the composition root, the provider of its connection type, its
// handler of the shared command app:file.createText, its agent tools transcript_create, web_search and web_fetch, its
// service md.numen.compute, and the transcription of the recordings the file change feed names on each onFilesChanged
// event.
package service

import (
	"context"
	"net/http"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/audio"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/command"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/api"
	accountadapter "github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/adapter/account"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/adapter/clock"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/adapter/compute"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/adapter/feedruns"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/adapter/hostaudio"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/adapter/hostfiles"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/adapter/offerfile"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/adapter/pendingjson"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/adapter/permissionfile"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/adapter/signinserver"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/adapter/stderr"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/adapter/transcriptjson"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/agentoffer"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/chat"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/dictate"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/embed"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/feed"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/hostsettings"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/limitnotice"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/permission"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/signin"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/transcribe"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/usage"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/websearch"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/wire/permissionwire"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/wire/usagewire"
)

const (
	// requestTimeout bounds one call of a server that sends and answers little.
	requestTimeout = time.Minute
	// identityReadInterval is how often the identity of this device is read for a change that decides the offer of the
	// tools of Compute to the agent; the host sends no event for it.
	identityReadInterval = time.Minute
)

// App is the backend of the plugin: Mount registers its services, and HandleEvent transcribes the recordings the
// file change feed names on each onFilesChanged event while hostsettings.Store.IsTranscriptionAutomatic.
type App struct {
	auto                 *feed.Automatic
	isPermissionRequired bool
}

// NewApp returns the backend before Mount.
func NewApp() *App { return &App{auto: nil, isPermissionRequired: false} }

// NewAppWithPermission returns the backend, before Mount, of an app that asks the person first: no content goes to the
// Compute server until SetPermission of the service of the plugin allows it.
func NewAppWithPermission() *App { return &App{auto: nil, isPermissionRequired: true} }

// HandleEvent transcribes the recordings the feed of the vault an onFilesChanged event names.
func (a *App) HandleEvent(ctx context.Context, event string) error {
	if a.auto == nil {
		return nil
	}
	return a.auto.HandleEvent(ctx, event)
}

// Mount serves the provider of the connection type, the handler of app:file.createText, the agent tools and the service
// of the plugin on s. The plugin signs in with the identity the host keeps, at the sign-in server of the settings, and
// calls the Compute server of the settings. The transcriptions end with s.
func (a *App) Mount(s *server.Server) error {
	endpoint, err := s.GetHostEndpoint()
	if err != nil {
		return err
	}
	settings := &hostsettings.Store{}
	gate := permission.NewOpen()
	if a.isPermissionRequired {
		gate = permission.New(permissionfile.New(s.GetDataDir))
	}
	built := build(machine{
		identity:   accountadapter.New(account.NewClient(endpoint)),
		audio:      hostaudio.New(audio.NewClient(endpoint)),
		clock:      clock.System{},
		health:     health.NewClient(endpoint),
		offers:     offerfile.New(s.GetDataDir),
		tools:      tools.NewHostClient(endpoint),
		report:     stderr.ReportError,
		logFailure: stderr.ReportError,
		gate:       gate,
	}, settings, newHTTPClient(), newStreamHTTPClient(), newStreamHTTPClient())
	transcriber, auto := buildTranscription(built, settings.GetLanguage, openHost(endpoint))
	a.auto = auto
	lifetime := context.Background()
	watch, stopWatch := context.WithCancel(lifetime)
	identityTicks := time.NewTicker(identityReadInterval)
	s.AddCloser(func() error {
		stopWatch()
		built.offer.WaitWatchEnd()
		identityTicks.Stop()
		return nil
	})
	s.SetUpdateConfig(func(values map[string]string) {
		settings.Apply(values)
		auto.Update(lifetime, settings.IsTranscriptionAutomatic())
		built.offer.StartWatch(watch, identityTicks.C)
	})
	commands, err := newCommands(transcriber)
	// gomutants:disable-next-line BRANCH_IF reason="a fresh registry adds its one command without a duplicate, so newCommands never fails and the branch never runs"
	if err != nil {
		// gomutants:disable-next-line RETURN_ERROR_NIL reason="a fresh registry adds its one command without a duplicate, so newCommands never fails and this return never runs"
		return err
	}
	agentTools, err := newTools(transcriber, settings, built.offer, built.web)
	// gomutants:disable-next-line BRANCH_IF reason="the tool spec is constant and valid, so newTools never fails and the branch never runs"
	if err != nil {
		// gomutants:disable-next-line RETURN_ERROR_NIL reason="the tool spec is constant and valid, so newTools never fails and this return never runs"
		return err
	}
	service := s.NewAPI(api.Service)
	if a.isPermissionRequired {
		permissionwire.New(gate, stderr.ReportError).Mount(service)
	}
	// gomutants:disable-next-line BRANCH_IF reason="the names of the service and of its methods are constant and valid, so the mount never fails and the branch never runs"
	if err := built.usage.Mount(service); err != nil {
		// gomutants:disable-next-line RETURN_ERROR_NIL reason="the names of the service and of its methods are constant and valid, so the mount never fails and this return never runs"
		return err
	}
	connection.Mount(s, built.provider.roles())
	command.Mount(s, commands)
	agentTools.Mount(s)
	s.AddCloser(func() error {
		auto.Close()
		transcriber.Close()
		return nil
	})
	return nil
}

func newHTTPClient() *http.Client {
	return &http.Client{
		Timeout: requestTimeout,
		// A session sent to an https address never goes on to another address in clear text.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func newStreamHTTPClient() *http.Client {
	// No timeout: a chat streams for as long as the model writes, and the chat bounds how long the server stays silent;
	// a dictation streams for as long as the session is written, and a recording of hours takes hours to send.
	return &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// machine is the adapters of the host and of this machine.
type machine struct {
	identity   ports.Identity
	audio      ports.AudioSource
	clock      ports.Clock
	health     ports.Health
	offers     agentoffer.Store
	tools      agentoffer.Tools
	report     limitnotice.ReportFault
	logFailure func(what string, err error)
	gate       *permission.Gate
}

// services is what build makes: the provider of the connection type, the sessions of this device, the transcription
// service of the Compute server, the offer of its tools to the agent, the service of the plugin and the search of the
// web.
type services struct {
	provider       *provider
	personSessions ports.AccessSessions
	sessions       ports.AccessSessions
	speech         ports.SpeechServer
	offer          *agentoffer.Offer
	usage          *usagewire.Usage
	web            *websearch.Web
}

func build(machine machine, settings *hostsettings.Store, httpClient, streamClient, fileClient *http.Client) services {
	signInDeps := signin.Deps{
		Identity: machine.identity,
		Server:   signinserver.New(settings.GetSignInServer, httpClient, machine.clock.Now),
		Clock:    machine.clock,
		Servers:  settings,
	}
	signIn := signin.New(signInDeps)
	// A live session of signIn means the person used Compute: it offers the tools of Compute to the agent and has the
	// server asked for its models. A look at the usage is no such use, so it keeps a session of its own.
	usageSignIn := signin.New(signInDeps)
	offer := agentoffer.New(agentoffer.Deps{
		Sessions: signIn, Identity: machine.identity, Store: machine.offers, Tools: machine.tools, Report: agentoffer.ReportFault(machine.report),
	})
	sessions := recordedSessions{sessions: signIn, offer: offer, gate: machine.gate, isForPerson: false}
	personSessions := recordedSessions{sessions: signIn, offer: offer, gate: machine.gate, isForPerson: true}
	requests := compute.New(compute.Guard(httpClient, machine.gate))
	embeddings := embed.New(embed.Deps{Sessions: sessions, Server: requests, Clock: machine.clock})
	streams := compute.New(compute.Guard(streamClient, machine.gate))
	chats := chat.New(chat.Deps{Sessions: personSessions, Live: sessions, Server: streams, IsChosen: offer.IsAvailable})
	limits := limitnotice.New(machine.health, machine.report)
	allowance := usage.New(usage.Deps{Sessions: usageSignIn, Server: requests})
	recognition := dictate.New(dictate.Deps{Sessions: personSessions, Audio: machine.audio, Listener: streams, Usage: allowance, Limits: limits, GetLanguage: settings.GetLanguage})
	return services{
		provider: &provider{embed: embeddings, chat: chats, dictate: recognition, limits: limits, server: settings.GetServer, logFailure: machine.logFailure},
		sessions: sessions, personSessions: personSessions,
		speech: limitnotice.NewSpeechServer(compute.New(compute.Guard(fileClient, machine.gate)), limits),
		offer:  offer,
		usage:  usagewire.New(allowance, machine.logFailure),
		web:    websearch.New(websearch.Deps{Sessions: personSessions, Server: limitnotice.NewWebServer(requests, limits)}),
	}
}

// hostClients are the clients of the host the transcriptions work through.
type hostClients struct {
	files    transcribe.Files
	getFeed  func(domain.VaultID) host.FileChangeLister
	getStore func(domain.VaultID) transcribe.Folder
	getTexts func(domain.VaultID) host.TextVersions
	tasks    transcribe.Tasks
	report   func(what string, err error)
}

func openHost(endpoint hostcall.Endpoint) hostClients {
	client := host.NewHost(endpoint)
	store := host.NewStoreClient(endpoint)
	texts := host.NewTextClient(endpoint)
	return hostClients{
		files:    hostfiles.NewFromHost(client),
		getFeed:  func(id domain.VaultID) host.FileChangeLister { return client.Files.With(id) },
		getStore: func(id domain.VaultID) transcribe.Folder { return store.With(id) },
		getTexts: func(id domain.VaultID) host.TextVersions { return texts.With(id) },
		tasks:    host.NewQueueClient(endpoint),
		report:   stderr.ReportError,
	}
}

func buildTranscription(built services, getLanguage func() string, clients hostClients) (*transcribe.Transcriber, *feed.Automatic) {
	var auto *feed.Automatic
	transcriber := transcribe.New(transcribe.Deps{
		Host: transcribe.Host{
			Files: clients.files,
			GetVault: func(id domain.VaultID) transcribe.Vault {
				return transcribe.Vault{Texts: clients.getTexts(id), Folder: clients.getStore(id), Format: transcriptjson.Codec{}}
			},
			Tasks:        clients.tasks,
			NotifyRunEnd: func(ctx context.Context, vault domain.VaultID, path string) { auto.HandleRunEnd(ctx, vault, path) },
		},
		GetSessions: func(isUserStarted bool) ports.AccessSessions {
			if isUserStarted {
				return built.personSessions
			}
			return built.sessions
		},
		Server:      built.speech,
		GetLanguage: getLanguage,
		Report:      clients.report,
	})
	feeds := func(id domain.VaultID) feed.Vault {
		return feed.Vault{Feed: clients.getFeed(id), Store: clients.getStore(id), Pending: pendingjson.Codec{}}
	}
	follower := feed.New(feeds, feedruns.New(transcriber), clients.report)
	auto = feed.NewAutomatic(follower, transcriber.GetShownVaultID, clients.report)
	return transcriber, auto
}
