package service

import (
	"context"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/model"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/sourcehealth"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/ports"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/usecase/serving"
)

// maxHealthText is the longest text the host takes for an item.
const maxHealthText = 120

func observeSource(ctx context.Context, reporter *sourcehealth.Reporter, err error) {
	failure, isPrecondition := errors.AsType[serving.PreconditionError](err)
	switch {
	case err == nil:
		reporter.Set(ctx, "", nil)
	case isPrecondition:
		text, params := getHealthText(failure)
		reporter.Set(ctx, text, params)
	}
}

// getHealthText returns the key of what the health item says about the failure, and its params. A failure with no key is
// said in its own words.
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
		reasons := make([]string, len(all.Failures))
		for i, one := range all.Failures {
			reasons[i] = one.ConnectionName + ": " + one.Reason
		}
		return "health.connectionsFailed", map[string]string{"reasons": strings.Join(reasons, "; ")}
	}
	if stopped, isStopped := errors.AsType[*connection.StoppedError](err); isStopped {
		return "health.connectionStopped", map[string]string{"connection": stopped.ConnectionName, "reason": stopped.Reason}
	}
	return formatHealthText(err.Error()), nil
}

func formatHealthText(message string) string {
	if message == "" {
		return ""
	}
	first, size := utf8.DecodeRuneInString(message)
	text := string(unicode.ToUpper(first)) + message[size:]
	if runes := []rune(text); len(runes) > maxHealthText {
		text = string(runes[:maxHealthText-1]) + "…"
	}
	return text
}
