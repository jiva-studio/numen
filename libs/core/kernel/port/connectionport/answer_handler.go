package connectionport

// AnswerHandler receives the connection of every call a provider answered.
type AnswerHandler interface {
	HandleAnswer(connectionID string)
}
