package acpx

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestUpstreamGeneratedFixturesValidate(t *testing.T) {
	fixtures := []string{"branch", "shell", "acp-session"}
	for _, fixture := range fixtures {
		t.Run(fixture, func(t *testing.T) {
			bundle, err := LoadBundle(t.Context(), filepath.Join("testdata", "upstream", fixture))
			if err != nil {
				t.Fatalf("LoadBundle(%s) error = %v", fixture, err)
			}
			projection, err := RebuildTraceProjection(bundle.Trace)
			if err != nil {
				t.Fatalf("RebuildTraceProjection() error = %v", err)
			}
			if projection.RunID != fixture {
				t.Fatalf("projection RunID = %q, want %q", projection.RunID, fixture)
			}
			if projection.EventCount != len(bundle.Trace) {
				t.Fatalf("projection EventCount = %d, want %d", projection.EventCount, len(bundle.Trace))
			}
			if len(projection.Attempts) == 0 {
				t.Fatalf("projection attempts empty")
			}
		})
	}
}

func TestUpstreamACPFixtureIncludesBundledSession(t *testing.T) {
	bundle, err := LoadBundle(t.Context(), filepath.Join("testdata", "upstream", "acp-session"))
	if err != nil {
		t.Fatalf("LoadBundle() error = %v", err)
	}
	if len(bundle.Manifest.Sessions) != 1 {
		t.Fatalf("session count = %d, want 1", len(bundle.Manifest.Sessions))
	}
	events, err := ReadTraceFile(t.Context(), filepath.Join("testdata", "upstream", "acp-session", bundle.Manifest.Sessions[0].EventsPath))
	if err != nil {
		t.Fatalf("ReadTraceFile(session events) error = %v", err)
	}
	if len(events) == 0 {
		t.Fatalf("session events empty")
	}
}

func TestACPMetadataFixtureContainsCoreMethods(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "acp", "v1", "meta.json"))
	if err != nil {
		t.Fatal(err)
	}
	var meta struct {
		Version       int               `json:"version"`
		AgentMethods  map[string]string `json:"agentMethods"`
		ClientMethods map[string]string `json:"clientMethods"`
	}
	if err := json.Unmarshal(data, &meta); err != nil {
		t.Fatal(err)
	}
	if meta.Version != 1 {
		t.Fatalf("version = %d, want 1", meta.Version)
	}
	for _, method := range []string{"initialize", "session/new", "session/prompt", "session/cancel"} {
		if !slices.Contains(slices.Collect(maps.Values(meta.AgentMethods)), method) {
			t.Fatalf("agent method %q missing from ACP metadata", method)
		}
	}
	for _, method := range []string{"session/request_permission", "session/update"} {
		if !slices.Contains(slices.Collect(maps.Values(meta.ClientMethods)), method) {
			t.Fatalf("client method %q missing from ACP metadata", method)
		}
	}
}
