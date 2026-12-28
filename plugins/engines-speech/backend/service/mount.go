// Package service is the backend of the plugin: the composition root, the provider of its connection type, its handler
// of the shared command app:file.createText, its agent tool transcript_create, and the transcriptions it starts on
// each onFilesChanged event.
package service

import (
	"context"
	"errors"
	"os"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/audio"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/command"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/internal/adapter/audio/hostaudio"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/internal/adapter/audio/recordingsound"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/internal/adapter/hostfiles"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/internal/adapter/hosttasks"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/internal/adapter/pendingjson"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/internal/adapter/stderr"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/internal/adapter/tinyasr"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/internal/adapter/transcriptjson"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/ports"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/usecase/dictate"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/usecase/feed"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/usecase/hostsettings"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/usecase/model"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/usecase/priority"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/usecase/recognize"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/usecase/requests"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/usecase/runs"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/usecase/transcribe"
)

// App is the backend of the plugin: Mount registers its services, and HandleEvent starts the transcriptions of the
// vault an onFilesChanged event names.
type App struct {
	built *services
}

// NewApp returns the backend before Mount.
func NewApp() *App { return &App{built: nil} }

// HandleEvent starts again the transcriptions of the vault that people asked for and that did not end, and transcribes
// the recordings the feed of the vault names while the automatic transcription is on.
func (a *App) HandleEvent(ctx context.Context, event string) error {
	if a.built == nil {
		return nil
	}
	return a.built.handleEvent(ctx, event)
}

// Mount serves the provider, the handler and the agent tool on s over the host the process was started for. The
// transcriptions and the model end with s.
func (a *App) Mount(s *server.Server) error {
	endpoint, err := s.GetHostEndpoint()
	if err != nil {
		return err
	}
	program, err := os.Executable()
	if err != nil {
		return err
	}
	built := build(tinyasr.NewEngine(tinyasr.GetLibraryPath(program)), openHost(endpoint))
	if err := built.mount(s); err != nil {
		return err
	}
	a.built = built
	return nil
}

// hostClients are the clients of the host the plugin works through.
type hostClients struct {
	audio     dictate.Audio
	files     transcribe.Files
	fetchFile model.FetchFile
	getFeed   func(domain.VaultID) host.FileChangeLister
	getStore  func(domain.VaultID) ports.Folder
	getTexts  func(domain.VaultID) host.TextVersions
	queue     host.Queue
	report    func(what string, err error)
}

func openHost(endpoint hostcall.Endpoint) hostClients {
	client := host.NewHost(endpoint)
	store := host.NewStoreClient(endpoint)
	texts := host.NewTextClient(endpoint)
	return hostClients{
		audio:     hostaudio.New(audio.NewClient(endpoint)),
		files:     hostfiles.NewFromHost(client),
		fetchFile: host.NewDependencyClient(endpoint).FetchDependency,
		getFeed:   func(id domain.VaultID) host.FileChangeLister { return client.Files.With(id) },
		getStore:  func(id domain.VaultID) ports.Folder { return store.With(id) },
		getTexts:  func(id domain.VaultID) host.TextVersions { return texts.With(id) },
		queue:     host.NewQueueClient(endpoint),
		report:    stderr.ReportError,
	}
}

type services struct {
	settings    *hostsettings.Store
	models      *model.Holder
	provider    *provider
	transcriber *transcribe.Transcriber
	runs        *runs.Registry
	auto        *feed.Automatic
	files       transcribe.Files
	report      func(what string, err error)
	wg          sync.WaitGroup
}

func build(engine model.Engine, clients hostClients) *services {
	settings, dictations := &hostsettings.Store{}, &priority.Dictations{}
	time := clock.System{}
	models := model.NewHolder(engine, model.NewFiles(clients.fetchFile, time), time, clients.report)
	built := &services{
		settings: settings, models: models, transcriber: nil, runs: runs.New(), auto: nil, files: clients.files, report: clients.report, wg: sync.WaitGroup{},
		provider: &provider{
			dictate: dictate.New(models, clients.audio, dictations), isAvailable: engine.IsAvailable,
			getLanguage: settings.GetLanguage, report: clients.report,
		},
	}
	tasks := hosttasks.New(clients.queue, clients.report)
	recognition := recognize.New(recognize.Deps{
		Files: clients.files,
		GetVault: func(id domain.VaultID) recognize.Vault {
			return recognize.Vault{Folder: clients.getStore(id), Texts: clients.getTexts(id)}
		},
		Queue: clients.queue, Format: transcriptjson.Codec{}, Models: models, OpenRecording: openRecording, Tasks: tasks,
		WaitForDictations: dictations.WaitForDictations, LockContent: built.runs.LockContent,
	})
	built.transcriber = transcribe.New(transcribe.Deps{
		Files: clients.files, GetTexts: clients.getTexts, Tasks: tasks, Runs: built.runs,
		Requests:   requests.New(clients.getStore, transcriptjson.Codec{}, clients.report),
		CheckModel: models.Check,
		CheckSound: func(raw []byte) error {
			_, err := openRecording(raw)
			return err
		},
		GetLanguage: settings.GetLanguage, Transcribe: recognition.Transcribe,
		NotifyRunEnd: func(ctx context.Context, vault domain.VaultID, path string) {
			built.auto.HandleRunEnd(ctx, vault, path)
		},
		Report: clients.report,
	})
	feeds := func(id domain.VaultID) feed.Vault {
		return feed.Vault{Feed: clients.getFeed(id), Store: clients.getStore(id), Pending: pendingjson.Codec{}}
	}
	follower := feed.New(feeds, automaticRuns{transcriber: built.transcriber}, clients.report)
	built.auto = feed.NewAutomatic(follower, clients.files.GetShownVaultID, clients.report)
	return built
}

func openRecording(raw []byte) (recognize.Recording, error) {
	recording, err := recordingsound.Open(raw)
	if err != nil {
		return nil, err
	}
	return recording, nil
}

func (b *services) mount(s *server.Server) error {
	commands, err := newCommands(b.transcriber)
	if err != nil {
		return err
	}
	agentTools, err := newTools(b.transcriber, b.settings.IsChosen)
	if err != nil {
		return err
	}
	lifetime, stop := context.WithCancel(context.Background())
	resume := sync.OnceFunc(func() { b.wg.Go(func() { b.resumeShownVault(lifetime) }) })
	s.SetUpdateConfig(func(values map[string]string) {
		b.settings.Apply(values)
		b.auto.Update(lifetime, b.settings.IsAutomatic())
		resume()
	})
	connection.Mount(s, b.provider.newOperations())
	command.Mount(s, commands)
	agentTools.Mount(s)
	s.AddCloser(func() error {
		stop()
		b.close()
		return nil
	})
	return nil
}

func (b *services) close() {
	b.auto.Close()
	b.wg.Wait()
	b.runs.Close()
	b.models.Close()
}

// resumeShownVault starts the transcriptions people asked for again with the plugin: no event tells that a vault opened.
func (b *services) resumeShownVault(ctx context.Context) {
	vault, err := b.files.GetShownVaultID(ctx)
	if err == nil {
		err = b.transcriber.Resume(ctx, vault)
	}
	if err != nil && ctx.Err() == nil {
		b.report("resume the transcriptions", err)
	}
}

func (b *services) handleEvent(ctx context.Context, event string) error {
	vault, isChange := host.ReadFilesChangedEvent(event)
	if !isChange {
		return nil
	}
	return errors.Join(b.transcriber.Resume(ctx, vault), b.auto.HandleEvent(ctx, event))
}
