package service

import (
	"context"
	"image"

	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/domain/settings"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/internal/adapter/engine"
)

// recognizedText is what the recognizer double reads on every page.
const recognizedText = "Regenerative braking recovers kinetic energy, " +
	"a flywheel keeps it in a rotor spinning in a vacuum, " +
	"and pumped storage lifts water to an upper reservoir."

// fixedRecognizer reads recognizedText on every page as one block and loads no model.
type fixedRecognizer struct{}

func (fixedRecognizer) GetRecognitionModel() engine.Model {
	return engine.Model{Layout: "test", Recognizer: "test", DPI: 72, From: "test"}
}

func (fixedRecognizer) Recognize(ctx context.Context, page image.Image) ([]engine.Block, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	bounds := page.Bounds()
	rect := image.Rect(
		bounds.Min.X+bounds.Dx()/10, bounds.Min.Y+bounds.Dy()/10,
		bounds.Max.X-bounds.Dx()/10, bounds.Min.Y+bounds.Dy()/5,
	)
	return []engine.Block{{
		Label:     settings.LabelText,
		Text:      recognizedText,
		IsHeading: false,
		Depth:     0,
		Boxes:     []engine.Box{{Rect: rect, Range: engine.ByteRange{Start: 0, End: len(recognizedText)}}},
	}}, nil
}

func (fixedRecognizer) Close() error { return nil }
