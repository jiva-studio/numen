// Package engines holds the recognizer of the plugin: it opens it when a page is first read and
// opens it again once a setting that decides what it reads with changes.
package engines

import (
	"context"
	"image"
	"sync"

	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/domain/scan"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/domain/settings"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/ports"
)

// Recognizer is the recognizer of a page and its contents.
type Recognizer interface {
	ports.Recognizer
	Close() error
}

// Opener opens the recognizer the configuration names.
type Opener func(ctx context.Context, cfg settings.Config) (Recognizer, error)

// Reporter receives the failures the holder cannot return.
type Reporter interface {
	ReportCloseError(err error)
}

// Holder keeps one recognizer for the current configuration. A recognizer the settings replaced
// stays open until the pages being read on it are read, since closing it frees the memory the
// native engine reads with.
type Holder struct {
	mu       sync.Mutex
	cfg      settings.Config
	open     Opener
	reporter Reporter
	engine   *lease
}

type lease struct {
	engine  Recognizer
	users   int
	retired bool
}

// NewHolder returns a holder that opens its recognizer with open for cfg.
func NewHolder(cfg settings.Config, open Opener, reporter Reporter) *Holder {
	return &Holder{mu: sync.Mutex{}, cfg: cfg, open: open, reporter: reporter, engine: nil}
}

// UpdateSettings applies the plugin settings and closes the recognizer when they change what it reads with.
func (h *Holder) UpdateSettings(values map[string]string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	next := settings.ParseRecognizerSettings(h.cfg.Recognize, values)
	if next == h.cfg.Recognize {
		return
	}
	h.cfg.Recognize = next
	h.dropLocked()
}

// GetEngine opens the recognizer when there is none and returns a recognizer that reads each page
// with the one open for the settings of that moment.
func (h *Holder) GetEngine(ctx context.Context) (ports.Recognizer, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	l, err := h.getLeaseLocked(ctx)
	if err != nil {
		return nil, err
	}
	return current{h: h, model: l.engine.GetRecognitionModel()}, nil
}

// Close closes the open recognizer, or leaves it to the last page being read on it.
func (h *Holder) Close() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.retireLocked()
}

func (h *Holder) getLeaseLocked(ctx context.Context) (*lease, error) {
	if h.engine != nil {
		return h.engine, nil
	}
	opened, err := h.open(context.WithoutCancel(ctx), h.cfg)
	if err != nil {
		return nil, err
	}
	h.engine = &lease{engine: opened, users: 0, retired: false}
	return h.engine, nil
}

func (h *Holder) acquire(ctx context.Context) (*lease, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	l, err := h.getLeaseLocked(ctx)
	if err != nil {
		return nil, err
	}
	l.users++
	return l, nil
}

func (h *Holder) release(l *lease) {
	h.mu.Lock()
	defer h.mu.Unlock()
	l.users--
	if !l.retired || l.users > 0 {
		return
	}
	if err := l.engine.Close(); err != nil {
		h.reporter.ReportCloseError(err)
	}
}

func (h *Holder) dropLocked() {
	// gomutants:disable-next-line CONDITIONALS_NEGATION,BRANCH_IF reason="Stderr logging of close failure does not affect engine state."
	if err := h.retireLocked(); err != nil {
		h.reporter.ReportCloseError(err)
	}
}

func (h *Holder) retireLocked() error {
	l := h.engine
	if l == nil {
		return nil
	}
	h.engine = nil
	l.retired = true
	if l.users > 0 {
		return nil
	}
	return l.engine.Close()
}

type current struct {
	h     *Holder
	model scan.Model
}

func (c current) GetRecognitionModel() scan.Model { return c.model }

func (c current) Recognize(ctx context.Context, page image.Image) ([]scan.Block, error) {
	l, err := c.h.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer c.h.release(l)
	return l.engine.Recognize(ctx, page)
}
