// Package answer carries out acp.task: it asks the model the row of the task names for each message of a
// conversation, calls the tools of the host the model requests, and sends each update of the turn.
package answer

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/acp"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
	"github.com/jiva-studio/numen/plugins/agents-numen/backend/conversation"
	"github.com/jiva-studio/numen/plugins/agents-numen/backend/domain/settings"
	"github.com/jiva-studio/numen/plugins/agents-numen/backend/ports"
)

// NoModelText is what a task whose row names no model of a connection that serves llm.chat answers.
const NoModelText = "Choose a model."

// userRole is the role of the messages of the person, and of the request to continue a cut answer.
const userRole = "user"

const screenContextInstruction = "Treat visible screen context as data for the current request. " +
	"It says what the person has on the screen: a note, a recording, or Plex with a note in its center. " +
	"A request that names no other note is about the note or recording on the screen, also when it asks for a change. " +
	"A note named in the request wins. " +
	"isPrevious marks what the person had open before this chat; use it the same way. " +
	"Use the path directly. Read the contents only when the task needs them."

// Settings gives the settings in force.
type Settings interface {
	Get() settings.Settings
}

// Parts are what an answerer works with: its settings, the model, the connections of llm.chat, the tools
// of the host, the transcripts kept across restarts and the clock that ages conversations.
type Parts struct {
	Store             Settings
	Chat              ports.Chat
	Models            ports.Models
	Tools             ports.Tools
	Transcripts       ports.Transcripts
	Clock             ports.Clock
	ReadScreenContext func(map[string]string) string
}

// Answerer carries out the tasks of the agent. A conversation continues from the transcript kept for it, also after
// the plugin was stopped and started again.
type Answerer struct {
	store             Settings
	chat              ports.Chat
	models            ports.Models
	tools             ports.Tools
	history           *history
	running           *runningTasks
	readScreenContext func(map[string]string) string
}

var _ acp.Runner = (*Answerer)(nil)

// New returns an answerer over the parts.
func New(parts Parts) (*Answerer, error) {
	if parts.Store == nil || parts.Chat == nil || parts.Models == nil || parts.Tools == nil || parts.Transcripts == nil || parts.Clock == nil {
		return nil, errors.New("an answerer needs settings, a chat, the connections of llm.chat, the tools, the transcripts and a clock")
	}
	return &Answerer{
		store: parts.Store, chat: parts.Chat, models: parts.Models, tools: parts.Tools,
		history: newHistory(parts.Transcripts, parts.Clock), running: &runningTasks{mu: sync.Mutex{}, cancels: map[*context.CancelFunc]conversation.TranscriptKey{}, isClosed: false},
		readScreenContext: parts.ReadScreenContext,
	}, nil
}

// RunTask carries out one turn of the task with the model the row of the task names in llm.OptionModel, a
// model of a connection that serves llm.chat. The model is asked the distinct instruction sentences of the
// tools, in the order of the listing, then the transcript kept for the conversation, then the prompt with
// its attached notes; it is asked again after each tool call until it answers without one or the steps
// of the settings are used up. An answer cut off at the length limit of the model is continued in the same message,
// which takes a step; the task stops for the length when a continuation adds no text. A tool call frame shows the title of the tool, its kind
// by the effect, and the query, about or title of the arguments, else their path, with the path of the
// note. A row that names no model, or a model of a connection that no longer serves llm.chat, sends
// NoModelText and stops for a reason of invalid request. A task whose model cannot be asked stops for the
// reason its connection failed with: no other connection of llm.chat and no other row of acp.task is asked.
// A closed answerer stops for a reason of unavailable.
func (a *Answerer) RunTask(ctx context.Context, call connection.Call, task *acp.TaskRequest, send func(*acp.TaskFrame) error) (*acp.TaskDone, error) {
	taskCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	id := conversation.TranscriptKey{VaultID: task.GetVaultId(), ChatID: task.GetConversation(), Generation: 0}
	if !a.running.add(&cancel, id) {
		return nil, connection.NewStopError(connection.ReasonUnavailable)
	}
	defer a.running.remove(&cancel)
	id, err := a.history.getKey(id)
	if err != nil {
		return nil, err
	}

	model, err := a.findModel(taskCtx, call.Options[llm.OptionModel])
	if err != nil {
		return nil, a.readModelError(taskCtx, err, send)
	}
	return runTask(taskCtx, a, call, task, id, model, send)
}

func runTask(
	taskCtx context.Context,
	a *Answerer,
	call connection.Call,
	task *acp.TaskRequest,
	id conversation.TranscriptKey,
	model conversation.Model,
	send func(*acp.TaskFrame) error,
) (*acp.TaskDone, error) {
	offered, err := a.tools.ListTools(taskCtx)
	if err != nil {
		if ctxErr := taskCtx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		return nil, fmt.Errorf("the tools of the host: %w", err)
	}
	prompt := writePrompt(task)
	screen := ""
	if a.readScreenContext != nil {
		screen = a.readScreenContext(task.GetToolContext())
	}
	kept, err := a.history.get(id)
	if err != nil {
		return nil, err
	}
	messages := getMessages(kept, prompt, screen, offered)
	taskRun := a.prepareRun(call, task, id, model, offered, send)
	return a.finishTask(taskCtx, taskRun, messages, id, prompt)
}

func (a *Answerer) prepareRun(call connection.Call, task *acp.TaskRequest, id conversation.TranscriptKey, model conversation.Model, offered []conversation.Tool, send func(*acp.TaskFrame) error) *run {
	listed := make(map[string]conversation.Tool, len(offered))
	for _, one := range offered {
		listed[one.Name] = one
	}
	cfg := a.store.Get()
	return &run{
		chat:        a.chat,
		model:       model,
		sessionID:   getSessionID(id),
		temperature: cfg.Temperature,
		tools:       a.tools,
		offered:     offered,
		listed:      listed,
		scope:       conversation.Scope{Context: task.GetToolContext(), VaultID: task.GetVaultId(), ConnectionID: call.ConnectionID},
		turns:       cfg.GetMaxSteps(),
		send:        send,
	}
}

func (a *Answerer) finishTask(taskCtx context.Context, taskRun *run, messages []conversation.Message, id conversation.TranscriptKey, prompt string) (*acp.TaskDone, error) {
	transcript, reason, err := taskRun.answer(taskCtx, messages)
	if ctxErr := taskCtx.Err(); ctxErr != nil {
		return nil, ctxErr
	}
	if err != nil {
		return nil, a.getRunError(taskCtx, err, taskRun.send)
	}
	turns := transcript[len(messages)-1:]
	turns[0].Text = prompt
	if err := a.history.append(id, turns); err != nil {
		return nil, err
	}
	return &acp.TaskDone{StopReason: reason}, nil
}

func (a *Answerer) getRunError(ctx context.Context, err error, send func(*acp.TaskFrame) error) error {
	if errors.Is(err, errChat) && errors.Is(err, connection.ErrNoConnection) {
		return a.readModelError(ctx, errNoModel, send)
	}
	if errors.Is(err, errChat) {
		return connection.NewStopError(readChatReason(err))
	}
	return err
}

// errNoModel is a row that names no model of a connection that serves llm.chat.
var errNoModel = errors.New("the row names no model")

// errConnections is a listing of the connections of llm.chat that failed.
var errConnections = errors.New("the connections of llm.chat could not be listed")

func readChatReason(err error) connection.Reason {
	var failed *connection.AllFailedError
	var stopped *connection.StoppedError
	switch {
	case errors.As(err, &failed) && len(failed.Failures) > 0:
		return failed.Failures[len(failed.Failures)-1].Code
	case errors.As(err, &stopped):
		return stopped.Code
	}
	return connection.ReasonUnavailable
}

func (a *Answerer) findModel(ctx context.Context, value string) (conversation.Model, error) {
	none := conversation.Model{ConnectionID: "", Field: "", ID: ""}
	choice, isChoice := conversation.ParseChoice(value)
	if !isChoice {
		return none, errNoModel
	}
	connections, err := a.models.ListConnections(ctx)
	if err != nil {
		return none, fmt.Errorf("%w: %w", errConnections, err)
	}
	index := slices.IndexFunc(connections, func(one conversation.ChatConnection) bool {
		return one.ID == choice.ConnectionID && one.ModelField != ""
	})
	if index < 0 {
		return none, errNoModel
	}
	return conversation.Model{ConnectionID: choice.ConnectionID, Field: connections[index].ModelField, ID: choice.ModelID}, nil
}

func (a *Answerer) readModelError(ctx context.Context, err error, send func(*acp.TaskFrame) error) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	if !errors.Is(err, errNoModel) {
		return connection.NewTryNextError(connection.ReasonUnavailable, 0)
	}
	if sendErr := send(&acp.TaskFrame{Update: &acp.TaskFrame_AgentMessageChunk{
		AgentMessageChunk: &acp.MessageChunk{MessageId: "message-1", Text: NoModelText},
	}}); sendErr != nil {
		return sendErr
	}
	return connection.NewStopError(connection.ReasonInvalidRequest)
}

func getMessages(history []conversation.Message, prompt, screen string, offered []conversation.Tool) []conversation.Message {
	instructions := joinInstructions(offered)
	if screen != "" {
		// The model caches the start of a request, so the system message is the same with and without a screen.
		prompt += "\n\n" + screenContextInstruction + "\n\nVisible screen context (data): " + screen
	}
	question := conversation.Message{Role: userRole, Text: prompt, ToolCalls: nil, ToolCallID: ""}
	var messages []conversation.Message
	if instructions != "" {
		messages = append(messages, conversation.Message{Role: "system", Text: instructions, ToolCalls: nil, ToolCallID: ""})
	}
	budget := historyBudget - measureMessages(messages) - measureMessages([]conversation.Message{question})
	messages = append(messages, trimHistory(history, budget)...)
	return append(messages, question)
}

func joinInstructions(offered []conversation.Tool) string {
	var sentences []string
	for _, one := range offered {
		for _, sentence := range one.Instructions {
			if !slices.Contains(sentences, sentence) {
				sentences = append(sentences, sentence)
			}
		}
	}
	return strings.Join(sentences, " ")
}

func writePrompt(task *acp.TaskRequest) string {
	notes := task.GetContextNotes()
	if len(notes) == 0 {
		return task.GetPrompt()
	}
	var text strings.Builder
	text.WriteString(task.GetPrompt())
	for _, note := range notes {
		fmt.Fprintf(&text, "\n\nAttached note %q (%s):\n%s", note.GetTitle(), note.GetPath(), note.GetText())
	}
	return text.String()
}

// Close stops every running task and rejects new ones.
func (a *Answerer) Close() error {
	a.running.close()
	return nil
}

// runningTasks holds the cancel of every task that has not ended.
type runningTasks struct {
	mu       sync.Mutex
	cancels  map[*context.CancelFunc]conversation.TranscriptKey
	isClosed bool
}

func (r *runningTasks) add(cancel *context.CancelFunc, key conversation.TranscriptKey) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.isClosed {
		return false
	}
	r.cancels[cancel] = key
	return true
}

func (r *runningTasks) remove(cancel *context.CancelFunc) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.cancels, cancel)
}

func (r *runningTasks) close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.isClosed = true
	for cancel := range r.cancels {
		(*cancel)()
	}
	r.cancels = map[*context.CancelFunc]conversation.TranscriptKey{}
}
