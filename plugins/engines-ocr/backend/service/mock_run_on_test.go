//go:build numen_debug

package service

import (
	"context"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/domain/settings"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/internal/adapter/engine"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/usecase/engines"
)

func TestAMockRunOpensTheMockRecognizer(t *testing.T) {
	t.Setenv(hostcall.RunModeEnv, hostcall.RunModeMock)
	normal := func(context.Context, settings.Config) (engines.Recognizer, error) {
		t.Fatal("the normal opener ran in a mock run")
		return nil, nil
	}

	opened, err := chooseOpener(normal)(t.Context(), settings.NewDefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	if _, isMockRecognizer := opened.(engine.MockRecognizer); !isMockRecognizer {
		t.Fatalf("opened %T, want the mock", opened)
	}
}

func TestANormalRunOpensTheRealRecognizer(t *testing.T) {
	t.Setenv(hostcall.RunModeEnv, "")
	opened := false
	normal := func(context.Context, settings.Config) (engines.Recognizer, error) {
		opened = true
		return engine.MockRecognizer{}, nil
	}

	if _, err := chooseOpener(normal)(t.Context(), settings.NewDefaultConfig()); err != nil || !opened {
		t.Fatalf("the normal opener ran = %v, error %v", opened, err)
	}
}
