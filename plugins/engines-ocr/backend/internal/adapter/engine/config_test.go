package engine

import (
	"runtime"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/onnx"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/domain/settings"
)

func TestAnUnresolvedProfileConsumesTheFallbackCounts(t *testing.T) {
	cfg := settings.NewDefaultConfig()
	if got, want := getThreads(cfg), min(settings.FallbackThreads, onnx.GetDefaultThreads()); got != want {
		t.Errorf("the recognizer takes %d threads, want %d", got, want)
	}
}

func TestAnUnresolvedProfileConsumesFourOfEach(t *testing.T) {
	previous := runtime.GOMAXPROCS(8)
	t.Cleanup(func() { runtime.GOMAXPROCS(previous) })

	cfg := settings.NewDefaultConfig()
	if got := getThreads(cfg); got != 4 {
		t.Errorf("the recognizer takes %d threads, want 4", got)
	}
}

func TestAFallbackThreadCountStaysWithinTheCoresThereAre(t *testing.T) {
	previous := runtime.GOMAXPROCS(2)
	t.Cleanup(func() { runtime.GOMAXPROCS(previous) })

	if got := getThreads(settings.NewDefaultConfig()); got != 2 {
		t.Errorf("the recognizer takes %d threads on two cores, want 2", got)
	}
}

func TestOneThreadAndOneJobAreCountsToo(t *testing.T) {
	previous := runtime.GOMAXPROCS(4)
	t.Cleanup(func() { runtime.GOMAXPROCS(previous) })

	cfg := settings.NewDefaultConfig()
	cfg.Compute = settings.Compute{Threads: 6, Jobs: 3}
	cfg.Recognize.Threads, cfg.Recognize.Jobs = 1, 1
	if got := getThreads(cfg); got != 1 {
		t.Errorf("an explicit one thread gave %d", got)
	}

	cfg.Recognize = settings.RecognizerModel{}
	cfg.Compute = settings.Compute{Threads: 1, Jobs: 1}
	if got := getThreads(cfg); got != 1 {
		t.Errorf("a profile of one thread gave %d", got)
	}
}
