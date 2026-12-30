package service

import (
	"context"
	"errors"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/speech"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/chatmodel"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/embedding"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/permission"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/chat"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/dictate"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/embed"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/limitnotice"
)

// pluginID is the id of this plugin, which the source of a profile starts with.
const pluginID = "md.numen.compute"

// provider answers llm.embed, llm.profile, llm.chat, llm.models, speech.dictate and connections.detected for a
// connection of Numen Compute. Only the texts and the messages of a call and the sound of a dictation leave this device.
type provider struct {
	embed      *embed.Embed
	chat       *chat.Chat
	dictate    *dictate.Dictate
	limits     *limitnotice.Notice
	server     func() string
	logFailure func(what string, err error)
}

func (p *provider) roles() connection.Provider {
	provider := speech.Provide(llm.Provide(nil, llm.Roles{
		Completer: nil, Chatter: p, Embedder: p, Reranker: nil, Profiler: p, Models: p, Reasoning: nil,
	}), p)
	provider[connection.OperationDetected] = connection.ServeDetected(detectConnections)
	return provider
}

// detectedName is the name of the one connection of Numen Compute every device has.
const detectedName = "Numen Compute"

func detectConnections(context.Context, connection.Call) ([]connection.DetectedConnection, error) {
	return []connection.DetectedConnection{{Name: detectedName, Fields: map[string]string{}, Path: ""}}, nil
}

// Chat asks the model the row names, or the default model where it names none, for the next turn. A failed turn is
// logged with its cause: the host learns only its reason.
func (p *provider) Chat(ctx context.Context, call connection.Call, request *llm.ChatRequest, send func(*llm.ChatFrame) error) (*llm.ChatFinish, error) {
	finish, err := p.chat.Chat(ctx, call.Options[llm.OptionModel], request, send)
	p.limits.Update(ctx, err)
	if err != nil {
		if ctx.Err() == nil {
			p.logFailure("chat with "+chatmodel.GetID(call.Options[llm.OptionModel]), err)
		}
		return nil, p.getFailure(ctx, err)
	}
	return finish, nil
}

// ListModels lists the chat models of the Compute server, the default model first. The bundled list, given before
// the person chose Numen Compute, is partial, so the host keeps none of it and asks again.
func (p *provider) ListModels(ctx context.Context, _ connection.Call, _ connection.OptionsQuery) (connection.ListedOptions, error) {
	listed, err := p.chat.ListModels(ctx)
	if err != nil {
		return connection.ListedOptions{}, p.getFailure(ctx, err)
	}
	options := make([]connection.Option, len(listed.Models))
	for i, one := range listed.Models {
		options[i] = connection.Option{Value: one.ID, Title: one.Title, Group: ""}
	}
	return connection.ListedOptions{Options: options, IsPartial: listed.IsBundled}, nil
}

// Embed asks the Compute server for one vector for each text.
func (p *provider) Embed(ctx context.Context, _ connection.Call, request *llm.EmbedRequest) (*llm.EmbedResult, error) {
	vectors, err := p.embed.EmbedTexts(ctx, request.GetTexts())
	if len(request.GetTexts()) > 0 {
		p.limits.Update(ctx, err)
	}
	if err != nil {
		return nil, p.getFailure(ctx, err)
	}
	result := &llm.EmbedResult{Vectors: make([]*llm.Vector, len(vectors))}
	for i, one := range vectors {
		result.Vectors[i] = &llm.Vector{Values: one}
	}
	return result, nil
}

// GetProfile returns the profile of the model of the Compute server, with the prefixes the model expects. The
// source names the address of the server, so vectors of another server are not mixed with these.
func (p *provider) GetProfile(_ context.Context, call connection.Call) (*llm.Profile, error) {
	model := p.embed.GetModel()
	return &llm.Profile{
		Model: model.Name, Source: pluginID + "/" + call.Type + " " + strings.TrimSuffix(p.server(), "/"), Pooling: model.Pooling,
		QueryPrefix: model.QueryPrefix, DocumentPrefix: model.DocumentPrefix,
		Width: checkedint.ClampInt32(model.Dimensions), MaxTokens: checkedint.ClampInt32(model.MaxTokens),
	}, nil
}

func (p *provider) getFailure(ctx context.Context, err error) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	if limit, isLimit := errors.AsType[session.LimitReachedError](err); isLimit {
		return connection.NewTryNextError(connection.ReasonRateLimited, p.embed.GetWaitUntil(limit.Until))
	}
	if limited, isLimited := errors.AsType[session.SignInLimitedError](err); isLimited {
		return connection.NewTryNextError(connection.ReasonRateLimited, limited.RetryAfter)
	}
	if errors.Is(err, session.ErrModelNotInPlan) {
		return connection.NewStopError(connection.ReasonPaymentRequired)
	}
	for _, stop := range []error{session.ErrUpdateRequired, session.ErrInsecureAddress, embedding.ErrModelChanged} {
		if errors.Is(err, stop) {
			return connection.NewStopError(connection.ReasonInvalidRequest)
		}
	}
	for _, unavailable := range []error{permission.ErrNotAllowed, session.ErrUnreachable, session.ErrUnauthenticated, session.ErrNoIdentity} {
		if errors.Is(err, unavailable) {
			return connection.NewTryNextError(connection.ReasonUnavailable, 0)
		}
	}
	return connection.NewStopError(connection.ReasonUnavailable)
}
