package supervision

import (
	"bufio"
	"io"
	"strconv"
	"strings"
	"sync"

	domainlogs "github.com/jiva-studio/numen/libs/core/kernel/domain/logs"
)

const (
	// SourcePlugin marks a log entry that is a line a plugin process wrote to its output.
	SourcePlugin = "plugin"

	pluginProperty   = "plugin"
	durationProperty = "durationMs"

	maxOutputLineBytes = 8 * 1024
	outputQueueLines   = 256
)

func forwardOutput(out io.Reader, record func(domainlogs.Entry), pluginID string, level domainlogs.Level, tail *stderrTail) {
	if record == nil {
		readLines(out, tail.add)
		tail.finish()
		return
	}
	queue := make(chan string, outputQueueLines)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for line := range queue {
			record(domainlogs.Entry{
				Level: level, Source: SourcePlugin, Message: line,
				Properties: map[string]string{pluginProperty: strconv.Quote(pluginID)},
			})
		}
	}()
	readLines(out, func(line string) {
		// The tail takes the line before the queue: a full queue drops a log line, never a line of the tail.
		tail.add(line)
		select {
		case queue <- line:
		default:
		}
	})
	tail.finish()
	close(queue)
	<-done
}

func readLines(in io.Reader, emit func(string)) {
	reader := bufio.NewReaderSize(in, maxOutputLineBytes)
	for {
		chunk, prefix, err := reader.ReadLine()
		if len(chunk) > 0 {
			if line := cutLine(chunk, prefix); line != "" {
				emit(line)
			}
			for prefix && err == nil {
				_, prefix, err = reader.ReadLine()
			}
		}
		if err != nil {
			return
		}
	}
}

func cutLine(chunk []byte, truncated bool) string {
	line := strings.TrimSpace(strings.ToValidUTF8(string(chunk), "�"))
	if truncated && line != "" {
		line = strings.TrimRight(line, "�") + "... [truncated]"
	}
	return line
}

// OutputLog holds where the plugin host records its entries: the lines a plugin process writes to its output,
// the starts of plugins and the events delivered to them.
type OutputLog struct {
	outputMu sync.RWMutex
	record   func(domainlogs.Entry)
}

// Set sets where the entries are recorded. Without it they are dropped.
func (l *OutputLog) Set(record func(domainlogs.Entry)) {
	l.outputMu.Lock()
	defer l.outputMu.Unlock()
	l.record = record
}

func (l *OutputLog) get() func(domainlogs.Entry) {
	l.outputMu.RLock()
	defer l.outputMu.RUnlock()
	return l.record
}

// Record records the entry where Set pointed the log.
func (l *OutputLog) Record(entry domainlogs.Entry) {
	if record := l.get(); record != nil {
		record(entry)
	}
}
