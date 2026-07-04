package acpx

import "encoding/json"

type RunStatus string

const (
	RunStatusRunning  RunStatus = "running"
	RunStatusWaiting  RunStatus = "waiting"
	RunStatusComplete RunStatus = "completed"
	RunStatusFailed   RunStatus = "failed"
	RunStatusTimedOut RunStatus = "timed_out"
)

type NodeOutcome string

const (
	NodeOutcomeOK        NodeOutcome = "ok"
	NodeOutcomeTimedOut  NodeOutcome = "timed_out"
	NodeOutcomeFailed    NodeOutcome = "failed"
	NodeOutcomeCancelled NodeOutcome = "cancelled"
)

type NodeType string

const (
	NodeTypeACP        NodeType = "acp"
	NodeTypeCompute    NodeType = "compute"
	NodeTypeAction     NodeType = "action"
	NodeTypeCheckpoint NodeType = "checkpoint"
)

type TraceScope string

const (
	TraceScopeRun      TraceScope = "run"
	TraceScopeNode     TraceScope = "node"
	TraceScopeACP      TraceScope = "acp"
	TraceScopeAction   TraceScope = "action"
	TraceScopeSession  TraceScope = "session"
	TraceScopeArtifact TraceScope = "artifact"
)

type Manifest struct {
	Schema      string                 `json:"schema"`
	RunID       string                 `json:"runId"`
	FlowName    string                 `json:"flowName"`
	RunTitle    string                 `json:"runTitle,omitzero"`
	FlowPath    string                 `json:"flowPath,omitzero"`
	StartedAt   string                 `json:"startedAt"`
	FinishedAt  string                 `json:"finishedAt,omitzero"`
	Status      RunStatus              `json:"status"`
	TraceSchema string                 `json:"traceSchema"`
	Paths       ManifestPaths          `json:"paths"`
	Sessions    []ManifestSessionEntry `json:"sessions,omitzero"`
}

type ManifestPaths struct {
	Flow            string `json:"flow"`
	Trace           string `json:"trace"`
	RunProjection   string `json:"runProjection"`
	LiveProjection  string `json:"liveProjection"`
	StepsProjection string `json:"stepsProjection"`
	SessionsDir     string `json:"sessionsDir"`
	ArtifactsDir    string `json:"artifactsDir"`
}

type ManifestSessionEntry struct {
	ID          string `json:"id"`
	Handle      string `json:"handle"`
	BindingPath string `json:"bindingPath"`
	RecordPath  string `json:"recordPath"`
	EventsPath  string `json:"eventsPath"`
}

type FlowSnapshot struct {
	Schema      string                  `json:"schema"`
	Name        string                  `json:"name"`
	Run         *FlowRunSnapshot        `json:"run,omitzero"`
	Permissions json.RawMessage         `json:"permissions,omitzero"`
	StartAt     string                  `json:"startAt"`
	Nodes       map[string]NodeSnapshot `json:"nodes"`
	Edges       []FlowEdge              `json:"edges"`
}

type FlowRunSnapshot struct {
	HasTitle bool `json:"hasTitle,omitzero"`
}

type NodeSnapshot struct {
	NodeType        NodeType     `json:"nodeType"`
	TimeoutMs       float64      `json:"timeoutMs,omitzero"`
	HeartbeatMs     float64      `json:"heartbeatMs,omitzero"`
	StatusDetail    string       `json:"statusDetail,omitzero"`
	Profile         string       `json:"profile,omitzero"`
	Session         *NodeSession `json:"session,omitzero"`
	CWD             *NodeCWD     `json:"cwd,omitzero"`
	Summary         string       `json:"summary,omitzero"`
	ActionExecution string       `json:"actionExecution,omitzero"`
	HasPrompt       bool         `json:"hasPrompt,omitzero"`
	HasParse        bool         `json:"hasParse,omitzero"`
	HasRun          bool         `json:"hasRun,omitzero"`
	HasExec         bool         `json:"hasExec,omitzero"`
}

type NodeSession struct {
	Handle   string `json:"handle,omitzero"`
	Isolated bool   `json:"isolated,omitzero"`
}

type NodeCWD struct {
	Mode  string `json:"mode"`
	Value string `json:"value,omitzero"`
}

type FlowEdge struct {
	From   string      `json:"from"`
	To     string      `json:"to,omitzero"`
	Switch *SwitchEdge `json:"switch,omitzero"`
}

type SwitchEdge struct {
	On    string            `json:"on"`
	Cases map[string]string `json:"cases"`
}

type ArtifactRef struct {
	Path      string `json:"path"`
	MediaType string `json:"mediaType"`
	Bytes     int64  `json:"bytes,omitzero"`
	SHA256    string `json:"sha256"`
}

type TraceEvent struct {
	Seq       int64                      `json:"seq"`
	At        string                     `json:"at"`
	Scope     TraceScope                 `json:"scope"`
	Type      string                     `json:"type"`
	RunID     string                     `json:"runId"`
	NodeID    string                     `json:"nodeId,omitzero"`
	AttemptID string                     `json:"attemptId,omitzero"`
	SessionID string                     `json:"sessionId,omitzero"`
	Artifact  *ArtifactRef               `json:"artifact,omitzero"`
	Payload   map[string]json.RawMessage `json:"payload"`
}

type FlowRunState struct {
	RunID                string                        `json:"runId"`
	FlowName             string                        `json:"flowName"`
	RunTitle             string                        `json:"runTitle,omitzero"`
	FlowPath             string                        `json:"flowPath,omitzero"`
	StartedAt            string                        `json:"startedAt"`
	FinishedAt           string                        `json:"finishedAt,omitzero"`
	UpdatedAt            string                        `json:"updatedAt"`
	Status               RunStatus                     `json:"status"`
	Input                json.RawMessage               `json:"input,omitzero"`
	Outputs              map[string]json.RawMessage    `json:"outputs,omitzero"`
	Results              map[string]FlowNodeResult     `json:"results,omitzero"`
	Steps                []FlowStepRecord              `json:"steps,omitzero"`
	SessionBindings      map[string]FlowSessionBinding `json:"sessionBindings,omitzero"`
	CurrentNode          string                        `json:"currentNode,omitzero"`
	CurrentAttemptID     string                        `json:"currentAttemptId,omitzero"`
	CurrentNodeType      NodeType                      `json:"currentNodeType,omitzero"`
	CurrentNodeStartedAt string                        `json:"currentNodeStartedAt,omitzero"`
	LastHeartbeatAt      string                        `json:"lastHeartbeatAt,omitzero"`
	StatusDetail         string                        `json:"statusDetail,omitzero"`
	WaitingOn            string                        `json:"waitingOn,omitzero"`
	Error                string                        `json:"error,omitzero"`
}

type FlowNodeResult struct {
	AttemptID  string          `json:"attemptId"`
	NodeID     string          `json:"nodeId"`
	NodeType   NodeType        `json:"nodeType"`
	Outcome    NodeOutcome     `json:"outcome"`
	StartedAt  string          `json:"startedAt"`
	FinishedAt string          `json:"finishedAt"`
	DurationMs float64         `json:"durationMs"`
	Output     json.RawMessage `json:"output,omitzero"`
	Error      string          `json:"error,omitzero"`
}

type FlowStepRecord struct {
	AttemptID  string              `json:"attemptId"`
	NodeID     string              `json:"nodeId"`
	NodeType   NodeType            `json:"nodeType"`
	Outcome    NodeOutcome         `json:"outcome"`
	StartedAt  string              `json:"startedAt"`
	FinishedAt string              `json:"finishedAt"`
	PromptText *string             `json:"promptText"`
	RawText    *string             `json:"rawText"`
	Output     json.RawMessage     `json:"output,omitzero"`
	Error      string              `json:"error,omitzero"`
	Session    *FlowSessionBinding `json:"session"`
	Agent      json.RawMessage     `json:"agent,omitzero"`
	Trace      json.RawMessage     `json:"trace,omitzero"`
}

type FlowSessionBinding struct {
	Key            string `json:"key"`
	Handle         string `json:"handle"`
	BundleID       string `json:"bundleId"`
	Name           string `json:"name"`
	Profile        string `json:"profile,omitzero"`
	AgentName      string `json:"agentName"`
	AgentCommand   string `json:"agentCommand"`
	CWD            string `json:"cwd"`
	AcpXRecordID   string `json:"acpxRecordId"`
	ACPSessionID   string `json:"acpSessionId"`
	AgentSessionID string `json:"agentSessionId,omitzero"`
}

type SessionEvent struct {
	Seq       int64           `json:"seq"`
	At        string          `json:"at"`
	Direction string          `json:"direction"`
	Message   json.RawMessage `json:"message"`
}

type Bundle struct {
	Root     string
	Manifest Manifest
	Flow     *FlowSnapshot
	Trace    []TraceEvent
}
