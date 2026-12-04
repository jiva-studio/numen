package serving

import (
	"context"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/performance"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/limits"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/model"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/ports"
)

// embedderLoader keeps one model loaded. It shares the lock of its owner, which holds it around ResetLocked.
type embedderLoader interface {
	// Get returns the loaded model, and loads the one start names when none is loaded.
	Get(ctx context.Context, start func() modelSpec) (ports.Embedder, error)
	// ResetLocked ends the load in progress and closes the loaded model.
	ResetLocked()
	Close() error
}

// localModel is the embedding model of this machine: the one a profile names, or the stand-in the
// environment asks for. It resolves the profile, follows the performance profile and keeps the model loaded.
type localModel struct {
	mu      sync.Mutex
	queue   host.InferenceQueue
	machine ports.Machine
	catalog modelCatalog
	loader  embedderLoader
	open    ports.OpenEmbedder
	isMock  bool
	// limits is nil until the first settings arrive.
	limits      *performance.Limits
	concurrency int
}

// modelSpec is the model one load opens, with the function that opens it.
type modelSpec struct {
	open  ports.OpenEmbedder
	info  model.ModelInfo
	local model.LocalModel
}

func newLocalModel(p Ports) *localModel {
	m := &localModel{
		mu: sync.Mutex{}, queue: p.Queue, machine: p.Machine,
		catalog: newCatalog(p.Profiles, p.Environment, p.Report),
		loader:  nil, open: p.OpenLocal, isMock: false, limits: nil, concurrency: 0,
	}
	m.loader = newModelLoader(&m.mu, loaderPorts[modelSpec]{
		Open: func(ctx context.Context, start modelSpec) (ports.Embedder, error) {
			return start.open(ctx, start.info, start.local)
		},
		Report:       p.Report,
		NotifyOpened: func(emb ports.Embedder) { m.concurrency = emb.Concurrency() },
	})
	m.catalog.reload()
	if p.Environment.IsMockModel() {
		m.isMock = true
		m.open = newMockOpener(p.Environment, p.NewMock)
		m.concurrency = model.GetMockModel().Concurrency
		return m
	}
	m.catalog.choose("")
	info, _, _ := m.catalog.get()
	m.concurrency = info.Concurrency
	return m
}

func (m *localModel) update(values map[string]string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.applySettingsLocked(values)
	if !m.isMock && m.catalog.choose(values["model"]) {
		m.loader.ResetLocked()
	}
}

func (m *localModel) unload(values map[string]string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.applySettingsLocked(values)
	m.loader.ResetLocked()
}

func (m *localModel) applySettingsLocked(values map[string]string) {
	m.applyLimitsLocked(performance.Read(values))
	m.catalog.reload()
}

func (m *localModel) getInfo() (model.ModelInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	info, err := m.getIdentityLocked()
	info.Concurrency = m.concurrency
	return info, err
}

func (m *localModel) getIdentityLocked() (model.ModelInfo, error) {
	if m.isMock {
		return model.GetMockModel(), nil
	}
	info, _, err := m.catalog.get()
	return info, err
}

func (m *localModel) getEmbedder(ctx context.Context) (ports.Embedder, error) {
	return m.loader.Get(ctx, m.getSpecLocked)
}

func (m *localModel) getSpecLocked() modelSpec {
	info, local, _ := m.catalog.get()
	if m.isMock {
		info = model.GetMockModel()
	}
	run := getRun(m.limits)
	if local.Threads == 0 {
		local.Threads = run.Threads
	}
	local.BatchTexts = run.BatchTexts
	return modelSpec{open: m.open, info: info, local: local}
}

func getRun(set *performance.Limits) limits.Run {
	if set == nil {
		return limits.GetRun(performance.Read(nil), model.GetDefaultBatchTexts())
	}
	return limits.GetRun(*set, model.GetDefaultBatchTexts())
}

func (m *localModel) applyLimitsLocked(next performance.Limits) {
	if m.limits != nil && next == *m.limits {
		return
	}
	before := getRun(m.limits)
	m.limits = &next
	run := getRun(m.limits)
	if m.isMock {
		return
	}
	m.machine.SetMaxProcs(run.Threads)
	if before != run {
		m.loader.ResetLocked()
	}
}

func (m *localModel) close() error {
	return m.loader.Close()
}
