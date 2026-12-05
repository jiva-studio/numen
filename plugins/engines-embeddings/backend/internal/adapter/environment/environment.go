// Package environment reads the variables that override the model and the runtime of the plugin.
package environment

import (
	"math"
	"os"
	"strconv"

	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/model"
)

// Variables are the variables of the process environment, read as they are when asked.
type Variables struct{}

// GetOverrides returns what the variables set for the model and the runtime.
func (Variables) GetOverrides() model.Overrides {
	return model.Overrides{
		Model:      os.Getenv("NUMEN_EMBEDDING_MODEL"),
		Repository: os.Getenv("NUMEN_EMBEDDING_REPO"),
		Dir:        os.Getenv("NUMEN_EMBEDDING_DIR"),
		File:       os.Getenv("NUMEN_EMBEDDING_FILE"),
		Pooling:    os.Getenv("NUMEN_EMBEDDING_POOLING"),
		Runtime:    os.Getenv("NUMEN_ONNX_RUNTIME"),
		Dimensions: parsePositiveInt(os.Getenv("NUMEN_EMBEDDING_DIMENSIONS")),
		MaxTokens:  parsePositiveInt(os.Getenv("NUMEN_EMBEDDING_MAX_TOKENS")),
		Threads:    parseThreads(os.Getenv("NUMEN_ONNX_THREADS")),
	}
}

func parsePositiveInt(val string) int {
	// gomutants:disable-next-line BRANCH_IF reason="empty string is rejected by strconv.Atoi"
	if val == "" {
		return 0
	}
	// gomutants:disable-next-line CONDITIONALS_BOUNDARY,INTEGER_DECREMENT reason="returning 0 for d == 0 matches the fallback return 0"
	if d, err := strconv.Atoi(val); err == nil && d > 0 && d <= math.MaxInt32 {
		return d
	}
	return 0
}

func parseThreads(val string) int {
	// gomutants:disable-next-line CONDITIONALS_BOUNDARY,INTEGER_DECREMENT reason="zero threads leaves the default 0 unchanged"
	if th, err := strconv.Atoi(val); err == nil && th > 0 {
		return th
	}
	return 0
}
