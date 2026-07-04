package acpx

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadBundleValidatesUpstreamShapedBundle(t *testing.T) {
	root := writeValidBundle(t)
	bundle, err := LoadBundle(t.Context(), root)
	if err != nil {
		t.Fatalf("LoadBundle() error = %v", err)
	}
	if bundle.Manifest.Schema != SchemaFlowRunBundleV1 {
		t.Fatalf("manifest schema = %q", bundle.Manifest.Schema)
	}
	if bundle.Flow == nil || bundle.Flow.Schema != SchemaFlowDefinitionSnapshotV1 {
		t.Fatalf("flow snapshot not loaded: %#v", bundle.Flow)
	}
	if got := len(bundle.Trace); got != 3 {
		t.Fatalf("trace event count = %d, want 3", got)
	}
}

func TestLoadBundleRejectsUnsafeManifestPath(t *testing.T) {
	root := writeValidBundle(t)
	manifest := readManifest(t, root)
	manifest.Paths.Trace = "../trace.ndjson"
	writeJSON(t, filepath.Join(root, "manifest.json"), manifest)

	_, err := LoadBundle(t.Context(), root)
	if !errors.Is(err, ErrUnsafePath) {
		t.Fatalf("LoadBundle() error = %v, want ErrUnsafePath", err)
	}
}

func TestLoadBundleRejectsUnsafeSessionPath(t *testing.T) {
	root := writeValidBundle(t)
	manifest := readManifest(t, root)
	manifest.Sessions[0].EventsPath = "artifacts/events.ndjson"
	writeJSON(t, filepath.Join(root, "manifest.json"), manifest)

	_, err := LoadBundle(t.Context(), root)
	if err == nil || !strings.Contains(err.Error(), "outside sessionsDir") {
		t.Fatalf("LoadBundle() error = %v, want outside sessionsDir", err)
	}
}

func TestValidateTraceRejectsNonMonotonicSequence(t *testing.T) {
	events := []TraceEvent{
		traceEvent(1, "run_started", "", TraceScopeRun),
		traceEvent(3, "node_started", "node#1", TraceScopeNode),
	}
	err := ValidateTrace(events, RunStatusRunning)
	if err == nil || !strings.Contains(err.Error(), "seq = 3") {
		t.Fatalf("ValidateTrace() error = %v, want seq error", err)
	}
}

func TestValidateTraceRequiresTerminalOutcomeForFinishedRun(t *testing.T) {
	events := []TraceEvent{
		traceEvent(1, "run_started", "", TraceScopeRun),
		traceEvent(2, "node_started", "node#1", TraceScopeNode),
	}
	err := ValidateTrace(events, RunStatusComplete)
	if err == nil || !strings.Contains(err.Error(), "missing terminal node_outcome") {
		t.Fatalf("ValidateTrace() error = %v, want missing outcome", err)
	}
}

func TestValidateBundlePathRejectsMixedSeparators(t *testing.T) {
	err := ValidateBundlePath(`sessions\main\events.ndjson`)
	if !errors.Is(err, ErrUnsafePath) {
		t.Fatalf("ValidateBundlePath() error = %v, want ErrUnsafePath", err)
	}
}

func TestReadTraceHonorsContext(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := ReadTrace(ctx, strings.NewReader(`{"seq":1}`+"\n"))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("ReadTrace() error = %v, want context.Canceled", err)
	}
}

func writeValidBundle(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	mustMkdir(t, root, "projections", "sessions/main-123", "artifacts")
	manifest := Manifest{
		Schema:      SchemaFlowRunBundleV1,
		RunID:       "run-123",
		FlowName:    "example",
		StartedAt:   "2026-07-04T00:00:00Z",
		FinishedAt:  "2026-07-04T00:00:02Z",
		Status:      RunStatusComplete,
		TraceSchema: SchemaFlowTraceEventV1,
		Paths: ManifestPaths{
			Flow:            DefaultFlowPath,
			Trace:           DefaultTracePath,
			RunProjection:   DefaultRunProjectionPath,
			LiveProjection:  DefaultLiveProjectionPath,
			StepsProjection: DefaultStepsProjectionPath,
			SessionsDir:     DefaultSessionsDir,
			ArtifactsDir:    DefaultArtifactsDir,
		},
		Sessions: []ManifestSessionEntry{{
			ID:          "main-123",
			Handle:      "main",
			BindingPath: "sessions/main-123/binding.json",
			RecordPath:  "sessions/main-123/record.json",
			EventsPath:  "sessions/main-123/events.ndjson",
		}},
	}
	flow := FlowSnapshot{
		Schema:  SchemaFlowDefinitionSnapshotV1,
		Name:    "example",
		StartAt: "start",
		Nodes: map[string]NodeSnapshot{
			"start": {NodeType: NodeTypeCompute, HasRun: true},
		},
	}
	state := FlowRunState{
		RunID:           manifest.RunID,
		FlowName:        manifest.FlowName,
		StartedAt:       manifest.StartedAt,
		FinishedAt:      manifest.FinishedAt,
		UpdatedAt:       manifest.FinishedAt,
		Status:          manifest.Status,
		Outputs:         map[string]json.RawMessage{},
		Results:         map[string]FlowNodeResult{},
		SessionBindings: map[string]FlowSessionBinding{},
	}
	events := []TraceEvent{
		traceEvent(1, "run_started", "", TraceScopeRun),
		traceEvent(2, "node_started", "start#1", TraceScopeNode),
		traceEvent(3, "node_outcome", "start#1", TraceScopeNode),
	}
	writeJSON(t, filepath.Join(root, "manifest.json"), manifest)
	writeJSON(t, filepath.Join(root, "flow.json"), flow)
	writeJSON(t, filepath.Join(root, "projections/run.json"), state)
	writeJSON(t, filepath.Join(root, "projections/live.json"), state)
	writeJSON(t, filepath.Join(root, "projections/steps.json"), []FlowStepRecord{})
	writeJSON(t, filepath.Join(root, "sessions/main-123/binding.json"), manifest.Sessions[0])
	writeJSON(t, filepath.Join(root, "sessions/main-123/record.json"), map[string]string{"schema": SchemaSessionV1})
	writeTrace(t, filepath.Join(root, "trace.ndjson"), events)
	writeTrace(t, filepath.Join(root, "sessions/main-123/events.ndjson"), nil)
	return root
}

func traceEvent(seq int64, eventType, attemptID string, scope TraceScope) TraceEvent {
	event := TraceEvent{
		Seq:     seq,
		At:      "2026-07-04T00:00:00Z",
		Scope:   scope,
		Type:    eventType,
		RunID:   "run-123",
		Payload: map[string]json.RawMessage{},
	}
	if attemptID != "" {
		event.NodeID = "start"
		event.AttemptID = attemptID
	}
	return event
}

func readManifest(t *testing.T, root string) Manifest {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest Manifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	return manifest
}

func mustMkdir(t *testing.T, root string, dirs ...string) {
	t.Helper()
	for _, dir := range dirs {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func writeJSON(t *testing.T, filePath string, value any) {
	t.Helper()
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(filePath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filePath, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func writeTrace(t *testing.T, filePath string, events []TraceEvent) {
	t.Helper()
	var builder strings.Builder
	for _, event := range events {
		data, err := json.Marshal(event)
		if err != nil {
			t.Fatal(err)
		}
		builder.Write(data)
		builder.WriteByte('\n')
	}
	if err := os.WriteFile(filePath, []byte(builder.String()), 0o600); err != nil {
		t.Fatal(err)
	}
}
