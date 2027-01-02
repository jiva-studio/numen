package supervision

import (
	"fmt"
	"io"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	domainlogs "github.com/jiva-studio/numen/libs/core/kernel/domain/logs"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
)

type outputRecorder struct {
	mu      sync.Mutex
	entries []domainlogs.Entry
}

func (r *outputRecorder) Record(entry domainlogs.Entry) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.entries = append(r.entries, entry)
}

func (r *outputRecorder) List() []domainlogs.Entry {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]domainlogs.Entry(nil), r.entries...)
}

func TestProcessOutputIsRecordedWithPluginID(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh")
	}
	cmd := exec.CommandContext(t.Context(), sh, "-c", "echo to-out; echo 'a pass failed' >&2")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	rec := &outputRecorder{}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		forwardOutput(stdout, rec.Record, "org.example.sync", domainlogs.LevelInfo, nil)
	}()
	go func() {
		defer wg.Done()
		forwardOutput(stderr, rec.Record, "org.example.sync", domainlogs.LevelWarning, nil)
	}()
	wg.Wait()
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	got := map[string]domainlogs.Level{}
	for _, entry := range rec.List() {
		if entry.Source != SourcePlugin || entry.Properties["plugin"] != strconv.Quote("org.example.sync") {
			t.Fatalf("entry = %+v", entry)
		}
		got[entry.Message] = entry.Level
	}
	if got["to-out"] != domainlogs.LevelInfo || got["a pass failed"] != domainlogs.LevelWarning || len(got) != 2 {
		t.Fatalf("recorded = %v", got)
	}
}

func TestOutputSkipsBlankLinesAndTruncatesOnlyTheOversizedLine(t *testing.T) {
	rec := &outputRecorder{}
	line := strings.Repeat("a", 8191)
	raw := "  \n" + line + "\n" + line + "tail\n" + "  valid \xff text  \nlast"
	forwardOutput(strings.NewReader(raw), rec.Record, "p", domainlogs.LevelInfo, nil)
	want := []string{line, line + "t... [truncated]", "valid � text", "last"}
	got := rec.List()
	if len(got) != len(want) {
		t.Fatalf("entries = %d, want %d", len(got), len(want))
	}
	for i, entry := range got {
		if entry.Message != want[i] {
			t.Errorf("line %d has %d bytes, want %d", i, len(entry.Message), len(want[i]))
		}
	}
}

func TestOutputSkipsLongWhitespaceAndEmitsSingleBytes(t *testing.T) {
	rec := &outputRecorder{}
	raw := strings.Repeat(" ", maxOutputLineBytes+1) + "\nx\n"
	forwardOutput(strings.NewReader(raw), rec.Record, "p", domainlogs.LevelInfo, nil)
	if got := rec.List(); len(got) != 1 || got[0].Message != "x" {
		t.Errorf("output = %+v, want only x", got)
	}
}

func TestOutputQueueCapacity(t *testing.T) {
	if outputQueueLines != 256 {
		t.Errorf("queue capacity = %d, want 256", outputQueueLines)
	}
}

func TestLongOutputLineIsTruncated(t *testing.T) {
	rec := &outputRecorder{}
	forwardOutput(strings.NewReader(strings.Repeat("x", 3*maxOutputLineBytes)+"\nnext\n"), rec.Record, "p", domainlogs.LevelInfo, nil)
	entries := rec.List()
	if len(entries) != 2 || len(entries[0].Message) > maxOutputLineBytes+32 || !strings.HasSuffix(entries[0].Message, "[truncated]") || entries[1].Message != "next" {
		t.Fatalf("entries = %d", len(entries))
	}
}

func TestSlowLogDoesNotBlockPluginOutput(t *testing.T) {
	release := make(chan struct{})
	reader, writer := io.Pipe()
	finished := make(chan struct{})
	go func() {
		forwardOutput(reader, func(domainlogs.Entry) { <-release }, "p", domainlogs.LevelInfo, nil)
		close(finished)
	}()
	for range 10 * outputQueueLines {
		if _, err := io.WriteString(writer, "line\n"); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	close(release)
	select {
	case <-finished:
	case <-time.After(10 * time.Second):
		t.Fatal("pump did not finish")
	}
}

func TestOutputLinesReachTheTailWhenNoLogIsSet(t *testing.T) {
	tail := newStderrTail(stderrTailLines, testsupport.NewClock().StartTimer)

	forwardOutput(strings.NewReader("loading model kestrel-small\nerror: model file kestrel-small.bin is missing\n"), nil, "p", domainlogs.LevelWarning, tail)

	got := getLinesWithin(t, tail, time.Hour, 10*time.Second)
	if want := []string{"loading model kestrel-small", "error: model file kestrel-small.bin is missing"}; !slices.Equal(got, want) {
		t.Fatalf("lines = %q, want %q", got, want)
	}
}

func TestOutputLinesReachTheTailWhenTheLogQueueIsFull(t *testing.T) {
	release := make(chan struct{})
	reader, writer := io.Pipe()
	tail := newStderrTail(stderrTailLines, testsupport.NewClock().StartTimer)
	finished := make(chan struct{})
	go func() {
		forwardOutput(reader, func(domainlogs.Entry) { <-release }, "p", domainlogs.LevelWarning, tail)
		close(finished)
	}()
	t.Cleanup(func() {
		if err := writer.Close(); err != nil {
			t.Error(err)
		}
		close(release)
		<-finished
	})
	var lines []string
	for index := 1; index <= 300; index++ {
		line := fmt.Sprintf("line-%03d", index)
		lines = append(lines, line)
		if _, err := io.WriteString(writer, line+"\n"); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	if got := getLinesWithin(t, tail, time.Hour, 10*time.Second); !slices.Equal(got, lines[290:]) {
		t.Fatalf("lines = %q, want %q", got, lines[290:])
	}
}
