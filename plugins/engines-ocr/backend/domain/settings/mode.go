package settings

// RecognizeMode controls automatic recognition of files named by the feed.
type RecognizeMode string

const (
	ModeOff             RecognizeMode = "off"
	ModeWhenNoTextLayer RecognizeMode = "whenNoTextLayer"
	ModeAlways          RecognizeMode = "always"
)

const SettingRecognizeMode = "recognizeMode"

func ParseRecognizeMode(values map[string]string) RecognizeMode {
	mode := RecognizeMode(values[SettingRecognizeMode])
	switch mode {
	case ModeWhenNoTextLayer, ModeAlways:
		return mode
	default:
		return ModeOff
	}
}
