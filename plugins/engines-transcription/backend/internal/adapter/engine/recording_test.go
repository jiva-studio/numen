package engine

import (
	"context"
	"encoding/binary"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/domain/settings"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/internal/adapter/engine/ortraw"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/internal/adapter/engine/segmenter"
)

func makeWavBytes(rate, channels int, samples []int16) []byte {
	var body []byte
	for _, s := range samples {
		body = binary.LittleEndian.AppendUint16(body, uint16(int(s)&0xffff))
	}
	out := []byte("RIFF")
	out = binary.LittleEndian.AppendUint32(out, checkedint.ClampUint32(36+len(body)))
	out = append(out, "WAVEfmt "...)
	out = binary.LittleEndian.AppendUint32(out, 16)
	out = binary.LittleEndian.AppendUint16(out, 1)
	out = binary.LittleEndian.AppendUint16(out, uint16(channels&0xffff))
	out = binary.LittleEndian.AppendUint32(out, checkedint.ClampUint32(rate))
	out = binary.LittleEndian.AppendUint32(out, checkedint.ClampUint32(rate*channels*2))
	out = binary.LittleEndian.AppendUint16(out, uint16(channels*2&0xffff))
	out = binary.LittleEndian.AppendUint16(out, 16)
	out = append(out, "data"...)
	out = binary.LittleEndian.AppendUint32(out, checkedint.ClampUint32(len(body)))
	return append(out, body...)
}

func TestTranscriberOpenAndGetSegments(t *testing.T) {
	tr := &Transcriber{runner: ortraw.NewRunner()}
	tr.cutter = segmenter.New(nil, settings.SegmenterModel{}, &tr.mu, tr.runner)

	// Invalid bytes fail Open.
	if _, err := tr.Open(t.Context(), []byte("not wav")); err == nil {
		t.Fatal("Open(invalid) succeeded, want error")
	}

	// Valid WAV opens with duration.
	wav := makeWavBytes(16000, 1, make([]int16, 1600))
	recIface, err := tr.Open(t.Context(), wav)
	if err != nil {
		t.Fatalf("Open(wav): %v", err)
	}
	if got := recIface.GetDuration(); got != 100 {
		t.Errorf("GetDuration() = %d, want 100", got)
	}

	// Pre-populated segments exercise GetSegments filtering and count limit.
	rec, ok := recIface.(*recording)
	if !ok {
		t.Fatal("expected *recording")
	}
	rec.segments = []Audio{
		{From: 0, To: 500},
		{From: 1000, To: 2000},
		{From: 3000, To: 4000},
	}
	rec.isCut = true

	gotAll, err := rec.GetSegments(t.Context(), 1000, 0)
	if err != nil || len(gotAll) != 2 || gotAll[0].From != 1000 || gotAll[1].From != 3000 {
		t.Errorf("GetSegments(1000, 0) = %+v, %v", gotAll, err)
	}
	gotOne, err := rec.GetSegments(t.Context(), 0, 1)
	if err != nil || len(gotOne) != 1 || gotOne[0].From != 0 {
		t.Errorf("GetSegments(0, 1) = %+v, %v", gotOne, err)
	}
	if err := rec.Close(); err != nil {
		t.Errorf("Close = %v", err)
	}

	// Uncut recording error paths: bad audio in sound.Read, canceled context in resample, cutter error.
	badRec := &recording{cutter: tr.cutter, workers: tr.workers, raw: []byte("corrupt")}
	if _, err := badRec.GetSegments(t.Context(), 0, 0); err == nil {
		t.Error("cut(corrupt) succeeded, want error")
	}

	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	wav8k := makeWavBytes(8000, 1, make([]int16, 800))
	cancelRec := &recording{cutter: tr.cutter, workers: tr.workers, raw: wav8k}
	if _, err := cancelRec.GetSegments(canceled, 0, 0); !errors.Is(err, context.Canceled) {
		t.Errorf("cut(canceled) = %v, want context.Canceled", err)
	}

	cutFailRec := &recording{cutter: tr.cutter, workers: tr.workers, raw: wav}
	if _, err := cutFailRec.GetSegments(t.Context(), 0, 0); err == nil {
		t.Error("cut without ORT succeeded, want error")
	}
}
