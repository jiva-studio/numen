package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/command"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/usecase/savedsearch"
)

const (
	commandCreate = "search.create"
	argumentTitle = "title"
	paramPath     = "path"
)

func newCommands(built *parts) (*command.Registry, error) {
	commands := command.New()
	// gomutants:disable-next-line BRANCH_IF reason="the first registration in an empty command registry cannot duplicate an id"
	if err := commands.Add(commandCreate, newCreateCommand(built)); err != nil {
		return nil, err
	}
	return commands, nil
}

func newCreateCommand(built *parts) command.Run {
	return func(ctx context.Context, req command.Request) (command.Result, error) {
		vault, err := built.hosts.Window.GetVault(ctx)
		if err != nil {
			return command.Result{}, err
		}
		saved, err := built.notes.Create(ctx, vault.ID, savedsearch.CreateInput{
			Title:  req.Arguments.GetString(argumentTitle),
			Folder: req.Path,
			Query:  "",
		})
		if err != nil {
			return command.Result{}, newCommandError(err)
		}
		// gomutants:disable-next-line INTEGER_INCREMENT,BRANCH_IF reason="the command creates an empty query and its creation returns no query problems"
		if len(saved.Errors) > 0 {
			return command.Result{}, &command.FailedError{
				Message: "error.invalidQuery", Params: map[string]string{"problems": formatProblems(saved)}, Err: nil,
			}
		}
		return command.Result{Message: "command.create", Params: map[string]string{paramPath: saved.Path}, OpenedPath: saved.Path}, nil
	}
}

func newCommandError(err error) error {
	if errors.Is(err, savedsearch.ErrEmptyTitle) {
		return &command.FailedError{Message: "error.emptyTitle", Params: nil, Err: err}
	}
	if taken, isTaken := errors.AsType[*savedsearch.PathTakenError](err); isTaken {
		return &command.FailedError{Message: "error.pathTaken", Params: map[string]string{paramPath: taken.Path}, Err: err}
	}
	return err
}

func formatProblems(saved savedsearch.SavedSearch) string {
	lines := make([]string, len(saved.Errors))
	for i, problem := range saved.Errors {
		lines[i] = fmt.Sprintf("%d:%d %s", problem.Line, problem.Column, savedsearch.FormatProblem(problem))
	}
	return strings.Join(lines, "; ")
}
