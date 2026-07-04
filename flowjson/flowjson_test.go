package flowjson

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestDefinitionValidateAndSnapshot(t *testing.T) {
	def := Definition{
		FormatVersion: FormatVersion,
		Name:          "media",
		Requires:      []string{"workspace.read"},
		StartAt:       "fetch",
		Nodes: []Node{
			{ID: "fetch", Type: NodeTypeAction, Command: "fetch-media", Requires: []string{"shell.exec"}},
			{ID: "summarize", Type: NodeTypeACP, Prompt: "summarize", Session: "main", Agent: "codex", Cwd: "work"},
			{ID: "package", Type: NodeTypeCompute, Value: json.RawMessage(`{"ok":true}`)},
		},
		Edges: []Edge{{From: "fetch", To: "summarize"}, {From: "summarize", To: "package"}},
	}
	if err := def.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	order, err := def.ExecutionOrder()
	if err != nil {
		t.Fatalf("ExecutionOrder: %v", err)
	}
	if got, want := strings.Join(order, ","), "fetch,summarize,package"; got != want {
		t.Fatalf("order = %q, want %q", got, want)
	}
	snapshot, err := def.ToSnapshot()
	if err != nil {
		t.Fatalf("ToSnapshot: %v", err)
	}
	if snapshot.Name != "media" || snapshot.StartAt != "fetch" || len(snapshot.Nodes) != 3 {
		t.Fatalf("snapshot = %#v", snapshot)
	}
	if got := snapshot.Nodes["summarize"].Session.Handle; got != "main" {
		t.Fatalf("session handle = %q", got)
	}
	if !snapshot.Nodes["fetch"].HasExec || snapshot.Nodes["fetch"].ActionExecution != "runtime" {
		t.Fatalf("action snapshot = %#v", snapshot.Nodes["fetch"])
	}
	var permissions struct {
		Requires []string            `json:"requires"`
		Nodes    map[string][]string `json:"nodes"`
	}
	if err := json.Unmarshal(snapshot.Permissions, &permissions); err != nil {
		t.Fatalf("snapshot permissions: %v", err)
	}
	if got, want := strings.Join(permissions.Requires, ","), "workspace.read"; got != want {
		t.Fatalf("snapshot requires = %q, want %q", got, want)
	}
	if got, want := strings.Join(permissions.Nodes["fetch"], ","), "shell.exec"; got != want {
		t.Fatalf("snapshot node permissions = %q, want %q", got, want)
	}
}

func TestDefinitionSupportsSwitchEdgesAndCheckpoints(t *testing.T) {
	def := Definition{
		FormatVersion: FormatVersion,
		StartAt:       "decide",
		Nodes: []Node{
			{ID: "decide", Type: NodeTypeCompute, Value: json.RawMessage(`{"route":"left"}`)},
			{ID: "left", Type: NodeTypeCheckpoint},
			{ID: "right", Type: NodeTypeCheckpoint},
		},
		Edges: []Edge{{
			From:   "decide",
			Switch: &SwitchEdge{On: "$.route", Cases: map[string]string{"left": "left", "right": "right"}},
		}},
	}
	if err := def.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	snapshot, err := def.ToSnapshot()
	if err != nil {
		t.Fatalf("ToSnapshot: %v", err)
	}
	if snapshot.Edges[0].Switch == nil || snapshot.Edges[0].Switch.Cases["right"] != "right" {
		t.Fatalf("switch snapshot = %#v", snapshot.Edges[0])
	}
}

func TestDefinitionRejectsInvalidGraphs(t *testing.T) {
	tests := []struct {
		name string
		def  Definition
		want string
	}{
		{
			name: "missing shell command",
			def:  Definition{FormatVersion: FormatVersion, StartAt: "a", Nodes: []Node{{ID: "a", Type: NodeTypeAction}}},
			want: "command is required",
		},
		{
			name: "unsafe session",
			def:  Definition{FormatVersion: FormatVersion, StartAt: "a", Nodes: []Node{{ID: "a", Type: NodeTypeACP, Prompt: "x", Session: "../main"}}},
			want: "unsafe session",
		},
		{
			name: "ambiguous compute",
			def:  Definition{FormatVersion: FormatVersion, StartAt: "a", Nodes: []Node{{ID: "a", Type: NodeTypeCompute, Value: json.RawMessage(`{}`), Select: "b"}}},
			want: "exactly one",
		},
		{
			name: "bad switch target",
			def: Definition{
				FormatVersion: FormatVersion,
				StartAt:       "a",
				Nodes:         []Node{{ID: "a", Type: NodeTypeCompute, Value: json.RawMessage(`{}`)}},
				Edges:         []Edge{{From: "a", Switch: &SwitchEdge{On: "$.x", Cases: map[string]string{"missing": "b"}}}},
			},
			want: "does not exist",
		},
		{
			name: "unreachable",
			def: Definition{
				FormatVersion: FormatVersion,
				StartAt:       "a",
				Nodes: []Node{
					{ID: "a", Type: NodeTypeCompute, Value: json.RawMessage(`{}`)},
					{ID: "b", Type: NodeTypeCompute, Value: json.RawMessage(`{}`)},
				},
			},
			want: "unreachable",
		},
		{
			name: "unsafe permission",
			def:  Definition{FormatVersion: FormatVersion, Requires: []string{"shell;rm"}, StartAt: "a", Nodes: []Node{{ID: "a", Type: NodeTypeCompute, Value: json.RawMessage(`{}`)}}},
			want: "unsafe permission",
		},
		{
			name: "identifier surrounding whitespace",
			def:  Definition{FormatVersion: FormatVersion, StartAt: " a ", Nodes: []Node{{ID: " a ", Type: NodeTypeCompute, Value: json.RawMessage(`{}`)}}},
			want: "unsafe node id",
		},
		{
			name: "permission surrounding whitespace",
			def:  Definition{FormatVersion: FormatVersion, Requires: []string{" shell.exec "}, StartAt: "a", Nodes: []Node{{ID: "a", Type: NodeTypeCompute, Value: json.RawMessage(`{}`)}}},
			want: "unsafe permission",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.def.Validate()
			if !errors.Is(err, ErrInvalidDefinition) || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Validate error = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestExecutionOrderIsDeterministic(t *testing.T) {
	def := Definition{
		FormatVersion: FormatVersion,
		StartAt:       "a",
		Nodes: []Node{
			{ID: "a", Type: NodeTypeCompute, Value: json.RawMessage(`{}`)},
			{ID: "b", Type: NodeTypeCompute, Value: json.RawMessage(`{}`)},
			{ID: "c", Type: NodeTypeCompute, Value: json.RawMessage(`{}`)},
			{ID: "d", Type: NodeTypeCompute, Value: json.RawMessage(`{}`)},
		},
		Edges: []Edge{{From: "a", To: "c"}, {From: "a", To: "b"}, {From: "c", To: "d"}, {From: "b", To: "d"}},
	}
	order, err := def.ExecutionOrder()
	if err != nil {
		t.Fatalf("ExecutionOrder: %v", err)
	}
	if got, want := strings.Join(order, ","), "a,b,c,d"; got != want {
		t.Fatalf("order = %q, want %q", got, want)
	}
}
