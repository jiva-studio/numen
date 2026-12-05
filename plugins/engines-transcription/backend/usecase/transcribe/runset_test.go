package transcribe

import "github.com/jiva-studio/numen/plugins/engines-transcription/backend/usecase/runs"

func newRunSet() RunSet {
	registry := runs.NewRegistry()
	return RunSet{Runs: registry, Shutdown: registry, Marks: registry, Locks: registry}
}
