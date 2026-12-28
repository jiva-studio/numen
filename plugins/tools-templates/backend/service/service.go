// Package service is the backend of the templates plugin: it makes notes from the templates of a folder
// of the vault and serves that to the plugin's frontend.
package service

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/tools-templates/backend/api"
	"github.com/jiva-studio/numen/plugins/tools-templates/backend/domain/engine"
	"github.com/jiva-studio/numen/plugins/tools-templates/backend/domain/mask"
	"github.com/jiva-studio/numen/plugins/tools-templates/backend/internal/adapter/logging"
	"github.com/jiva-studio/numen/plugins/tools-templates/backend/internal/adapter/random"
	"github.com/jiva-studio/numen/plugins/tools-templates/backend/internal/adapter/texttemplate"
	"github.com/jiva-studio/numen/plugins/tools-templates/backend/usecase/newnote"
)

const (
	settingTemplates = "templates"
	paramPath        = "path"
)

func convertError(err error, template, folder string) error {
	if failure := findNamedFailure(err); failure != nil {
		return failure
	}
	for _, known := range []struct {
		err    error
		answer server.APIError
	}{
		{domain.ErrInvalidName, server.APIError{Code: server.CodeInvalidArgument, Message: "error.invalidName", Params: nil}},
		{host.ErrNotExist, server.APIError{Code: server.CodeNotFound, Message: "error.noTemplate", Params: map[string]string{paramPath: template}}},
		{newnote.ErrNotATemplate, server.APIError{Code: server.CodeFailedPrecondition, Message: "error.notATemplate", Params: map[string]string{paramPath: template}}},
		{newnote.ErrInvalidFolder, server.APIError{Code: server.CodeFailedPrecondition, Message: "error.invalidFolder", Params: map[string]string{"folder": folder}}},
		{newnote.ErrTemplateChanged, server.APIError{Code: server.CodeFailedPrecondition, Message: "error.templateChanged", Params: nil}},
		{newnote.ErrDifferentQuestions, server.APIError{Code: server.CodeFailedPrecondition, Message: "error.differentQuestions", Params: nil}},
		{host.ErrNoVault, server.APIError{Code: server.CodeFailedPrecondition, Message: "error.noVault", Params: nil}},
		{host.ErrPermissionDenied, server.APIError{Code: server.CodePermissionDenied, Message: "error.permissionDenied", Params: nil}},
	} {
		if errors.Is(err, known.err) {
			return &known.answer
		}
	}
	return fmt.Errorf("make a note from a template: %w", err)
}

func findNamedFailure(err error) error {
	if failure, ok := errors.AsType[*newnote.NameError](err); ok {
		return &server.APIError{Code: server.CodeInvalidArgument, Message: "error.nameNotAllowed", Params: map[string]string{"name": failure.Name, "allowed": failure.Allowed}}
	}
	if failure, ok := errors.AsType[*newnote.NameTakenError](err); ok {
		return &server.APIError{Code: server.CodeAlreadyExists, Message: "error.nameTaken", Params: map[string]string{paramPath: failure.Path}}
	}
	if failure, ok := errors.AsType[*engine.OptionError](err); ok {
		return &server.APIError{Code: server.CodeFailedPrecondition, Message: "error.notAnOption", Params: map[string]string{
			"value": failure.Value, "label": failure.Label, "options": strings.Join(failure.Options, ", "),
		}}
	}
	if failure, ok := errors.AsType[*newnote.InvalidNoteError](err); ok {
		return convertInvalidNote(failure)
	}
	return nil
}

// templatePosition is the place text/template names in an error: "template: Meeting.md:2:5: …".
var templatePosition = regexp.MustCompile(`template: .+?:(\d+):`)

func convertInvalidNote(failure *newnote.InvalidNoteError) error {
	message, params := "error.invalidNote", map[string]string(nil)
	position := templatePosition.FindStringSubmatch(failure.Reason.Error())
	switch {
	case errors.Is(failure, newnote.ErrTemplateTooLarge):
		message, params = "error.templateTooLarge", map[string]string{"size": strconv.Itoa(newnote.MaxTemplateSize >> 10)}
	case errors.Is(failure, newnote.ErrTemplateNotText):
		message, params = "error.templateNotText", nil
	case errors.Is(failure, engine.ErrOutputTooLarge):
		message, params = "error.outputTooLarge", nil
	case errors.Is(failure, engine.ErrTooSlow):
		message, params = "error.templateTooSlow", nil
	case position != nil:
		message, params = "error.invalidTemplate", map[string]string{"line": position[1]}
	}
	logging.Warn("make a note from a template", failure)
	return &server.APIError{Code: server.CodeFailedPrecondition, Message: message, Params: params}
}

func makeCreateNoteHandler(useCase newnote.CreateFromTemplate) func(context.Context, api.CreateNoteRequest) (api.CreateNoteResponse, error) {
	return func(ctx context.Context, req api.CreateNoteRequest) (api.CreateNoteResponse, error) {
		made, err := useCase.Execute(ctx, newnote.Request{Template: req.Template, Folder: req.Folder, Name: req.Name, Values: req.Values, Etag: req.Etag})
		if errors.Is(err, newnote.ErrNotIndexed) {
			logging.Warn("make a note from a template", err)
			return api.CreateNoteResponse{Path: made.Path, Warning: "warning.notIndexed"}, nil
		}
		if err != nil {
			return api.CreateNoteResponse{}, convertError(err, req.Template, req.Folder)
		}
		return api.CreateNoteResponse{Path: made.Path, Warning: ""}, nil
	}
}

func makeListFieldsHandler(useCase newnote.ListFields) func(context.Context, api.ListFieldsRequest) (api.ListFieldsResponse, error) {
	return func(ctx context.Context, req api.ListFieldsRequest) (api.ListFieldsResponse, error) {
		found, err := useCase.Execute(ctx, newnote.FieldsRequest{Template: req.Template, Folder: req.Folder})
		if err != nil {
			return api.ListFieldsResponse{}, convertError(err, req.Template, req.Folder)
		}
		fields := make([]api.Field, len(found.Fields))
		for i, field := range found.Fields {
			fields[i] = api.Field{Kind: api.FieldKind(field.Kind), Label: field.Label, Options: field.Options, Default: field.Default}
		}
		return api.ListFieldsResponse{Fields: fields, Etag: found.Etag, Name: found.Name}, nil
	}
}

func mount(s *server.Server, vault newnote.Vault, source newnote.Clock, ids newnote.IDs, entropy newnote.Entropy) error {
	masks := newnote.NewMasks(mask.Parse(""))
	s.SetUpdateConfig(func(values map[string]string) {
		if raw, isSet := values[settingTemplates]; isSet {
			masks.Set(mask.Parse(raw))
		}
	})
	renderer := texttemplate.New(nil)
	useCase := newnote.NewCreateFromTemplate(vault, source, ids, entropy, masks.Get, renderer)
	a := s.NewAPI(api.Service)
	server.Handle(a, api.MethodListFields, makeListFieldsHandler(newnote.NewListFields(vault, source, entropy, masks.Get, renderer)))
	server.Handle(a, api.MethodCreateNote, makeCreateNoteHandler(useCase))
	// gomutants:disable-next-line RETURN_ERROR_NIL reason="api.Service and api.MethodCreateNote are valid compile-time constants."
	return a.Err()
}

// Mount registers the service on s. The vault is the one the host the process was launched for shows.
func Mount(s *server.Server) error {
	endpoint, err := hostcall.ReadEnv()
	if err != nil {
		return err
	}
	return mount(s, host.NewHost(endpoint).Files, clock.System{}, random.NewIDs(), random.NewEntropy())
}
