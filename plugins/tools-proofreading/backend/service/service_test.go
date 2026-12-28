package service

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/command"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/tools-proofreading/backend/internal/adapter/model"
	"github.com/jiva-studio/numen/plugins/tools-proofreading/backend/internal/adapter/settings"
	"github.com/jiva-studio/numen/plugins/tools-proofreading/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/tools-proofreading/backend/usecase/proofread"
)

const scanPath = "books/flywheel.pdf"

// scene is the host of the proofreading with one text version of a scan.
type scene struct {
	folder *testsupport.Folder
	texts  *testsupport.Texts
	host   proofread.Host
}

func newScene() *scene {
	s := &scene{folder: testsupport.NewFolder(), texts: testsupport.NewTexts()}
	s.host = proofread.Host{
		Store:    func(domain.VaultID) host.StoreWriter { return s.folder },
		GetTexts: func(domain.VaultID) proofread.Texts { return s.texts },
		Queue:    &testsupport.Queue{},
	}
	s.texts.AddLiveVersion(domain.TextVersion{Path: scanPath, PluginID: "md.test.alpha", Key: "recognition", Kind: "recognition"}, []domain.TextSegment{
		{Text: "A flywheel keeps energy ", Selector: `{"page":1}`},
		{Text: "in a rotor spinnig in a vacum.\n\n", Selector: `{"page":1}`},
		{Text: "Pumped storage lifts water.\n\n", Selector: `{"page":2}`},
	})
	return s
}

func (s *scene) newCommands(t *testing.T, complete model.Completer) *command.Registry {
	t.Helper()
	commands, err := newCommands(newProofreading(s.host, complete, settings.NewStore()))
	if err != nil {
		t.Fatal(err)
	}
	return commands
}

func (s *scene) readPutText(t *testing.T) string {
	t.Helper()
	if len(s.texts.Puts) == 0 {
		t.Fatal("no version was put")
	}
	return string(s.folder.Files[s.texts.Puts[len(s.texts.Puts)-1].File])
}

func answerWith(text string) model.Completer {
	return func(context.Context, *llm.CompleteRequest, connection.Priority) (*llm.CompleteResult, error) {
		return &llm.CompleteResult{Text: text}, nil
	}
}

func failWith(err error) model.Completer {
	return func(context.Context, *llm.CompleteRequest, connection.Priority) (*llm.CompleteResult, error) {
		return nil, err
	}
}

func TestBothCommandsProofreadTheLiveVersion(t *testing.T) {
	for _, id := range []string{"proofreading.create", command.CreateText} {
		t.Run(id, func(t *testing.T) {
			s := newScene()
			commands := s.newCommands(t, answerWith("2|in a rotor spinnig in a vacuum."))

			res, err := commands.RunCommand(t.Context(), command.Request{Command: id, Path: scanPath})
			if err != nil {
				t.Fatal(err)
			}

			want := command.Result{Message: "command.proofreadInPart", Params: map[string]string{
				"lines": "3", "path": scanPath, "corrected": "1", "batches": "1",
			}}
			if !reflect.DeepEqual(res, want) {
				t.Errorf("the command answered %+v, want %+v", res, want)
			}
			if text := s.readPutText(t); !strings.Contains(text, "spinnig in a vacuum.") {
				t.Errorf("the corrected text is %s", text)
			}
		})
	}
}

func TestTheAnswerOfACommandCountsNoBatchWhenTheModelRepliedToAll(t *testing.T) {
	commands := newScene().newCommands(t, answerWith(""))

	res, err := commands.RunCommand(t.Context(), command.Request{Command: command.CreateText, Path: scanPath})

	want := command.Result{Message: "command.proofread", Params: map[string]string{"lines": "3", "path": scanPath, "corrected": "0"}}
	if err != nil || !reflect.DeepEqual(res, want) {
		t.Errorf("the command answered %+v (%v), want %+v", res, err, want)
	}
}

func TestACommandReadsTheVersionItsArgumentNames(t *testing.T) {
	s := newScene()
	commands := s.newCommands(t, answerWith(""))
	s.texts.AddLiveVersion(domain.TextVersion{Path: scanPath, PluginID: "md.test.beta", Key: "layer", Kind: "page-text"}, nil)

	_, err := commands.RunCommand(t.Context(), command.Request{
		Command: "proofreading.create", Path: scanPath, Arguments: command.Arguments{command.ArgumentVersion: "md.test.alpha/recognition"},
	})

	if err != nil || len(s.texts.Puts) != 1 || s.texts.Puts[0].Source != "md.test.alpha/recognition" {
		t.Errorf("the versions put are %+v (%v), want one made from md.test.alpha/recognition", s.texts.Puts, err)
	}
}

func TestACommandWithNoConnectionFailsWithNoVersion(t *testing.T) {
	s := newScene()
	commands := s.newCommands(t, failWith(connection.ErrNoConnection))

	res, err := commands.RunCommand(t.Context(), command.Request{Command: command.CreateText, Path: scanPath})

	if !errors.Is(err, proofread.ErrNoConnection) || !reflect.DeepEqual(res, command.Result{}) {
		t.Fatalf("got %+v and %v, want %v", res, err, proofread.ErrNoConnection)
	}
	if failed, isFailed := errors.AsType[*command.FailedError](err); !isFailed || failed.Message != "error.noConnection" {
		t.Errorf("got %v, want error.noConnection", err)
	}
	if len(s.texts.Puts) != 0 {
		t.Errorf("the versions put are %+v, want none", s.texts.Puts)
	}
}

func TestMountAndHostValidation(t *testing.T) {
	s := newScene()
	for _, incomplete := range []proofread.Host{
		{GetTexts: s.host.GetTexts, Queue: s.host.Queue},
		{Store: s.host.Store, Queue: s.host.Queue},
		{Store: s.host.Store, GetTexts: s.host.GetTexts},
	} {
		if err := mount(server.New(), incomplete, failWith(connection.ErrNoConnection)); !errors.Is(err, errIncompleteHost) {
			t.Errorf("incomplete host got %v, want %v", err, errIncompleteHost)
		}
	}

	if err := mount(server.New(), s.host, failWith(connection.ErrNoConnection)); err != nil {
		t.Errorf("valid mount failed: %v", err)
	}

	opened := openHostAt(hostcall.Endpoint{BaseURL: "http://127.0.0.1:1", Token: "tok"})
	if opened.Store("v") == nil || opened.GetTexts("v") == nil || opened.Queue == nil {
		t.Errorf("openHostAt returned nil field: %+v", opened)
	}

	t.Setenv("NUMEN_HOST_PORT", "")
	t.Setenv("NUMEN_PLUGIN_TOKEN", "")
	if err := Mount(server.New()); err == nil {
		t.Error("Mount without env succeeded")
	}

	t.Setenv("NUMEN_HOST_PORT", "12345")
	t.Setenv("NUMEN_PLUGIN_TOKEN", "token")
	if err := Mount(server.New()); err != nil {
		t.Errorf("Mount with env failed: %v", err)
	}
}
