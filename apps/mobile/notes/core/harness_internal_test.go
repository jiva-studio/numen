package core

import (
	"bytes"
	"io"
	"os"
	"testing"
)

func startIn(t *testing.T, core *Core, dir string) int {
	t.Helper()
	keepEnvironment(t)
	port, err := core.Start(dir)
	if err != nil {
		t.Fatalf("starting: %v", err)
	}
	t.Cleanup(func() {
		if err := core.Stop(); err != nil {
			t.Error(err)
		}
	})
	return port
}

func keepEnvironment(t *testing.T) {
	t.Helper()
	for _, named := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME"} {
		t.Setenv(named, os.Getenv(named))
	}
}

func captureStderr(t *testing.T) func() string {
	t.Helper()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	previous := os.Stderr
	os.Stderr = writer
	var collected bytes.Buffer
	isDone := make(chan struct{})
	go func() {
		if _, err := io.Copy(&collected, reader); err != nil {
			t.Error(err)
		}
		close(isDone)
	}()
	return func() string {
		os.Stderr = previous
		if err := writer.Close(); err != nil {
			t.Error(err)
		}
		<-isDone
		if err := reader.Close(); err != nil {
			t.Error(err)
		}
		return collected.String()
	}
}
