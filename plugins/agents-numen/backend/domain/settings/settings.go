// Package settings holds the configuration of the agent: the limits of a task.
package settings

import "strconv"

// The keys of the settings Apply reads.
const (
	KeyTemperature = "temperature"
	KeyMaxTokens   = "maxTokens"
	KeyMaxSteps    = "maxSteps"
)

// Settings is the configuration at one moment.
type Settings struct {
	Temperature *float64
	MaxTokens   *int
	MaxSteps    int
}

// GetMaxTokens returns the answer length limit, zero where none is set.
func (s Settings) GetMaxTokens() int {
	if s.MaxTokens == nil {
		return 0
	}
	return *s.MaxTokens
}

// defaultMaxSteps is how many requests to the model one task may make while no limit is configured.
const defaultMaxSteps = 25

// GetMaxSteps returns how many requests to the model one task may make.
func (s Settings) GetMaxSteps() int {
	if s.MaxSteps <= 0 {
		return defaultMaxSteps
	}
	return s.MaxSteps
}

// Apply returns current with the limits of a task laid over it. A setting absent from the values keeps its current value.
func Apply(current Settings, values map[string]string) Settings {
	if text, ok := values[KeyTemperature]; ok && text != "" {
		if val, err := strconv.ParseFloat(text, 64); err == nil {
			current.Temperature = &val
		}
	}
	if text, ok := values[KeyMaxTokens]; ok && text != "" {
		if val, err := strconv.Atoi(text); err == nil {
			current.MaxTokens = &val
		}
	}
	if val, ok := readPositiveInt(values[KeyMaxSteps]); ok {
		current.MaxSteps = val
	}
	return current
}

func readPositiveInt(text string) (int, bool) {
	val, err := strconv.Atoi(text)
	return val, err == nil && val > 0
}
