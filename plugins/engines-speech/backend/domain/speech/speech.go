// Package speech is what the recognizer returns for a sound.
package speech

// SampleRate is the rate of the sound the recognizer reads, in samples a second.
const SampleRate = 16000

// Phrase is a part of the text of a dictation. The text of a phrase that is not final is replaced by the next phrase.
// OpenText is the text after a final phrase, which the next phrase replaces.
type Phrase struct {
	Text     string
	IsFinal  bool
	OpenText string
}

// Piece is the text of one stretch of a recording. From and To are the milliseconds its words span, and End is the
// millisecond the next piece starts at.
type Piece struct {
	Text string
	From int
	To   int
	End  int
}
