// Package service is the backend of the transcription plugin: it builds the adapters and the use
// cases, registers the commands, the settings and the agent tool with the host, serves speech.transcribe
// for the local-parakeet connection type, and transcribes the recordings the file change feed names on
// each onFilesChanged event.
package service

import (
	"context"

	modelprocess "github.com/jiva-studio/numen/libs/plugin/sdk-go/process"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/command"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/domain/settings"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/internal/adapter/engine"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/internal/adapter/hostclient"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/internal/adapter/pendingjson"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/internal/adapter/process"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/internal/adapter/transcriptjson"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/usecase/feed"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/usecase/model"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/usecase/runs"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/usecase/transcribe"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/usecase/transcribefile"
)

// App is the backend of the plugin: Mount registers its services, and HandleEvent transcribes the
// recordings the file change feed names on each onFilesChanged event while Transcribe automatically is
// on.
type App struct {
	auto *feed.Automatic
}

func NewApp() *App { return &App{auto: nil} }

// HandleEvent transcribes the recordings the feed of the vault an onFilesChanged event names.
func (a *App) HandleEvent(ctx context.Context, event string) error {
	if a.auto == nil {
		return nil
	}
	return a.auto.HandleEvent(ctx, event)
}

// Mount registers the handlers, the agent tool transcript_create and the provider of speech.transcribe on
// s over the host the process was started for. The transcriptions and the model end with s.
func (a *App) Mount(s *server.Server) error {
	endpoint, err := hostcall.ReadEnv()
	if err != nil {
		return err
	}
	env := process.Process{}
	caller, err := connection.NewClientFromEnv()
	if err != nil {
		return err
	}
	a.auto, err = mount(s, hostclient.Open(endpoint), caller, env.GetConfig())
	return err
}

// mount transcribes through the rows of speech.transcribe that caller asks; the provider of the plugin answers
// for the local-parakeet rows with the model of the settings.
func mount(s *server.Server, hosted hostclient.Host, caller connection.Caller, cfg settings.Config) (*feed.Automatic, error) {
	env := process.Process{}
	holder := model.NewHolder(cfg, chooseOpener(newOpener(engine.NewRuntime(), hosted.FetchDependency, modelprocess.NewModelSessions(s, env.ReportError))), env)
	report := env.ReportError
	transcriber := transcribe.NewTranscriber(transcribe.Host{
		Files: hostclient.NewFiles(hosted.GetVault), GetFolder: hosted.Store, GetTexts: hosted.GetTexts, Queue: hosted.Queue, Format: transcriptjson.Codec{}, Runs: newRunSet(),
	}, newSpeechCall(caller), report)
	requests := transcribe.NewRequests(transcriber, func(id domain.VaultID) transcribe.Vault { return hosted.GetVault(id) }, hosted.GetTexts)
	feeds := func(id domain.VaultID) feed.Vault {
		return feed.Vault{Feed: hosted.GetVault(id), Store: hosted.Store(id), Pending: pendingjson.Codec{}}
	}
	lifetime := context.Background()
	auto := feed.NewAutomatic(newFollower(requests, feeds, report), requests.GetShownVaultID, report)
	s.SetUpdateConfig(func(values map[string]string) {
		holder.UpdateSettings(values)
		auto.UpdateSettings(lifetime, values)
	})
	commands, err := newCommands(transcriber)
	if err != nil {
		return nil, err
	}
	registry, err := newTools(requests).buildRegistry()
	if err != nil {
		return nil, err
	}
	command.Mount(s, commands)
	registry.Mount(s)
	connection.Mount(s, newProvider(transcribefile.New(holder.GetRecognizer), report))
	s.AddCloser(func() error {
		auto.Close()
		transcriber.Close()
		return holder.Close()
	})
	return auto, nil
}

func newRunSet() transcribe.RunSet {
	registry := runs.NewRegistry()
	return transcribe.RunSet{Runs: registry, Shutdown: registry, Tasks: registry}
}
