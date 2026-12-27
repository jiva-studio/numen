package plugins

import "testing"

const mediaViewerPlugin = "views-media-viewer"

func TestSavedRecordingIsAFileInTheVault(t *testing.T) {
	c := startCore(t, nil, map[string]map[string]any{mediaViewerPlugin: nil})
	recording := map[string]any{
		"vaultId":   c.getVaultState(t).ID,
		"folder":    "Talks",
		"startedAt": "2026-11-19T14:00:00.000Z",
		"mediaType": "audio/mp4",
		"content":   []byte("final audio"),
	}

	// The second call is the retry of a page that did not receive the answer of the first.
	for range 2 {
		var saved struct {
			Path string `json:"path"`
		}
		if err := c.call(t.Context(), "md.numen.views.media.viewer/SaveRecording", recording, &saved); err != nil {
			t.Fatal(err)
		}
		if want := "Talks/Recording 2026-11-19 14-00-00.000.m4a"; saved.Path != want {
			t.Fatalf("SaveRecording returned the path %q, want %q", saved.Path, want)
		}
		if got := readNote(t, c, saved.Path); got != "final audio" {
			t.Errorf("the file holds %q, want the recorded audio", got)
		}
	}
}
