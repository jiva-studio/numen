// Package service is the backend of the flashcards-studio plugin: the cards, the presets and the
// review that are served to the windows, and the tools it offers an agent. It works the vault
// through the host.
package service

import (
	"context"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/assembly"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/adapter/clock"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/adapter/hostclient"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/adapter/hostports"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/adapter/reviewjson"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/ports"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/cards"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/flashcards"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/presets"
)

// Config is what the backend is made from.
type Config struct {
	GetVault  func(domain.VaultID) ports.HostVault
	Store     func(domain.VaultID) ports.HostFolder
	Now       ports.Clock
	Cores     int
	Scheduler ports.ScheduleAlgorithm
	// Zone is the time zone the days of review are counted in; none means the zone of this machine.
	Zone *time.Location
}

type flashReview = assembly.UseCases[presetUseCases]

// presetUseCases is the presets of one day of review: its reads, and the edits through its index update.
type presetUseCases struct {
	reads presets.UseCases
	edits presets.Edits
}

// Backend answers the cards, the presets and the review.
type Backend struct {
	*vaultSession
	ports   hostports.Ports
	now     ports.Clock
	entropy ports.Entropy
	cfg     Config
	zone    *time.Location
	runs    *flashcards.RunRegistry
	flash   *assembly.Current[presetUseCases]
}

// New makes the backend over the host's vault.
func New(cfg Config) *Backend {
	hostPorts := hostports.New(cfg.GetVault, cfg.Store)
	zone := cfg.Zone
	if zone == nil {
		zone = time.Local
	}
	b := &Backend{
		vaultSession: &vaultSession{getHostVault: cfg.GetVault, notes: hostPorts.Notes}, ports: hostPorts,
		now: cfg.Now, entropy: clock.Entropy{}, cfg: cfg, zone: zone, runs: flashcards.NewRunRegistry(), flash: nil,
	}
	b.flash = assembly.NewCurrent(b.getFlashConfig(), reviewjson.Codec{}, reviewjson.Codec{}, b.newPresets)
	return b
}

func (b *Backend) updateIndex(ctx context.Context, v domain.Vault, paths []string) error {
	return b.getHostVault(v.ID).Writer.Scan(ctx, paths)
}

func (b *Backend) getFlashConfig() assembly.Config {
	c := b.getCardsConfig()
	return assembly.Config{
		Readers: c.Readers, Notes: b.ports.Notes, Cards: cards.NewRead(c.Readers, c.Links), NewCardIDAssigner: c.NewCardIDAssigner,
		Index: b.updateIndex, Logs: b.ports.Logs, Schedules: b.ports.GetScheduleStore("schedules"), DayCounts: b.ports.GetScheduleStore("days"),
		Report: hostclient.ReportError, Day: review.Day{Starts: 0, In: b.zone}, Now: b.now, Entropy: b.entropy, Runs: b.runs, Cores: b.cfg.Cores, Scheduler: b.cfg.Scheduler,
	}
}

func (b *Backend) newPresets(index assembly.IndexUpdate, day review.Day) (presetUseCases, flashcards.OpenPresetReads) {
	cfg := presets.Config{Readers: b.ports.Readers, Writers: b.ports.Writers, Links: b.ports.Links, Notes: b.ports.Notes,
		Problems: b.ports.Problems, Index: index, Now: b.now, Day: day, LinkWriter: b.getCardsConfig().NewLinkWriter(index)}
	return presetUseCases{reads: presets.NewUseCases(cfg), edits: presets.NewEdits(cfg)}, presets.NewOpenReads(cfg)
}

func (b *Backend) getCardsConfig() cards.Config {
	return cards.Config{
		Readers: b.ports.Readers, Writers: b.ports.Writers, Notes: b.ports.Notes, CardModels: b.ports.Notes, Links: b.ports.Links,
		Index: b.updateIndex, Now: b.now, Entropy: b.entropy,
	}
}
