package service

import (
	"errors"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
)

// failure is why the archive failed: the key of the sentence a window shows, and the text an agent reads.
type failure struct {
	code server.ErrorCode
	key  string
	text string
}

func findFailure(err error) failure {
	switch {
	case errors.Is(err, conversation.ErrInvalid):
		return failure{code: server.CodeInvalidArgument, key: "error.invalidRequest", text: err.Error()}
	case errors.Is(err, conversation.ErrMissing):
		return failure{code: server.CodeNotFound, key: "error.noChat", text: err.Error()}
	case errors.Is(err, host.ErrUnknownVault):
		return failure{code: server.CodeNotFound, key: "error.unknownVault", text: err.Error()}
	case errors.Is(err, conversation.ErrCorrupt):
		return failure{code: server.CodeFailedPrecondition, key: "error.catalogDamaged", text: "the chat catalog is missing or damaged"}
	case errors.Is(err, conversation.ErrConflict):
		return failure{code: server.CodeFailedPrecondition, key: "error.chatChanged", text: err.Error()}
	}
	return failure{code: server.CodeUnavailable, key: "error.archiveUnavailable", text: "the chat archive could not be read or saved"}
}

func getError(err error) error {
	if err == nil {
		return nil
	}
	found := findFailure(err)
	return server.NewAPIError(found.code, found.key)
}

func getToolError(err error) error {
	found := findFailure(err)
	return server.NewAPIError(found.code, found.text)
}
