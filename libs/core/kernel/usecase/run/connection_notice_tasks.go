package run

import (
	"fmt"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/connection"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/work"
)

// ConnectionNoticeTasks tells the person, in the list of tasks, that a connection was set aside.
type ConnectionNoticeTasks struct {
	tasks *Tasks
}

// NewConnectionNoticeTasks reports into the list of tasks.
func NewConnectionNoticeTasks(tasks *Tasks) ConnectionNoticeTasks {
	return ConnectionNoticeTasks{tasks: tasks}
}

// Execute adds a notice for the connection set aside and its reason to the list of tasks.
func (u ConnectionNoticeTasks) Execute(setAside connection.SetAside) {
	u.tasks.Set(work.Task{
		ID:     fmt.Sprintf("connection-set-aside %s %s", setAside.ConnectionID, setAside.Reason),
		Title:  "task.connectionAnswered",
		About:  getSetAsideText(setAside.Reason),
		Params: map[string]string{"name": setAside.ConnectionName, "next": setAside.NextName},
		Kind:   work.KindNotice,
	})
}

func getSetAsideText(reason connection.FailureReason) string {
	switch reason {
	case connection.FailureReasonRejectedKey:
		return "task.connectionAnswered.rejectedKey"
	case connection.FailureReasonPaymentRequired:
		return "task.connectionAnswered.paymentRequired"
	case connection.FailureReasonRateLimited:
		return "task.connectionAnswered.rateLimited"
	case connection.FailureReasonInvalidRequest:
		return "task.connectionAnswered.invalidRequest"
	case connection.FailureReasonUnavailable, connection.FailureReasonModelDownloading, connection.FailureReasonModelDownloadFailed,
		connection.FailureReasonModelDownloadNetwork, connection.FailureReasonModelDownloadStorage, connection.FailureReasonModelDownloadNoSpace:
		return "task.connectionAnswered.unavailable"
	}
	return "task.connectionAnswered.unavailable"
}
