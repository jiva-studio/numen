package app

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/apps/desktop/shell/shutdown"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor"
)

type recordingCloser struct {
	order *[]string
	err   error
}

func (c recordingCloser) Execute(context.Context) error {
	*c.order = append(*c.order, "vault")
	return c.err
}

func (c recordingCloser) Leave(context.Context) error {
	*c.order = append(*c.order, "leave")
	return nil
}

func TestTheVaultClosesAfterTheBackgroundWorkAndThePluginsStop(t *testing.T) {
	var order []string
	mark := func(step string) func() { return func() { order = append(order, step) } }
	stuck := errors.New("the index did not close")
	installation := editor.NewInstallation(nil, editor.Lifecycle{Close: recordingCloser{order: &order, err: stuck}}, nil, nil)
	var reported error

	newShutdownSequence(mark("background work"), shutdown.NewSequence(mark("plugins")), installation, func(err error) { reported = err }).Run()

	if want := []string{"background work", "leave", "plugins", "vault"}; !slices.Equal(order, want) {
		t.Errorf("the shutdown stopped %v, want %v", order, want)
	}
	if !errors.Is(reported, stuck) {
		t.Errorf("the shutdown reported %v, want %v", reported, stuck)
	}
}
