//go:build numen_debug

package service

import (
	"os"
	"strconv"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/mockembedder"
)

// The variables the end-to-end tests set for the hooks of the mock model.
const (
	envMockLog      = "NUMEN_TEST_MOCK_EMBED_LOG"
	envMockHoldFile = "NUMEN_TEST_MOCK_EMBED_HOLD_FILE"
	envMockOpenHold = "NUMEN_TEST_MOCK_OPEN_HOLD_MS"
)

// chooseLocalModel returns the mock model while the host runs the plugin on mock engines, and the model it is
// given otherwise. The mock appends the texts it is given to the file envMockLog names, holds every call while the
// file envMockHoldFile names exists, and takes as many milliseconds to open as envMockOpenHold names.
func chooseLocalModel(normal localModel) localModel {
	if !hostcall.IsMockRun() {
		return normal
	}
	opener := mockembedder.Opener{
		LogPath: os.Getenv(envMockLog), HoldFile: os.Getenv(envMockHoldFile), OpenHold: getOpenHold(os.Getenv(envMockOpenHold)),
	}
	return localModel{catalog: mockembedder.Catalog{}, open: opener.Open}
}

func getOpenHold(milliseconds string) time.Duration {
	held, err := strconv.Atoi(milliseconds)
	if err != nil || held <= 0 {
		return 0
	}
	return time.Duration(held) * time.Millisecond
}
