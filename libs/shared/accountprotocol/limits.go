package accountprotocol

const (
	MaxLinkMessage   = 256 << 10
	MaxExportChunk   = 256 << 10
	LinkWaitMax      = 20
	MaxChainBytes    = 192 << 10
	MaxActiveDevices = 32
)

// The limits of an item of feedback, in bytes of UTF-8. MaxFeedbackRequest bounds the encoded request,
// MaxFeedbackPassage the question and the reply each, and MaxFeedbackLabel the topic, the model, the platform and the
// version of the app each.
const (
	MaxFeedbackRequest      = 256 << 10
	MaxFeedbackConversation = 192 << 10
	MaxFeedbackPassage      = 24 << 10
	MaxFeedbackComment      = 4 << 10
	MaxFeedbackLabel        = 128
)
