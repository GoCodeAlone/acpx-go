package acpx

import (
	"errors"
	"fmt"
	"path"
	"strings"
)

var (
	ErrInvalidBundle = errors.New("invalid acpx bundle")
	ErrUnsafePath    = errors.New("unsafe acpx bundle path")
)

func ValidateManifest(m Manifest) error {
	var problems []error
	if m.Schema != SchemaFlowRunBundleV1 {
		problems = append(problems, fmt.Errorf("manifest schema = %q, want %q", m.Schema, SchemaFlowRunBundleV1))
	}
	if strings.TrimSpace(m.RunID) == "" {
		problems = append(problems, errors.New("manifest runId is required"))
	}
	if strings.TrimSpace(m.FlowName) == "" {
		problems = append(problems, errors.New("manifest flowName is required"))
	}
	if strings.TrimSpace(m.StartedAt) == "" {
		problems = append(problems, errors.New("manifest startedAt is required"))
	}
	if !validRunStatus(m.Status) {
		problems = append(problems, fmt.Errorf("manifest status %q is not supported", m.Status))
	}
	if m.TraceSchema != SchemaFlowTraceEventV1 {
		problems = append(problems, fmt.Errorf("manifest traceSchema = %q, want %q", m.TraceSchema, SchemaFlowTraceEventV1))
	}
	problems = append(problems, validateManifestPaths(m.Paths)...)
	for _, session := range m.Sessions {
		problems = append(problems, validateSessionEntry(session, m.Paths.SessionsDir)...)
	}
	return joinProblems(problems)
}

func ValidateFlowSnapshot(snapshot FlowSnapshot) error {
	var problems []error
	if snapshot.Schema != SchemaFlowDefinitionSnapshotV1 {
		problems = append(problems, fmt.Errorf("flow schema = %q, want %q", snapshot.Schema, SchemaFlowDefinitionSnapshotV1))
	}
	if strings.TrimSpace(snapshot.Name) == "" {
		problems = append(problems, errors.New("flow name is required"))
	}
	if strings.TrimSpace(snapshot.StartAt) == "" {
		problems = append(problems, errors.New("flow startAt is required"))
	}
	if len(snapshot.Nodes) == 0 {
		problems = append(problems, errors.New("flow nodes are required"))
	}
	if snapshot.StartAt != "" && len(snapshot.Nodes) > 0 {
		if _, ok := snapshot.Nodes[snapshot.StartAt]; !ok {
			problems = append(problems, fmt.Errorf("flow startAt %q does not reference a node", snapshot.StartAt))
		}
	}
	for id, node := range snapshot.Nodes {
		if strings.TrimSpace(id) == "" {
			problems = append(problems, errors.New("flow node id must not be empty"))
		}
		if !validNodeType(node.NodeType) {
			problems = append(problems, fmt.Errorf("flow node %q has unsupported nodeType %q", id, node.NodeType))
		}
	}
	for i, edge := range snapshot.Edges {
		problems = append(problems, validateEdge(i, edge, snapshot.Nodes)...)
	}
	return joinProblems(problems)
}

func ValidateTrace(events []TraceEvent, status RunStatus) error {
	var problems []error
	seenStarted := map[string]int{}
	seenOutcome := map[string]int{}
	for i, event := range events {
		wantSeq := int64(i + 1)
		if event.Seq != wantSeq {
			problems = append(problems, fmt.Errorf("trace event %d seq = %d, want %d", i, event.Seq, wantSeq))
		}
		if strings.TrimSpace(event.At) == "" {
			problems = append(problems, fmt.Errorf("trace event %d at is required", i))
		}
		if strings.TrimSpace(event.RunID) == "" {
			problems = append(problems, fmt.Errorf("trace event %d runId is required", i))
		}
		if !validTraceScope(event.Scope) {
			problems = append(problems, fmt.Errorf("trace event %d has unsupported scope %q", i, event.Scope))
		}
		if strings.TrimSpace(event.Type) == "" {
			problems = append(problems, fmt.Errorf("trace event %d type is required", i))
		}
		if event.Payload == nil {
			problems = append(problems, fmt.Errorf("trace event %d payload is required", i))
		}
		if event.Artifact != nil {
			if err := ValidateArtifactRef(*event.Artifact); err != nil {
				problems = append(problems, fmt.Errorf("trace event %d artifact: %w", i, err))
			}
		}
		switch event.Type {
		case "node_started":
			if event.AttemptID == "" {
				problems = append(problems, fmt.Errorf("trace event %d node_started attemptId is required", i))
			} else {
				seenStarted[event.AttemptID]++
			}
		case "node_outcome":
			if event.AttemptID == "" {
				problems = append(problems, fmt.Errorf("trace event %d node_outcome attemptId is required", i))
			} else {
				seenOutcome[event.AttemptID]++
			}
		}
	}
	for attemptID, count := range seenStarted {
		if count != 1 {
			problems = append(problems, fmt.Errorf("attempt %q has %d node_started events", attemptID, count))
		}
	}
	for attemptID, count := range seenOutcome {
		if count != 1 {
			problems = append(problems, fmt.Errorf("attempt %q has %d node_outcome events", attemptID, count))
		}
	}
	if status != RunStatusRunning && status != RunStatusWaiting {
		for attemptID := range seenStarted {
			if seenOutcome[attemptID] == 0 {
				problems = append(problems, fmt.Errorf("attempt %q is missing terminal node_outcome", attemptID))
			}
		}
	}
	return joinProblems(problems)
}

func ValidateArtifactRef(ref ArtifactRef) error {
	var problems []error
	if err := ValidateBundlePath(ref.Path); err != nil {
		problems = append(problems, err)
	}
	if strings.TrimSpace(ref.MediaType) == "" {
		problems = append(problems, errors.New("mediaType is required"))
	}
	if strings.TrimSpace(ref.SHA256) == "" {
		problems = append(problems, errors.New("sha256 is required"))
	}
	return joinProblems(problems)
}

func ValidateBundlePath(value string) error {
	p := strings.TrimSpace(value)
	switch {
	case p == "":
		return fmt.Errorf("%w: path is empty", ErrUnsafePath)
	case strings.Contains(p, "\\"):
		return fmt.Errorf("%w: %q contains backslash separators", ErrUnsafePath, value)
	case path.IsAbs(p):
		return fmt.Errorf("%w: %q is absolute", ErrUnsafePath, value)
	}
	clean := path.Clean(p)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || clean != p {
		return fmt.Errorf("%w: %q is not a clean relative path", ErrUnsafePath, value)
	}
	return nil
}

func validateManifestPaths(paths ManifestPaths) []error {
	fields := map[string]string{
		"flow":            paths.Flow,
		"trace":           paths.Trace,
		"runProjection":   paths.RunProjection,
		"liveProjection":  paths.LiveProjection,
		"stepsProjection": paths.StepsProjection,
		"sessionsDir":     paths.SessionsDir,
		"artifactsDir":    paths.ArtifactsDir,
	}
	var problems []error
	for name, value := range fields {
		if err := ValidateBundlePath(value); err != nil {
			problems = append(problems, fmt.Errorf("manifest paths.%s: %w", name, err))
		}
	}
	return problems
}

func validateSessionEntry(entry ManifestSessionEntry, sessionsDir string) []error {
	var problems []error
	if strings.TrimSpace(entry.ID) == "" {
		problems = append(problems, errors.New("manifest session id is required"))
	}
	if strings.TrimSpace(entry.Handle) == "" {
		problems = append(problems, errors.New("manifest session handle is required"))
	}
	for name, value := range map[string]string{
		"bindingPath": entry.BindingPath,
		"recordPath":  entry.RecordPath,
		"eventsPath":  entry.EventsPath,
	} {
		if err := ValidateBundlePath(value); err != nil {
			problems = append(problems, fmt.Errorf("manifest session %s: %w", name, err))
			continue
		}
		if sessionsDir != "" && !strings.HasPrefix(value, sessionsDir+"/") {
			problems = append(problems, fmt.Errorf("manifest session %s %q is outside sessionsDir %q", name, value, sessionsDir))
		}
	}
	return problems
}

func validateEdge(i int, edge FlowEdge, nodes map[string]NodeSnapshot) []error {
	var problems []error
	if strings.TrimSpace(edge.From) == "" {
		problems = append(problems, fmt.Errorf("edge %d from is required", i))
	} else if _, ok := nodes[edge.From]; !ok {
		problems = append(problems, fmt.Errorf("edge %d from %q does not reference a node", i, edge.From))
	}
	hasTo := strings.TrimSpace(edge.To) != ""
	hasSwitch := edge.Switch != nil
	if hasTo == hasSwitch {
		problems = append(problems, fmt.Errorf("edge %d must define exactly one of to or switch", i))
		return problems
	}
	if hasTo {
		if _, ok := nodes[edge.To]; !ok {
			problems = append(problems, fmt.Errorf("edge %d to %q does not reference a node", i, edge.To))
		}
		return problems
	}
	if strings.TrimSpace(edge.Switch.On) == "" {
		problems = append(problems, fmt.Errorf("edge %d switch.on is required", i))
	}
	if len(edge.Switch.Cases) == 0 {
		problems = append(problems, fmt.Errorf("edge %d switch.cases is required", i))
	}
	for label, target := range edge.Switch.Cases {
		if strings.TrimSpace(label) == "" {
			problems = append(problems, fmt.Errorf("edge %d switch case label is empty", i))
		}
		if _, ok := nodes[target]; !ok {
			problems = append(problems, fmt.Errorf("edge %d switch case %q target %q does not reference a node", i, label, target))
		}
	}
	return problems
}

func validRunStatus(status RunStatus) bool {
	switch status {
	case RunStatusRunning, RunStatusWaiting, RunStatusComplete, RunStatusFailed, RunStatusTimedOut:
		return true
	default:
		return false
	}
}

func validNodeType(nodeType NodeType) bool {
	switch nodeType {
	case NodeTypeACP, NodeTypeCompute, NodeTypeAction, NodeTypeCheckpoint:
		return true
	default:
		return false
	}
}

func validTraceScope(scope TraceScope) bool {
	switch scope {
	case TraceScopeRun, TraceScopeNode, TraceScopeACP, TraceScopeAction, TraceScopeSession, TraceScopeArtifact:
		return true
	default:
		return false
	}
}

func joinProblems(problems []error) error {
	if len(problems) == 0 {
		return nil
	}
	return fmt.Errorf("%w: %w", ErrInvalidBundle, errors.Join(problems...))
}
