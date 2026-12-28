package tinyasr_test

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/domain/speech"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/internal/adapter/recordingsound"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/internal/adapter/tinyasr"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/ports"
)

// envRequired, when set, fails the tests of the native library where it or the models are not built.
const envRequired = "NUMEN_SPEECH_NATIVE_REQUIRED"

const spokenText = "учёные говорят что взрыв вызванный столкновением был очень мощным"

func getRoot() string { return filepath.Join("..", "..", "..", "..") }

func openModel(t *testing.T) ports.Recognizer {
	t.Helper()
	engine := tinyasr.NewEngine(tinyasr.GetLibraryPath(filepath.Join(getRoot(), "bin", "engines-speech")))
	recognizer, detector := filepath.Join(getRoot(), "native", "models", "en-ru-uk.tzf"), filepath.Join(getRoot(), "native", "models", "silero_vad.onnx")
	_, err := os.Stat(recognizer)
	if !engine.IsAvailable() || err != nil {
		if os.Getenv(envRequired) != "" {
			t.Fatalf("the library is there: %v, the model: %v", engine.IsAvailable(), err)
		}
		t.Skip("native/build.sh and native/fetch-models.sh make the library and the models")
	}
	model, err := engine.Open(recognizer, detector)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := model.Close(); err != nil {
			t.Error(err)
		}
	})
	return model
}

func readClip(t *testing.T, name string) []float32 {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(getRoot(), "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	recording, err := recordingsound.Open(raw)
	if err != nil {
		t.Fatal(err)
	}
	var sound []float32
	for {
		block, err := recording.Read()
		if err != nil {
			return sound
		}
		sound = append(sound, block...)
	}
}

func normalize(text string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return strings.ContainsRune(" ,.!?…-", r) }), " ")
}

func TestADictationIsRecognizedWhileItIsSpoken(t *testing.T) {
	live, err := openModel(t).OpenLive("ru")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := live.Close(); err != nil {
			t.Error(err)
		}
	}()
	var final []string
	hasOpen := false
	read := func(phrases []speech.Phrase, err error) {
		if err != nil {
			t.Fatal(err)
		}
		for _, phrase := range phrases {
			hasOpen = hasOpen || !phrase.IsFinal && phrase.Text != ""
			if phrase.IsFinal {
				final = append(final, phrase.Text)
			}
		}
	}
	for part := range slices.Chunk(readClip(t, "scientists.flac"), speech.SampleRate/10) {
		read(live.Push(part))
	}
	read(live.Finish())
	if got := normalize(strings.Join(final, " ")); got != spokenText || !hasOpen {
		t.Errorf("the dictation is %q, open text shown: %v, want %q", got, hasOpen, spokenText)
	}
}

func TestARecordingIsRecognizedPieceByPieceFromEveryContainer(t *testing.T) {
	model := openModel(t)
	for _, name := range []string{"scientists.flac", "scientists.mp3", "scientists.m4a"} {
		file, err := model.OpenFile("ru")
		if err != nil {
			t.Fatal(err)
		}
		sound := readClip(t, name)
		if err := file.Push(sound); err != nil {
			t.Fatal(err)
		}
		if err := file.Finish(); err != nil {
			t.Fatal(err)
		}
		var words []string
		reached, length := 0, len(sound)*1000/speech.SampleRate
		for {
			piece, isRead, err := file.ReadPiece()
			if err != nil {
				t.Fatal(err)
			}
			if !isRead {
				break
			}
			if piece.From < reached || piece.To < piece.From || piece.End < piece.From || piece.To > length+100 {
				t.Errorf("%s: the piece %+v is out of its place after %d of %d ms", name, piece, reached, length)
			}
			reached = piece.End
			words = append(words, piece.Text)
		}
		if got := normalize(strings.Join(words, " ")); got != spokenText {
			t.Errorf("%s is %q, want %q", name, got, spokenText)
		}
		if err := file.Close(); err != nil {
			t.Error(err)
		}
	}
}

func TestALanguageTheModelDoesNotHaveIsAnError(t *testing.T) {
	model := openModel(t)
	if _, err := model.OpenLive("de"); err == nil {
		t.Error("a dictation was opened in a language of another model")
	}
	if _, err := model.OpenFile("de"); err == nil {
		t.Error("a recording was opened in a language of another model")
	}
}

func TestALibraryThatIsNotThereIsNotAvailable(t *testing.T) {
	engine := tinyasr.NewEngine(filepath.Join(t.TempDir(), "libnumen_speech.so"))
	if engine.IsAvailable() {
		t.Error("the library is said to be there")
	}
	if _, err := engine.Open("model", "detector"); err == nil {
		t.Error("a model was opened without the library")
	}
}

func TestTheLibraryIsLookedUpBesideTheFolderOfTheProgram(t *testing.T) {
	got := tinyasr.GetLibraryPath(filepath.Join("plugins", "speech", "bin", "engines-speech"))
	if want := filepath.Join("plugins", "speech", "library", runtime.GOOS+"_"+runtime.GOARCH); filepath.Dir(got) != want {
		t.Errorf("the library is looked up at %s, want it in %s", got, want)
	}
}
