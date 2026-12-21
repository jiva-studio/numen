// Package transcript is what the Compute server heard in a recording. It is pure: no file, no server.
package transcript

// Cue is one stretch of speech: the words, and the milliseconds of the recording it spans.
type Cue struct {
	Text string
	From int
	To   int
}

// Recording is a recording as it is sent to the server: its bytes as they are in the vault and its MIME type.
type Recording struct {
	Content     []byte
	ContentType string
}
