package service

import (
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/command"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/internal/adapter/settings"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/ports"
)

// NewAppOver returns the backend over the hosts given, with the settings of current and the time and timers of clk.
func NewAppOver(hosts Hosts, current *settings.Store, clk interface {
	ports.Clock
	ports.Timer
}) *App {
	app := &App{open: func() (Hosts, error) { return hosts, nil }, settings: current, clock: clk, timer: clk, parts: nil}
	app.parts = app.newParts(hosts)
	return app
}

// NewRegistry returns the registry of the tools of the plugin.
func (a *App) NewRegistry() (*tools.Registry, error) {
	built, err := a.getParts()
	if err != nil {
		return nil, err
	}
	return a.newRegistry(built)
}

// NewCommands returns the registry of the commands of the plugin.
func (a *App) NewCommands() (*command.Registry, error) {
	built, err := a.getParts()
	if err != nil {
		return nil, err
	}
	return newCommands(built)
}

func (a *App) Wait() {
	a.parts.batch.Wait()
	a.parts.interactive.Wait()
}
