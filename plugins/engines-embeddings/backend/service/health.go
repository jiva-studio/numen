package service

import (
	"context"
	"errors"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/model"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/sourcehealth"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/ports"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/usecase/serving"
)

func observeSource(ctx context.Context, reporter *sourcehealth.Reporter, err error) {
	failure, isPrecondition := errors.AsType[serving.PreconditionError](err)
	switch {
	case err == nil:
		reporter.Set(ctx, "", nil, nil)
	case isPrecondition:
		text, params := getHealthText(failure)
		reporter.Set(ctx, text, params, failure)
	}
}

func observeLimit(ctx context.Context, reporter *sourcehealth.Reporter, err error) {
	if limit, isLimit := errors.AsType[ports.LimitReachedError](err); isLimit {
		text, params := getHealthText(limit)
		reporter.Set(ctx, text, params, limit)
	}
}

func getHealthText(err error) (text string, params map[string]string) {
	if errors.Is(err, ports.ErrNoConnection) {
		return "health.noConnection", nil
	}
	if missing, isMissing := errors.AsType[model.NoProfileError](err); isMissing {
		return "health.noProfile", map[string]string{
			"model": missing.Model, "folder": missing.Folder, "models": strings.Join(missing.Models, ", "),
		}
	}
	if all, isAllFailed := errors.AsType[*connection.AllFailedError](err); isAllFailed {
		return getConnectionsText(all.Failures)
	}
	if stopped, isStopped := errors.AsType[*connection.StoppedError](err); isStopped {
		return getReasonKey(stopped.Code), map[string]string{"connections": stopped.ConnectionName}
	}
	return "health.modelUnavailable", nil
}

func getConnectionsText(failures []connection.Failure) (text string, params map[string]string) {
	names := make([]string, len(failures))
	text = "health.connectionsFailed"
	for i, one := range failures {
		names[i] = one.ConnectionName
		switch reason := getReasonKey(one.Code); {
		case i == 0:
			text = reason
		case text != reason:
			text = "health.connectionsFailed"
		}
	}
	return text, map[string]string{"connections": strings.Join(names, ", ")}
}

func getReasonKey(reason connection.Reason) string {
	switch reason {
	case connection.ReasonRejectedKey:
		return "health.connectionsFailed.rejectedKey"
	case connection.ReasonPaymentRequired:
		return "health.connectionsFailed.paymentRequired"
	case connection.ReasonRateLimited:
		return "health.connectionsFailed.rateLimited"
	case connection.ReasonInvalidRequest:
		return "health.connectionsFailed.invalidRequest"
	case connection.ReasonUnavailable, connection.ReasonModelDownloading, connection.ReasonModelDownloadFailed,
		connection.ReasonModelDownloadNetwork, connection.ReasonModelDownloadStorage, connection.ReasonModelDownloadNoSpace:
	}
	return "health.connectionsFailed.unavailable"
}
