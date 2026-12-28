package plugincommand_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/plugincommand"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

// vaultList knows the vault named Garden.
type vaultList struct{}

func (vaultList) FindVault(nameOrPath string) (domain.Vault, bool, error) {
	if nameOrPath != "Garden" {
		return domain.Vault{}, false, nil
	}
	return domain.Vault{ID: "v-garden", Name: "Garden"}, true, nil
}

// runnerOpener opens the runner over the commands, or fails with openErr, and closes it with closeErr.
type runnerOpener struct {
	run      plugincommand.Runner
	openErr  error
	closeErr error
	closed   int
}

func (o *runnerOpener) open(context.Context, domain.Vault) (plugincommand.Runner, func() error, error) {
	if o.openErr != nil {
		return plugincommand.Runner{}, nil, o.openErr
	}
	return o.run, func() error {
		o.closed++
		return o.closeErr
	}, nil
}

func getTidyCall() plugin.CommandCall {
	return plugin.CommandCall{PluginID: "md.numen.a", Command: "tidy"}
}

func getOpenHandlers() []plugin.CommandEntry {
	return []plugin.CommandEntry{{PluginID: "md.numen.a", Command: manifest.Command{ID: "app:file.open"}}}
}

func TestRunByNameRunsNothingInAVaultThatIsNotFound(t *testing.T) {
	declared := newDeclaredCommands()
	opener := &runnerOpener{run: newUseCases(declared, declared, nil).Run}
	byName := plugincommand.NewRunByName(vaultList{})

	_, err := byName.ExecuteByName(t.Context(), opener.open, "Orchard", getTidyCall())
	_, _, sharedErr := byName.ExecuteSharedByName(t.Context(), opener.open, "Orchard", getOpenHandlers(), "", plugin.CommandCall{})

	var unknown *vaultdomain.UnknownError
	if !errors.As(err, &unknown) || !errors.As(sharedErr, &unknown) || len(declared.calls) != 0 || opener.closed != 0 {
		t.Fatalf("runs answered %v and %v with %d calls, want the vault unknown and nothing run", err, sharedErr, len(declared.calls))
	}
}

func TestRunByNameReturnsTheErrorOfARunnerThatCannotOpen(t *testing.T) {
	locked := errors.New("the vault is locked")
	opener := &runnerOpener{openErr: locked}
	byName := plugincommand.NewRunByName(vaultList{})

	_, err := byName.ExecuteByName(t.Context(), opener.open, "Garden", getTidyCall())
	_, _, sharedErr := byName.ExecuteSharedByName(t.Context(), opener.open, "Garden", getOpenHandlers(), "", plugin.CommandCall{})

	if !errors.Is(err, locked) || !errors.Is(sharedErr, locked) {
		t.Fatalf("runs answered %v and %v, want %v", err, sharedErr, locked)
	}
}

func TestRunByNameReturnsTheErrorOfARunnerThatCannotClose(t *testing.T) {
	declared := newDeclaredCommands()
	stuck := errors.New("the index did not close")
	opener := &runnerOpener{run: newUseCases(declared, declared, nil).Run, closeErr: stuck}
	byName := plugincommand.NewRunByName(vaultList{})

	result, err := byName.ExecuteByName(t.Context(), opener.open, "Garden", getTidyCall())
	_, _, sharedErr := byName.ExecuteSharedByName(t.Context(), opener.open, "Garden", nil, "", plugin.CommandCall{})

	if !errors.Is(err, stuck) || result.Message != "ran tidy" {
		t.Errorf("ExecuteByName() = (%+v, %v), want the run of tidy and %v", result, err, stuck)
	}
	if !errors.Is(sharedErr, stuck) || !errors.Is(sharedErr, plugin.ErrUnknownCommand) {
		t.Errorf("ExecuteSharedByName() = %v, want %v and %v", sharedErr, plugin.ErrUnknownCommand, stuck)
	}
	if opener.closed != 2 {
		t.Errorf("closed %d runners, want 2", opener.closed)
	}
}
