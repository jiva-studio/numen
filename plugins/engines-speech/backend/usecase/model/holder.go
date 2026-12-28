package model

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/domain/language"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/ports"
)

// ErrNoLibrary is a computer the plugin has no speech library for.
var ErrNoLibrary = errors.New("the speech library is not on this device")

// idleTime is how long a model nobody uses stays open.
const idleTime = 2 * time.Minute

// Engine opens the models.
type Engine interface {
	// IsAvailable reports whether the speech library is on this device.
	IsAvailable() bool
	// Open loads the recognizer and the speech detector from their files.
	Open(recognizer, detector string) (ports.Recognizer, error)
}

// ModelFiles finds the files of the models by their ids.
type ModelFiles interface {
	// Find returns ErrMissing where a file is not on this device, and its download goes on.
	Find(ctx context.Context, ids ...string) ([]string, error)
	// Wait returns once all the files are on this device.
	Wait(ctx context.Context, ids ...string) ([]string, error)
	// Close ends the downloads.
	Close()
}

// Holder keeps one model open: that of the language last used.
type Holder struct {
	engine Engine
	files  ModelFiles
	clock  ports.Clock
	report func(what string, err error)

	mu       sync.Mutex
	current  *openModel
	isClosed bool
}

type openModel struct {
	ports.Recognizer
	id        string
	uses      int
	isRetired bool
	stopIdle  func() bool
}

// NewHolder returns the holder of the models engine opens from files. report receives the failures to close one.
func NewHolder(engine Engine, files ModelFiles, clock ports.Clock, report func(what string, err error)) *Holder {
	return &Holder{engine: engine, files: files, clock: clock, report: report, mu: sync.Mutex{}, current: nil, isClosed: false}
}

// Check returns nil where the model of the language can be opened now, ErrNoLibrary, or ErrMissing.
func (h *Holder) Check(ctx context.Context, spoken language.Language) error {
	if !h.engine.IsAvailable() {
		return ErrNoLibrary
	}
	_, err := h.files.Find(ctx, spoken.Model, language.Detector)
	return err
}

// Wait returns once the files of the model are on this device.
func (h *Holder) Wait(ctx context.Context, spoken language.Language) error {
	if !h.engine.IsAvailable() {
		return ErrNoLibrary
	}
	_, err := h.files.Wait(ctx, spoken.Model, language.Detector)
	return err
}

// Use returns the model of the language and the function that ends its use. A model that is not on this device is
// ErrMissing, and its download goes on.
func (h *Holder) Use(ctx context.Context, spoken language.Language) (ports.Recognizer, func(), error) {
	if !h.engine.IsAvailable() {
		return nil, nil, ErrNoLibrary
	}
	if model, end := h.takeCurrent(spoken.Model); model != nil {
		return model, end, nil
	}
	paths, err := h.files.Find(ctx, spoken.Model, language.Detector)
	if err != nil {
		return nil, nil, err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.isClosed {
		return nil, nil, context.Canceled
	}
	if h.current != nil && h.current.id == spoken.Model {
		return h.current, h.startUseLocked(h.current), nil
	}
	h.retireLocked()
	opened, err := h.engine.Open(paths[0], paths[1])
	if err != nil {
		return nil, nil, err
	}
	h.current = &openModel{Recognizer: opened, id: spoken.Model, uses: 0, isRetired: false, stopIdle: nil}
	return h.current, h.startUseLocked(h.current), nil
}

func (h *Holder) takeCurrent(id string) (ports.Recognizer, func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.current == nil || h.current.id != id {
		return nil, nil
	}
	return h.current, h.startUseLocked(h.current)
}

func (h *Holder) startUseLocked(model *openModel) func() {
	model.uses++
	if model.stopIdle != nil {
		model.stopIdle()
		model.stopIdle = nil
	}
	return sync.OnceFunc(func() { h.endUse(model) })
}

func (h *Holder) endUse(model *openModel) {
	h.mu.Lock()
	defer h.mu.Unlock()
	model.uses--
	if model.uses > 0 {
		return
	}
	if model.isRetired {
		h.closeModel(model)
		return
	}
	model.stopIdle = h.clock.Schedule(idleTime, func() { h.closeIdle(model) })
}

func (h *Holder) closeIdle(model *openModel) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.current == model && model.uses == 0 {
		h.retireLocked()
	}
}

// retireLocked closes the current model, or has the end of its last use close it.
func (h *Holder) retireLocked() {
	model := h.current
	if model == nil {
		return
	}
	h.current = nil
	model.isRetired = true
	if model.uses == 0 {
		if model.stopIdle != nil {
			model.stopIdle()
		}
		h.closeModel(model)
	}
}

func (h *Holder) closeModel(model *openModel) {
	if err := model.Close(); err != nil {
		h.report("close the speech model", err)
	}
}

// Close closes the model, once its last use ended, and opens no other. It ends the downloads.
func (h *Holder) Close() {
	h.files.Close()
	h.mu.Lock()
	defer h.mu.Unlock()
	h.isClosed = true
	h.retireLocked()
}
