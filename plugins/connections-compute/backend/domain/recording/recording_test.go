package recording_test

import (
	"encoding/binary"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/recording"
)

// buildWAV returns a mono 16-bit WAV file of 16 kHz that lasts the duration, with a LIST chunk before fmt.
func buildWAV(duration time.Duration) []byte {
	const byteRate = 32000
	data := make([]byte, int(duration.Seconds()*byteRate))
	wav := []byte("RIFF\x00\x00\x00\x00WAVE")
	wav = append(wav, "LIST"...)
	wav = binary.LittleEndian.AppendUint32(wav, 3)
	wav = append(wav, "abc\x00"...)
	wav = append(wav, "fmt "...)
	wav = binary.LittleEndian.AppendUint32(wav, 16)
	wav = binary.LittleEndian.AppendUint16(wav, 1)
	wav = binary.LittleEndian.AppendUint16(wav, 1)
	wav = binary.LittleEndian.AppendUint32(wav, 16000)
	wav = binary.LittleEndian.AppendUint32(wav, byteRate)
	wav = binary.LittleEndian.AppendUint16(wav, 2)
	wav = binary.LittleEndian.AppendUint16(wav, 16)
	wav = append(wav, "data"...)
	wav = binary.LittleEndian.AppendUint32(wav, checkedint.ClampUint32(len(data)))
	return append(wav, data...)
}

func TestGetDurationReadsTheByteRateAndTheData(t *testing.T) {
	got, err := recording.GetDuration(buildWAV(1500 * time.Millisecond))

	if err != nil || got != 1500*time.Millisecond {
		t.Errorf("duration = %s, %v, want 1.5s", got, err)
	}
}

func TestGetDurationRefusesWhatIsNoWAVFile(t *testing.T) {
	for name, audio := range map[string][]byte{
		"empty":   nil,
		"mp4":     []byte("\x00\x00\x00\x18ftypmp42\x00\x00\x00\x00"),
		"no fmt":  []byte("RIFF\x00\x00\x00\x00WAVEdata\x04\x00\x00\x00abcd"),
		"cut off": buildWAV(time.Second)[:20],
	} {
		if _, err := recording.GetDuration(audio); !errors.Is(err, recording.ErrNotWAV) {
			t.Errorf("%s: err = %v, want ErrNotWAV", name, err)
		}
	}
}

func TestCheckLengthRefusesARecordingOverTheLimit(t *testing.T) {
	wav := buildWAV(2 * time.Second)

	if err := recording.CheckLength(wav, time.Second); !errors.Is(err, recording.ErrTooLong) {
		t.Errorf("two seconds under a limit of one gave %v, want ErrTooLong", err)
	}
	if err := recording.CheckLength(wav, 2*time.Second); err != nil {
		t.Errorf("two seconds under a limit of two gave %v", err)
	}
	if err := recording.CheckLength(wav, 0); err != nil {
		t.Errorf("no limit gave %v", err)
	}
}
