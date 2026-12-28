package tinyasr

import (
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/domain/speech"
)

func TestTheLibraryIsInTheFolderNextToThatOfTheProgram(t *testing.T) {
	got := GetLibraryPath(filepath.Join("plugins", "speech", "bin", "engines-speech"))
	if want := filepath.Join("plugins", "speech", "library", runtime.GOOS+"_"+runtime.GOARCH); filepath.Dir(got) != want {
		t.Errorf("the library is looked up at %s, want it in %s", got, want)
	}
}

func TestTheWordsOfOnePushAreOnePhrase(t *testing.T) {
	say := func(text string) []word { return []word{{Text: text, Start: 0, End: 0, IsJoined: false}} }
	for name, one := range map[string]struct {
		events []event
		want   []speech.Phrase
	}{
		"nothing new": {nil, nil},
		"open words": {
			[]event{{Final: nil, Open: say("the")}, {Final: nil, Open: say("heron")}},
			[]speech.Phrase{{Text: "heron", IsFinal: false, OpenText: ""}},
		},
		"a sentence that ends while the next one is heard": {
			[]event{{Final: say("Nests."), Open: nil}, {Final: nil, Open: say("in")}},
			[]speech.Phrase{{Text: "Nests.", IsFinal: true, OpenText: "in"}},
		},
		"two sentences that end at once": {
			[]event{{Final: say("Nests."), Open: nil}, {Final: say("Sleeps."), Open: nil}},
			[]speech.Phrase{{Text: "Nests. Sleeps.", IsFinal: true, OpenText: ""}},
		},
	} {
		if got := getPhrases(one.events); !slices.Equal(got, one.want) {
			t.Errorf("%s: %+v, want %+v", name, got, one.want)
		}
	}
}
