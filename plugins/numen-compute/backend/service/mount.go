// Package service is the backend of Numen Compute: the composition root, the provider of its connection type, its
// handler of the shared command app:file.createText, its agent tool transcript_create, and the transcription of the
// recordings the file change feed names on each onFilesChanged event.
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
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/dictation"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/transcript"
	accountadapter "github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/adapter/account"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/adapter/clock"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/adapter/compute"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/adapter/hostaudio"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/adapter/hostfiles"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/adapter/offerfile"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/adapter/pendingjson"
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
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/signin"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/transcribe"
)

const (
	// requestTimeout bounds one call of a server that sends and answers little.
	requestTimeout = time.Minute
	// identityReadInterval is how often the identity of this device is read for a change that decides the offer of
	// transcription to the agent; the host sends no event for it.
	identityReadInterval = time.Minute
)

// App is the backend of the plugin: Mount registers its services, and HandleEvent transcribes the recordings the
// file change feed names on each onFilesChanged event while Transcribe automatically is on.
type App struct {
	auto *feed.Automatic
}

// NewApp returns the backend before Mount.
func NewApp() *App { return &App{auto: nil} }

// HandleEvent transcribes the recordings the feed of the vault an onFilesChanged event names.
func (a *App) HandleEvent(ctx context.Context, event string) error {
	if a.auto == nil {
		return nil
	}
	return a.auto.HandleEvent(ctx, event)
}

// Mount serves the provider of the connection type, the handler of app:file.createText and the agent tools on s. The
// plugin signs in with the identity the host keeps, at the sign-in server of the settings, and calls the Compute
// server of the settings. The transcriptions end with s.
func (a *App) Mount(s *server.Server) error {
	endpoint, err := s.GetHostEndpoint()
	if err != nil {
		return err
	}
	settings := &hostsettings.Store{}
	built := build(machine{
		identity:   accountadapter.New(account.NewClient(endpoint)),
		audio:      hostaudio.New(audio.NewClient(endpoint)),
		clock:      clock.System{},
		health:     health.NewClient(endpoint),
		offers:     offerfile.New(s.GetDataDir),
		tools:      tools.NewHostClient(endpoint),
		report:     stderr.ReportError,
		logFailure: stderr.ReportError,
		location:   time.Local,
	}, settings, newHTTPClient(), newStreamHTTPClient(), newFileHTTPClient())
	transcriber, auto := buildTranscription(built.sessions, built.speech, openHost(endpoint))
	a.auto = auto
	lifetime := context.Background()
	watch, stopWatch := context.WithCancel(lifetime)
	identityTicks := time.NewTicker(identityReadInterval)
	s.AddCloser(func() error {
		stopWatch()
		identityTicks.Stop()
		return nil
	})
	s.SetUpdateConfig(func(values map[string]string) {
		settings.Apply(values)
		auto.UpdateSettings(lifetime, values)
		if settings.IsTranscriptionOffered() {
			built.offer.StartWatch(watch, identityTicks.C)
		}
	})
	commands, err := newCommands(transcriber)
	// gomutants:disable-next-line BRANCH_IF reason="a fresh registry adds its one command without a duplicate, so newCommands never fails and the branch never runs"
	if err != nil {
		// gomutants:disable-next-line RETURN_ERROR_NIL reason="a fresh registry adds its one command without a duplicate, so newCommands never fails and this return never runs"
		return err
	}
	agentTools, err := newTools(transcriber, settings, built.offer)
	// gomutants:disable-next-line BRANCH_IF reason="the tool spec is constant and valid, so newTools never fails and the branch never runs"
	if err != nil {
		// gomutants:disable-next-line RETURN_ERROR_NIL reason="the tool spec is constant and valid, so newTools never fails and this return never runs"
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
	// a dictation streams for as long as the session is written.
	return &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func newFileHTTPClient() *http.Client {
	// No timeout: a recording of hours is sent and heard for as long as that takes; Close of the plugin ends it.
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
	location   *time.Location
}

// services is what build makes: the provider of the connection type, the sessions of this device, the transcription
// service of the Compute server and the offer of its transcription to the agent.
type services struct {
	provider *provider
	sessions ports.AccessSessions
	speech   ports.SpeechServer
	offer    *agentoffer.Offer
}

func build(machine machine, settings *hostsettings.Store, httpClient, streamClient, fileClient *http.Client) services {
	signIn := signin.New(signin.Deps{
		Identity: machine.identity,
		Server:   signinserver.New(settings.GetSignInServer, httpClient, machine.clock.Now),
		Clock:    machine.clock,
		Servers:  settings,
	})
	offer := agentoffer.New(agentoffer.Deps{
		Sessions: signIn, Identity: machine.identity, Store: machine.offers, Tools: machine.tools, Report: agentoffer.ReportFault(machine.report),
	})
	sessions := recordedSessions{sessions: signIn, offer: offer}
	embeddings := embed.New(embed.Deps{Sessions: sessions, Server: compute.New(httpClient), Clock: machine.clock})
	streams := compute.New(streamClient)
	chats := chat.New(chat.Deps{Sessions: sessions, Live: sessions, Server: streams, IsChosen: offer.IsAvailable})
	limits := limitnotice.New(machine.health, machine.report, machine.location)
	recognition := dictate.New(dictate.Deps{Sessions: sessions, Audio: machine.audio, Listener: limitedListener{server: streams, limits: limits}})
	return services{
		provider: &provider{embed: embeddings, chat: chats, dictate: recognition, limits: limits, server: settings.GetServer, logFailure: machine.logFailure},
		sessions: sessions,
		speech:   limitedSpeech{server: compute.New(fileClient), limits: limits},
		offer:    offer,
	}
}

// limitedSpeech is the transcription service of the Compute server that keeps the health item of the limit.
type limitedSpeech struct {
	server ports.SpeechServer
	limits *limitnotice.Notice
}

// TranscribeRecording sends the recording and reports or clears the limit by the answer.
func (s limitedSpeech) TranscribeRecording(ctx context.Context, address, token string, recording transcript.Recording) ([]transcript.Cue, error) {
	cues, err := s.server.TranscribeRecording(ctx, address, token, recording)
	s.limits.Update(ctx, err)
	return cues, err
}

// limitedListener is the speech recognition of the Compute server that keeps the health item of the limit.
type limitedListener struct {
	server ports.Listener
	limits *limitnotice.Notice
}

// OpenListen opens the recognition and reports or clears the limit by the answer.
func (l limitedListener) OpenListen(ctx context.Context, address, token string, stream dictation.Stream) (ports.ListenStream, error) {
	listening, err := l.server.OpenListen(ctx, address, token, stream)
	l.limits.Update(ctx, err)
	return listening, err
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

func buildTranscription(sessions ports.AccessSessions, speech ports.SpeechServer, clients hostClients) (*transcribe.Transcriber, *feed.Automatic) {
	transcriber := transcribe.New(transcribe.Deps{
		Host: transcribe.Host{
			Files:     clients.files,
			GetFolder: clients.getStore,
			GetTexts:  clients.getTexts,
			Tasks:     clients.tasks,
			Format:    transcriptjson.Codec{},
		},
		Sessions: sessions,
		Server:   speech,
		Report:   clients.report,
	})
	feeds := func(id domain.VaultID) feed.Vault {
		return feed.Vault{Feed: clients.getFeed(id), Store: clients.getStore(id), Pending: pendingjson.Codec{}}
	}
	follower := feed.New(feeds, transcriptionRuns{transcriber: transcriber}, clients.report)
	return transcriber, feed.NewAutomatic(follower, transcriber.GetShownVaultID, clients.report)
}
