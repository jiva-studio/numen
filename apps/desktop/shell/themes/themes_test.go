package themes

import (
	"bytes"
	"errors"
	"testing"
)

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) {
	return 0, errors.New("write failed")
}

func TestReport(t *testing.T) {
	t.Run("nil error writes nothing", func(t *testing.T) {
		var buf bytes.Buffer
		Report(nil, &buf)
		if buf.Len() != 0 {
			t.Errorf("got %q, want empty output", buf.String())
		}
	})

	t.Run("writes error with themes prefix", func(t *testing.T) {
		var buf bytes.Buffer
		Report(errors.New("permission denied"), &buf)
		if got, want := buf.String(), "themes: permission denied\n"; got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})

	t.Run("ignores write failure", func(t *testing.T) {
		Report(errors.New("permission denied"), failingWriter{})
	})
}
