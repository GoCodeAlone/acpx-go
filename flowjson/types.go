package flowjson

import (
	"encoding/json"
	"errors"
)

const FormatVersion = 1

const (
	NodeTypeACP        = "acp"
	NodeTypeAction     = "action"
	NodeTypeCompute    = "compute"
	NodeTypeCheckpoint = "checkpoint"
)

var ErrInvalidDefinition = errors.New("invalid acpx flow definition")

type Definition struct {
	FormatVersion int      `json:"format_version"`
	Name          string   `json:"name,omitempty"`
	Requires      []string `json:"requires,omitempty"`
	StartAt       string   `json:"start_at"`
	Nodes         []Node   `json:"nodes"`
	Edges         []Edge   `json:"edges,omitempty"`
}

type Node struct {
	ID       string            `json:"id"`
	Type     string            `json:"type"`
	Prompt   string            `json:"prompt,omitempty"`
	Agent    string            `json:"agent,omitempty"`
	Command  string            `json:"command,omitempty"`
	Args     []string          `json:"args,omitempty"`
	Session  string            `json:"session,omitempty"`
	Cwd      string            `json:"cwd,omitempty"`
	Env      map[string]string `json:"env,omitempty"`
	Input    json.RawMessage   `json:"input,omitempty"`
	Value    json.RawMessage   `json:"value,omitempty"`
	Select   string            `json:"select,omitempty"`
	Requires []string          `json:"requires,omitempty"`
}

type Edge struct {
	From   string      `json:"from"`
	To     string      `json:"to,omitempty"`
	Switch *SwitchEdge `json:"switch,omitempty"`
}

type SwitchEdge struct {
	On    string            `json:"on"`
	Cases map[string]string `json:"cases"`
}
