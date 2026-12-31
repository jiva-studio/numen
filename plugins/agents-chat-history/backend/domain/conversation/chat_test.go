package conversation

import "testing"

func TestReferenceHasMessageChecksBothMessages(t *testing.T) {
	ref := Reference{QuestionID: "question", AnswerID: "answer"}
	for _, test := range []struct {
		name string
		id   string
		want bool
	}{
		{"question", "question", true},
		{"answer", "answer", true},
		{"unknown", "other", false},
		{"empty", "", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := ref.HasMessage(test.id); got != test.want {
				t.Errorf("HasMessage(%q) = %t, want %t", test.id, got, test.want)
			}
		})
	}
}

func TestTurnGetSequenceForPendingAndFinishedTurns(t *testing.T) {
	for _, test := range []struct {
		name   string
		status string
		want   uint64
	}{
		{"pending", Pending, 0},
		{"completed", Completed, 1},
		{"failed", Failed, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := (Turn{Status: test.status}).GetSequence(); got != test.want {
				t.Errorf("GetSequence() = %d, want %d", got, test.want)
			}
		})
	}
}

func TestIsIDChecksLengthHyphensAndHex(t *testing.T) {
	const valid = "01234567-89ab-cdef-0123-456789abcdef"
	for _, test := range []struct {
		name string
		id   string
		want bool
	}{
		{"valid", valid, true},
		{"empty", "", false},
		{"short", valid[:35], false},
		{"long", valid + "0", false},
		{"wrong first separator", "01234567_89ab-cdef-0123-456789abcdef", false},
		{"wrong later separator", "01234567-89ab_cdef-0123-456789abcdef", false},
		{"character before zero", "01234567-89ab-cdef-0123-456789abcde/", false},
		{"character after nine", "01234567-89ab-cdef-0123-456789abcde:", false},
		{"character after f", "01234567-89ab-cdef-0123-456789abcdeg", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := IsID(test.id); got != test.want {
				t.Errorf("IsID(%q) = %t, want %t", test.id, got, test.want)
			}
		})
	}
}
