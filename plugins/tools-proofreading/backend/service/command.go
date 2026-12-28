package service

import (
	"context"
	"strconv"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/command"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-proofreading/backend/usecase/proofread"
)

func newProofreadCommand(run *proofread.Proofreader) command.Run {
	return func(ctx context.Context, req command.Request) (command.Result, error) {
		source := domain.TextVersionID(req.Arguments.GetString(command.ArgumentVersion))
		res, err := run.Proofread(ctx, proofread.Request{Vault: "", Path: req.Path, Source: source})
		if err != nil {
			return command.Result{}, newCommandError(req.Path, err)
		}
		message := "command.proofread"
		params := map[string]string{
			"lines": strconv.Itoa(res.Lines), "path": req.Path, "corrected": strconv.Itoa(res.Corrected),
		}
		if res.Uncorrected > 0 {
			message = "command.proofreadInPart"
			params["batches"] = strconv.Itoa(res.Uncorrected)
		}
		return command.Result{Message: message, Params: params, OpenedPath: ""}, nil
	}
}

func newCommandError(path string, err error) error {
	key, params, isKnown := proofread.DescribeFailure(path, err)
	if !isKnown {
		return err
	}
	return &command.FailedError{Message: key, Params: params, Err: err}
}
