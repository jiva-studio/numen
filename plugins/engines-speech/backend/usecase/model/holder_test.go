package model_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock/clocktest"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/domain/language"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/ports"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/usecase/model"
)

func TestTheIdlePeriodStartsAgainAfterAnotherUse(t *testing.T) {
	d := newDevice()
	holder, clock := newHolder(t, d)
	spoken := getLanguage(t, "ru")
	first, end, err := holder.Use(t.Context(), spoken)
	if err != nil {
		t.Fatal(err)
	}
	opened := d.models["/models/"+spoken.Model]
	end()
	clock.Advance(time.Minute)
	second, end, err := holder.Use(t.Context(), spoken)
	if err != nil || first != second {
		t.Fatalf("the model used again: %v, %v", second, err)
	}
	end()
	clock.Advance(2*time.Minute - time.Nanosecond)
	if opened.IsClosed() {
		t.Fatal("the model closed before two minutes of inactivity")
	}
	clock.Advance(time.Nanosecond)
	if !opened.IsClosed() {
		t.Fatal("the model stayed open after two minutes of inactivity")
	}
}

// idleClock holds an idle callback that has started and can no longer be stopped.
type idleClock struct {
	clocktest.Fake
	fire  func()
	stops int
}

func (c *idleClock) Schedule(_ time.Duration, fn func()) func() bool {
	c.fire = fn
	return func() bool {
		c.stops++
		return false
	}
}

func TestAnIdleCallbackLeavesTheModelInUseAndItsReplacementOpen(t *testing.T) {
	d := newDevice()
	clock := &idleClock{}
	holder := model.NewHolder(d, model.NewFiles(d.FetchFile, clock), clock, func(what string, err error) { t.Errorf("%s: %v", what, err) })
	t.Cleanup(holder.Close)
	russian, german := getLanguage(t, "ru"), getLanguage(t, "de")
	_, end, err := holder.Use(t.Context(), russian)
	if err != nil {
		t.Fatal(err)
	}
	end()
	fire := clock.fire
	_, end, err = holder.Use(t.Context(), russian)
	if err != nil {
		t.Fatal(err)
	}
	fire()
	if clock.stops != 1 || d.models["/models/"+russian.Model].IsClosed() {
		t.Fatal("the earlier timer closed the active model or was left running")
	}
	end()
	fire = clock.fire
	_, end, err = holder.Use(t.Context(), german)
	if err != nil {
		t.Fatal(err)
	}
	end()
	fire()
	if clock.stops != 2 || d.models["/models/"+german.Model].IsClosed() {
		t.Fatal("the retired model's timer closed its replacement or was left running")
	}
}

// modelLookup lets another use or a close finish while the first lookup is returning its files.
type modelLookup struct {
	model.ModelFiles
	beforeReturn func()
	isClosed     bool
}

func (f *modelLookup) Find(ctx context.Context, ids ...string) ([]string, error) {
	paths, err := f.ModelFiles.Find(ctx, ids...)
	if f.beforeReturn != nil {
		notify := f.beforeReturn
		f.beforeReturn = nil
		notify()
	}
	return paths, err
}

func (f *modelLookup) Close() {
	f.isClosed = true
	f.ModelFiles.Close()
}

func TestTwoLookupsOfTheSameModelShareOneOpenModel(t *testing.T) {
	d := newDevice()
	clock := &clocktest.Fake{}
	files := &modelLookup{ModelFiles: model.NewFiles(d.FetchFile, clock)}
	holder := model.NewHolder(d, files, clock, func(what string, err error) { t.Errorf("%s: %v", what, err) })
	t.Cleanup(holder.Close)
	spoken := getLanguage(t, "ru")
	var other ports.Recognizer
	var endOther func()
	files.beforeReturn = func() {
		var err error
		other, endOther, err = holder.Use(t.Context(), spoken)
		if err != nil {
			t.Fatal(err)
		}
	}
	first, end, err := holder.Use(t.Context(), spoken)
	if err != nil || first != other {
		t.Fatalf("the two lookups returned %v and %v, error %v", first, other, err)
	}
	endOther()
	clock.Advance(time.Hour)
	if d.models["/models/"+spoken.Model].IsClosed() {
		t.Fatal("one user still holds the model")
	}
	end()
}

func TestClosingDuringALookupPreventsTheModelFromOpening(t *testing.T) {
	d := newDevice()
	clock := &clocktest.Fake{}
	files := &modelLookup{ModelFiles: model.NewFiles(d.FetchFile, clock)}
	holder := model.NewHolder(d, files, clock, func(what string, err error) { t.Errorf("%s: %v", what, err) })
	files.beforeReturn = holder.Close
	opened, end, err := holder.Use(t.Context(), getLanguage(t, "de"))
	if !errors.Is(err, context.Canceled) || opened != nil || end != nil || len(d.models) != 0 || !files.isClosed {
		t.Errorf("after close: model %v, release %v, error %v, opened %d, files closed %v", opened, end != nil, err, len(d.models), files.isClosed)
	}
}

func TestAnOpenFailureLeavesNoModelToReuse(t *testing.T) {
	d := newDevice()
	clock := &clocktest.Fake{}
	files := model.NewFiles(func(ctx context.Context, id string) (string, error) {
		if id == language.Detector {
			return "/models/wrong-detector", nil
		}
		return d.FetchFile(ctx, id)
	}, clock)
	holder := model.NewHolder(d, files, clock, func(what string, err error) { t.Errorf("%s: %v", what, err) })
	t.Cleanup(holder.Close)
	for range 2 {
		if opened, end, err := holder.Use(t.Context(), getLanguage(t, "ru")); err == nil || opened != nil || end != nil {
			t.Fatalf("invalid detector: model %v, release %v, error %v", opened, end != nil, err)
		}
	}
}

type failingClose struct {
	ports.Recognizer
	err error
}

func (r failingClose) Close() error { return r.err }

type closingEngine struct {
	*device
	err error
}

func (e closingEngine) Open(recognizer, detector string) (ports.Recognizer, error) {
	opened, err := e.device.Open(recognizer, detector)
	if err != nil {
		return nil, err
	}
	return failingClose{Recognizer: opened, err: e.err}, nil
}

func TestTheHolderReportsFailureToCloseAModel(t *testing.T) {
	d := newDevice()
	clock := &clocktest.Fake{}
	failure := errors.New("cannot release the model")
	engine := closingEngine{device: d, err: failure}
	var reported error
	holder := model.NewHolder(engine, model.NewFiles(d.FetchFile, clock), clock, func(_ string, err error) { reported = err })
	_, end, err := holder.Use(t.Context(), getLanguage(t, "ru"))
	if err != nil {
		t.Fatal(err)
	}
	end()
	holder.Close()
	if !errors.Is(reported, failure) {
		t.Errorf("reported close error: %v", reported)
	}
}
