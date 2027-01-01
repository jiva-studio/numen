package acpclient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/plugins/agents-acp/backend/acp"
)

const (
	methodResume = "session/resume"
	methodLoad   = "session/load"
	methodNew    = "session/new"
	jsonNull     = "null"
)

func hasCapability(value json.RawMessage) bool {
	return len(value) > 0 && string(value) != jsonNull && string(value) != "false"
}

type capabilities struct {
	hasHTTPServers bool
	canResume      bool
	canLoad        bool
}

func (s *Session) initialize(ctx context.Context) (capabilities, error) {
	result, err := s.call(ctx, "initialize", map[string]any{
		"protocolVersion": protocolVersion,
		"clientCapabilities": map[string]any{
			"fs":       map[string]any{"readTextFile": false, "writeTextFile": false},
			"terminal": false,
		},
		"clientInfo": map[string]any{keyName: "numen", "title": "Numen", "version": "1.0.0"},
	}, nil)
	if err != nil {
		return capabilities{}, err
	}
	var reply struct {
		AgentCapabilities struct {
			LoadSession         bool `json:"loadSession"`
			SessionCapabilities struct {
				Close  json.RawMessage `json:"close"`
				Resume json.RawMessage `json:"resume"`
			} `json:"sessionCapabilities"`
			MCPCapabilities struct {
				HTTP bool `json:"http"`
			} `json:"mcpCapabilities"`
		} `json:"agentCapabilities"`
	}
	if err := json.Unmarshal(result, &reply); err != nil {
		return capabilities{}, fmt.Errorf("read the initialize reply of %s: %w", s.program, err)
	}
	s.canClose = hasCapability(reply.AgentCapabilities.SessionCapabilities.Close)
	return capabilities{
		canLoad:        reply.AgentCapabilities.LoadSession,
		canResume:      hasCapability(reply.AgentCapabilities.SessionCapabilities.Resume),
		hasHTTPServers: reply.AgentCapabilities.MCPCapabilities.HTTP,
	}, nil
}

func (s *Session) open(ctx context.Context, start acp.Start, caps capabilities) error {
	params := map[string]any{"cwd": s.lifecycle.Dir(), "mcpServers": listServers(start.Servers)}
	if start.ResumeID != "" && (caps.canResume || caps.canLoad) {
		err := resume(ctx, s, params, start.ResumeID, caps.canResume)
		if !errors.Is(err, errMissingSession) || ctx.Err() != nil {
			return err
		}
		delete(params, keySessionID)
	}
	result, err := s.call(ctx, methodNew, params, nil)
	if err != nil {
		return err
	}
	return readSession(s, result, "")
}

func resume(ctx context.Context, s *Session, params map[string]any, resumeID string, canResume bool) error {
	method := methodLoad
	if canResume {
		method = methodResume
	}
	params[keySessionID] = resumeID
	// A load replays the previous turn before it returns. Only a prompt has an update handler.
	result, err := s.call(ctx, method, params, nil)
	if err != nil {
		return err
	}
	return readSession(s, result, resumeID)
}

func readSession(s *Session, result json.RawMessage, resumeID string) error {
	var reply struct {
		SessionID     string         `json:"sessionId"`
		ConfigOptions []configOption `json:"configOptions"`
		Models        *struct {
			AvailableModels []struct {
				ModelID string `json:"modelId"`
				Name    string `json:"name"`
			} `json:"availableModels"`
			CurrentModelID string `json:"currentModelId"`
		} `json:"models"`
	}
	if err := json.Unmarshal(result, &reply); err != nil {
		return fmt.Errorf("read the session of %s: %w", s.program, err)
	}
	if string(result) == jsonNull {
		return fmt.Errorf("%s returned no session", s.program)
	}
	if resumeID != "" {
		if reply.SessionID != "" && reply.SessionID != resumeID {
			return fmt.Errorf("%s restored a different session", s.program)
		}
		reply.SessionID = resumeID
	}
	if reply.SessionID == "" {
		return fmt.Errorf("%s opened a session with no id", s.program)
	}
	s.id = reply.SessionID
	s.isResumed = resumeID != ""
	s.choice.readConfigOptions(reply.ConfigOptions)
	if s.choice.modelOption == "" && reply.Models != nil {
		s.choice.current = reply.Models.CurrentModelID
		for _, one := range reply.Models.AvailableModels {
			s.choice.models = append(s.choice.models, acp.Model{ID: one.ModelID, Name: one.Name})
		}
	}
	return nil
}

func listServers(servers []acp.Server) []any {
	listed := make([]any, 0, len(servers))
	for _, one := range servers {
		listed = append(listed, map[string]any{
			"type":    "http",
			keyName:   one.Name,
			"url":     one.URL,
			"headers": []map[string]string{{keyName: "Authorization", keyValue: "Bearer " + one.Token}},
		})
	}
	return listed
}
