package main

import (
	"fmt"

	"google.golang.org/protobuf/proto"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/cli"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
)

func getChat() cli.Chat {
	return cli.Chat{Operation: llm.OperationChat, EncodeText: encodeQuestion, DecodeAnswer: decodeTextDelta}
}

func encodeQuestion(text string) ([]byte, error) {
	payload, err := proto.Marshal(&llm.ChatRequest{Messages: []*llm.ChatMessage{{Role: "user", Text: text}}})
	if err != nil {
		return nil, fmt.Errorf("encode the question: %w", err)
	}
	return payload, nil
}

func decodeTextDelta(data []byte) (string, error) {
	frame := &llm.ChatFrame{}
	if err := proto.Unmarshal(data, frame); err != nil {
		return "", fmt.Errorf("decode the answer: %w", err)
	}
	return frame.GetTextDelta(), nil
}
