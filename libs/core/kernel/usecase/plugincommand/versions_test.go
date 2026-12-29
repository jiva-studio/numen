package plugincommand_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/text"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/plugincommand"
)

// unnamedVersions offers versions of no kind, and one that no plugin made.
type unnamedVersions struct {
	proofreadingVersions
	deleteErr error
}

func (u *unnamedVersions) ListEveryVersion(context.Context, domain.Vault, string) ([]text.VersionItem, error) {
	return []text.VersionItem{
		{Version: "org.example.ears/ears", PluginID: "org.example.ears"},
		{Version: "imported", IsLive: true, CreateTime: time.Date(2026, 5, 6, 0, 0, 0, 0, time.UTC)},
	}, nil
}

func (u *unnamedVersions) DeleteVersion(context.Context, domain.Vault, string, domain.TextVersionID) error {
	return u.deleteErr
}

func TestDeleteTextListsAVersionOfNoKindAsTextAndOneOfNoPluginByItsDate(t *testing.T) {
	declared := newProofreading()
	commands := newUseCases(declared, declared, getTypes()).withVersions(&unnamedVersions{})

	lists := commands.ListItems.Execute(t.Context(), getVault(), "talks/a.mp3", []plugincommand.CommandID{{Command: text.DeleteCommand}})

	want := []plugincommand.Item{
		{ID: "org.example.ears/ears", PluginID: "org.example.ears", Title: "version.text", Detail: "org.example.ears", Params: map[string]string{"title": "", "maker": "org.example.ears"}},
		{ID: "imported", Title: "version.textCurrent", Detail: "version.date", Params: map[string]string{"title": "", "maker": "", "date": "1778025600000"}},
	}
	if len(lists) != 1 || lists[0].Err != nil || !reflect.DeepEqual(lists[0].Items, want) {
		t.Fatalf("lists = %+v, want the items %+v", lists, want)
	}
}

func TestDeleteTextReturnsTheErrorOfAVersionThatCannotBeDeleted(t *testing.T) {
	declared := newProofreading()
	diskFull := errors.New("the disk is full")
	commands := newUseCases(declared, declared, getTypes()).withVersions(&unnamedVersions{deleteErr: diskFull})

	_, err := commands.RunCommand.Execute(t.Context(), getVault(), plugin.CommandCall{
		Command: text.DeleteCommand, Path: "talks/a.mp3", ItemID: "org.example.ears/older",
	})

	if !errors.Is(err, diskFull) {
		t.Fatalf("the delete answered %v, want %v", err, diskFull)
	}
}

func TestAWindowWithoutVersionsListsAndDeletesNone(t *testing.T) {
	declared := newProofreading()
	commands := newUseCases(declared, declared, getTypes())

	lists := commands.ListItems.Execute(t.Context(), getVault(), "talks/a.mp3", []plugincommand.CommandID{
		{PluginID: "org.example.ears", Command: "proofread"},
		{Command: text.DeleteCommand},
	})
	_, deleteErr := commands.RunCommand.Execute(t.Context(), getVault(), plugin.CommandCall{
		Command: text.DeleteCommand, Path: "talks/a.mp3", ItemID: "org.example.ears/older",
	})

	if len(lists) != 2 || lists[0].Err == nil || lists[1].Err == nil {
		t.Errorf("lists = %+v, want an error for each", lists)
	}
	if deleteErr == nil || errors.Is(deleteErr, plugin.ErrBadArguments) {
		t.Errorf("the delete answered %v, want the error of a window without versions", deleteErr)
	}
}

func TestOnlyTheApplicationRunsDeleteText(t *testing.T) {
	declared, versions := newProofreading(), &proofreadingVersions{}
	commands := newUseCases(declared, declared, getTypes()).withVersions(versions)

	for name, call := range map[string]plugin.CommandCall{
		"a plugin's command of the same id": {PluginID: "org.example.ears", Command: text.DeleteCommand, Path: "talks/a.mp3", ItemID: "org.example.ears/older"},
		"another command of no plugin":      {Command: "tidy", Path: "talks/a.mp3", ItemID: "org.example.ears/older"},
	} {
		if _, err := commands.RunCommand.Execute(t.Context(), getVault(), call); !errors.Is(err, plugin.ErrUnknownCommand) {
			t.Errorf("%s: the call answered %v, want %v", name, err, plugin.ErrUnknownCommand)
		}
	}
	if len(versions.deleted) != 0 {
		t.Errorf("deleted %v, want nothing", versions.deleted)
	}
}
