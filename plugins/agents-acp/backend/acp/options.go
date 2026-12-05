package acp

// Model is one model an ACP agent reports for its sessions.
type Model struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Level is one depth of reasoning an agent reports for its current model. SetReasoning takes its Name.
type Level struct {
	Name  string `json:"name"`
	Title string `json:"title"`
}

// SessionModels is what an agent reports for a session: its models and the one it answers with.
type SessionModels struct {
	Models  []Model `json:"models"`
	Current string  `json:"current"`
	Levels  []Level `json:"levels,omitempty"`
	Level   string  `json:"level,omitempty"`
}
