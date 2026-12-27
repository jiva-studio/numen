package hosttest_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
)

func TestReadRangeReadsTheBytesFromStartAsTextWithTheFileStat(t *testing.T) {
	v := hosttest.New("Geology")
	v.WriteFile("Rocks/Slate.md", "Slate splits into thin sheets.\n")

	got, err := v.ReadRange(t.Context(), "Rocks/Slate.md", 6, 6)
	if err != nil {
		t.Fatal(err)
	}

	if got.Text != "splits" || got.Start != 6 {
		t.Errorf("the range is %+v, want splits from 6", got)
	}
	if stat := statOf(t, v, "Rocks/Slate.md"); got.Stat.Size != stat.Size || !got.Stat.ModTime.Equal(stat.ModTime) {
		t.Errorf("the range has the stat %+v, want the stat of the file, %+v", got.Stat, stat)
	}
}

func TestReadRangeSnapsStartForwardAndEndsOnAWholeCharacter(t *testing.T) {
	v := hosttest.New("Geology")
	// "ab" is bytes 0 and 1, "é" bytes 2 and 3, "cd" bytes 4 and 5.
	v.WriteFile("Rocks/Gneiss.txt", "abécd")

	inside, err := v.ReadRange(t.Context(), "Rocks/Gneiss.txt", 3, 10)
	if err != nil {
		t.Fatal(err)
	}
	if inside.Text != "cd" || inside.Start != 4 {
		t.Errorf("a range from the middle of é is %+v, want cd from 4", inside)
	}

	cut, err := v.ReadRange(t.Context(), "Rocks/Gneiss.txt", 0, 3)
	if err != nil {
		t.Fatal(err)
	}
	if cut.Text != "ab" || cut.Start != 0 {
		t.Errorf("a range ending in the middle of é is %+v, want ab from 0", cut)
	}
}

func TestReadRangeOfZeroOrOverMaxReads16000Bytes(t *testing.T) {
	v := hosttest.New("Geology")
	v.WriteFile("Rocks/Sandstone.txt", strings.Repeat("s", 20000))

	for _, length := range []int{0, 50000} {
		got, err := v.ReadRange(t.Context(), "Rocks/Sandstone.txt", 0, length)
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Text) != 16000 {
			t.Errorf("a range of %d read %d bytes, want 16000", length, len(got.Text))
		}
	}
	tail, err := v.ReadRange(t.Context(), "Rocks/Sandstone.txt", 19990, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(tail.Text) != 10 || tail.Start != 19990 {
		t.Errorf("a range past the end is %d bytes from %d, want 10 bytes from 19990", len(tail.Text), tail.Start)
	}
}

func TestReadRangeOfBytesThatAreNotUTF8IsNotText(t *testing.T) {
	v := hosttest.New("Geology")
	v.WriteFile("Rocks/Core.bin", "CORE\xff\xfe\xfd\xfc")

	_, err := v.ReadRange(t.Context(), "Rocks/Core.bin", 0, 100)

	if !errors.Is(err, host.ErrNotText) {
		t.Errorf("a range of binary bytes returned %v, want ErrNotText", err)
	}
}

func TestReadRangeOfAFolderOrAMissingFileIsNotExist(t *testing.T) {
	v := hosttest.New("Geology")
	v.WriteFile("Rocks/Slate.md", "Slate.\n")

	for _, target := range []string{"Rocks", "Rocks/Chalk.md"} {
		if _, err := v.ReadRange(t.Context(), target, 0, 100); !errors.Is(err, host.ErrNotExist) {
			t.Errorf("a range of %s returned %v, want ErrNotExist", target, err)
		}
	}
}
