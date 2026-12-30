package main

import (
	"errors"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
)

func TestCLIChatEncodesTheUserQuestionAndDecodesTheAnswer(t *testing.T) {
	chat := getChat()
	if chat.Operation != llm.OperationChat {
		t.Fatalf("operation = %q, want %q", chat.Operation, llm.OperationChat)
	}
	const question = "Where is the Nile?"
	payload, err := chat.EncodeText(question)
	if err != nil {
		t.Fatal(err)
	}
	request := &llm.ChatRequest{}
	if err := proto.Unmarshal(payload, request); err != nil {
		t.Fatal(err)
	}
	want := &llm.ChatRequest{Messages: []*llm.ChatMessage{{Role: "user", Text: question}}}
	if !proto.Equal(request, want) {
		t.Errorf("request = %v, want %v", request, want)
	}

	const answer = "In Africa."
	frame, err := proto.Marshal(&llm.ChatFrame{Event: &llm.ChatFrame_TextDelta{TextDelta: answer}})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := chat.DecodeAnswer(frame); err != nil || got != answer {
		t.Errorf("answer = %q, %v, want %q", got, err, answer)
	}
}

func TestCLIChatPreservesTheCauseOfEachCodecError(t *testing.T) {
	chat := getChat()
	if _, err := chat.EncodeText("\xff"); errors.Unwrap(err) == nil {
		t.Errorf("encoding invalid UTF-8 returned %v, want a wrapped error", err)
	}
	if _, err := chat.DecodeAnswer([]byte{0x0a}); errors.Unwrap(err) == nil {
		t.Errorf("decoding an incomplete frame returned %v, want a wrapped error", err)
	}
}
