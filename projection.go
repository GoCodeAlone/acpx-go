package acpx

import "fmt"

type TraceProjection struct {
	RunID         string
	EventCount    int
	SessionCount  int
	ArtifactCount int
	Attempts      map[string]TraceAttempt
}

type TraceAttempt struct {
	NodeID      string
	Started     bool
	Completed   bool
	OutcomeType string
}

func RebuildTraceProjection(events []TraceEvent) (TraceProjection, error) {
	projection := TraceProjection{
		Attempts: map[string]TraceAttempt{},
	}
	for _, event := range events {
		if projection.RunID == "" {
			projection.RunID = event.RunID
		}
		if projection.RunID != "" && event.RunID != projection.RunID {
			return TraceProjection{}, fmt.Errorf("trace contains multiple run ids: %q and %q", projection.RunID, event.RunID)
		}
		projection.EventCount++
		if event.SessionID != "" && event.Type == "session_bound" {
			projection.SessionCount++
		}
		if event.Artifact != nil || event.Type == "artifact_written" {
			projection.ArtifactCount++
		}
		if event.AttemptID == "" {
			continue
		}
		attempt := projection.Attempts[event.AttemptID]
		if attempt.NodeID == "" {
			attempt.NodeID = event.NodeID
		}
		switch event.Type {
		case "node_started":
			attempt.Started = true
		case "node_outcome":
			attempt.Completed = true
			attempt.OutcomeType = event.Type
		}
		projection.Attempts[event.AttemptID] = attempt
	}
	return projection, nil
}
