package plugins

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

const windowToolsPlugin = "agents-tools-window"

func TestFocusedNoteIsSentToTheWindow(t *testing.T) {
	c, a := startAgent(t, windowToolsPlugin, map[string]string{"Beds.md": "Rows of beans.\n", "Coast.md": "The tide.\n"})
	focus := c.openStream(t, "numen.v1.WorkspaceService/WatchFocus")

	a.callTool(t, "note_focus", arguments{"path": "Coast.md"}, &struct{}{})

	for {
		var message struct {
			Path string `json:"path"`
		}
		if err := readStreamMessage(focus, &message); err != nil {
			t.Fatalf("the window received no note to show: %v", err)
		}
		// An empty message only keeps the stream open.
		if message.Path == "" {
			continue
		}
		if message.Path != "Coast.md" {
			t.Errorf("the window received %q, want Coast.md", message.Path)
		}
		return
	}
}

func TestActivatingATabThatIsNotOpenIsAToolError(t *testing.T) {
	c, a := startAgent(t, windowToolsPlugin, map[string]string{"Beds.md": "Rows of beans.\n"})
	open := map[string]any{
		"tabs":     []map[string]string{{"id": "tab-1", "kind": "note", "path": "Beds.md", "title": "Beds"}},
		"activeId": "tab-1",
	}
	if err := c.call(t.Context(), "numen.v1.WorkspaceService/WriteOpenTabs", open, &struct{}{}); err != nil {
		t.Fatal(err)
	}

	message := a.callToolForError(t, "window_tab_activate", arguments{"tabId": "tab-9"})

	if want := `no open tab has id "tab-9"`; !strings.Contains(message, want) {
		t.Errorf("window_tab_activate returned the error %q, want %q", message, want)
	}
}

// openStream returns the messages of a Connect stream, which ends after startLimit. The core answers with the first
// message, so a stream that is returned is already subscribed.
func (c *core) openStream(t *testing.T, method string) io.Reader {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), startLimit)
	t.Cleanup(cancel)
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://numen/"+method, bytes.NewReader([]byte("\x00\x00\x00\x00\x02{}")))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/connect+json")
	response, err := c.client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := response.Body.Close(); err != nil {
			t.Error(err)
		}
	})
	return response.Body
}

func readStreamMessage(stream io.Reader, message any) error {
	// A message of a Connect stream is a byte of flags, the length and the JSON.
	var head struct {
		Flags  uint8
		Length uint32
	}
	if err := binary.Read(stream, binary.BigEndian, &head); err != nil {
		return err
	}
	raw := make([]byte, head.Length)
	if _, err := io.ReadFull(stream, raw); err != nil {
		return err
	}
	return json.Unmarshal(raw, message)
}
