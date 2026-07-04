package flowjson

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	acpx "github.com/GoCodeAlone/acpx-go"
)

func (def Definition) Validate() error {
	if def.FormatVersion != FormatVersion {
		return fmt.Errorf("%w: format_version must be %d", ErrInvalidDefinition, FormatVersion)
	}
	if strings.TrimSpace(def.StartAt) == "" {
		return fmt.Errorf("%w: start_at is required", ErrInvalidDefinition)
	}
	if len(def.Nodes) == 0 {
		return fmt.Errorf("%w: at least one node is required", ErrInvalidDefinition)
	}
	if err := validatePermissions(def.Requires); err != nil {
		return err
	}
	nodes := make(map[string]Node, len(def.Nodes))
	for _, node := range def.Nodes {
		if err := validateNode(node, nodes); err != nil {
			return err
		}
		nodes[node.ID] = node
	}
	if _, ok := nodes[def.StartAt]; !ok {
		return fmt.Errorf("%w: start_at node %s does not exist", ErrInvalidDefinition, def.StartAt)
	}
	graph := make(map[string][]string, len(nodes))
	for _, edge := range def.Edges {
		targets, err := validateEdge(edge, nodes)
		if err != nil {
			return err
		}
		for _, target := range targets {
			if target == def.StartAt {
				return fmt.Errorf("%w: edge into start_at node %s is not allowed", ErrInvalidDefinition, def.StartAt)
			}
		}
		graph[edge.From] = append(graph[edge.From], targets...)
	}
	for _, targets := range graph {
		sort.Strings(targets)
	}
	for id := range nodes {
		if hasCycle(id, graph, map[string]bool{}, map[string]bool{}) {
			return fmt.Errorf("%w: graph contains cycle", ErrInvalidDefinition)
		}
	}
	if reachable := reachableNodes(def.StartAt, graph); len(reachable) != len(nodes) {
		return fmt.Errorf("%w: graph contains unreachable nodes", ErrInvalidDefinition)
	}
	return nil
}

func (def Definition) ExecutionOrder() ([]string, error) {
	if err := def.Validate(); err != nil {
		return nil, err
	}
	graph := map[string][]string{}
	indegree := map[string]int{}
	for _, node := range def.Nodes {
		indegree[node.ID] = 0
	}
	for _, edge := range def.Edges {
		for _, target := range edgeTargets(edge) {
			graph[edge.From] = append(graph[edge.From], target)
			indegree[target]++
		}
	}
	for from := range graph {
		sort.Strings(graph[from])
	}
	ready := []string{def.StartAt}
	queued := map[string]bool{def.StartAt: true}
	order := make([]string, 0, len(def.Nodes))
	for len(ready) > 0 {
		id := ready[0]
		ready = ready[1:]
		order = append(order, id)
		for _, next := range graph[id] {
			indegree[next]--
			if indegree[next] == 0 && !queued[next] {
				ready = append(ready, next)
				queued[next] = true
				sort.Strings(ready)
			}
		}
	}
	return order, nil
}

func (def Definition) ToSnapshot() (acpx.FlowSnapshot, error) {
	if err := def.Validate(); err != nil {
		return acpx.FlowSnapshot{}, err
	}
	nodes := make(map[string]acpx.NodeSnapshot, len(def.Nodes))
	for _, node := range def.Nodes {
		snapshot := acpx.NodeSnapshot{NodeType: acpx.NodeType(node.Type)}
		switch node.Type {
		case NodeTypeACP:
			snapshot.HasPrompt = true
			if node.Agent != "" {
				snapshot.Profile = node.Agent
			}
			if node.Session != "" {
				snapshot.Session = &acpx.NodeSession{Handle: node.Session}
			}
		case NodeTypeAction:
			snapshot.HasExec = true
			snapshot.ActionExecution = "runtime"
		case NodeTypeCompute:
			snapshot.HasRun = true
		case NodeTypeCheckpoint:
			snapshot.StatusDetail = "checkpoint"
		}
		if node.Cwd != "" {
			snapshot.CWD = &acpx.NodeCWD{Mode: "path", Value: node.Cwd}
		}
		nodes[node.ID] = snapshot
	}
	permissions, err := snapshotPermissions(def)
	if err != nil {
		return acpx.FlowSnapshot{}, err
	}
	return acpx.FlowSnapshot{
		Schema:      acpx.SchemaFlowDefinitionSnapshotV1,
		Name:        firstNonEmpty(def.Name, "flow"),
		Permissions: permissions,
		StartAt:     def.StartAt,
		Nodes:       nodes,
		Edges:       snapshotEdges(def.Edges),
	}, nil
}

func validateNode(node Node, existing map[string]Node) error {
	if strings.TrimSpace(node.ID) == "" {
		return fmt.Errorf("%w: node id is required", ErrInvalidDefinition)
	}
	if !safeIdentifier(node.ID) {
		return fmt.Errorf("%w: unsafe node id %s", ErrInvalidDefinition, node.ID)
	}
	if _, exists := existing[node.ID]; exists {
		return fmt.Errorf("%w: duplicate node %s", ErrInvalidDefinition, node.ID)
	}
	if err := validatePermissions(node.Requires); err != nil {
		return err
	}
	if node.Session != "" && !safeIdentifier(node.Session) {
		return fmt.Errorf("%w: unsafe session handle %s", ErrInvalidDefinition, node.Session)
	}
	switch node.Type {
	case NodeTypeACP:
		if strings.TrimSpace(node.Prompt) == "" {
			return fmt.Errorf("%w: acp node %s prompt is required", ErrInvalidDefinition, node.ID)
		}
	case NodeTypeAction:
		if strings.TrimSpace(node.Command) == "" {
			return fmt.Errorf("%w: action node %s command is required", ErrInvalidDefinition, node.ID)
		}
	case NodeTypeCompute:
		hasValue := len(node.Value) > 0
		hasSelect := strings.TrimSpace(node.Select) != ""
		if hasValue == hasSelect {
			return fmt.Errorf("%w: compute node %s must set exactly one of value or select", ErrInvalidDefinition, node.ID)
		}
	case NodeTypeCheckpoint:
		return nil
	default:
		return fmt.Errorf("%w: unknown node type %s", ErrInvalidDefinition, node.Type)
	}
	return nil
}

func validateEdge(edge Edge, nodes map[string]Node) ([]string, error) {
	if strings.TrimSpace(edge.From) == "" {
		return nil, fmt.Errorf("%w: edge from is required", ErrInvalidDefinition)
	}
	if _, ok := nodes[edge.From]; !ok {
		return nil, fmt.Errorf("%w: edge from node %s does not exist", ErrInvalidDefinition, edge.From)
	}
	hasTo := strings.TrimSpace(edge.To) != ""
	hasSwitch := edge.Switch != nil
	if hasTo == hasSwitch {
		return nil, fmt.Errorf("%w: edge from %s must define exactly one of to or switch", ErrInvalidDefinition, edge.From)
	}
	if hasTo {
		if _, ok := nodes[edge.To]; !ok {
			return nil, fmt.Errorf("%w: edge to node %s does not exist", ErrInvalidDefinition, edge.To)
		}
		return []string{edge.To}, nil
	}
	if strings.TrimSpace(edge.Switch.On) == "" {
		return nil, fmt.Errorf("%w: switch edge from %s requires on", ErrInvalidDefinition, edge.From)
	}
	if len(edge.Switch.Cases) == 0 {
		return nil, fmt.Errorf("%w: switch edge from %s requires cases", ErrInvalidDefinition, edge.From)
	}
	targets := make([]string, 0, len(edge.Switch.Cases))
	for label, target := range edge.Switch.Cases {
		if strings.TrimSpace(label) == "" {
			return nil, fmt.Errorf("%w: switch edge from %s has empty case", ErrInvalidDefinition, edge.From)
		}
		if _, ok := nodes[target]; !ok {
			return nil, fmt.Errorf("%w: switch edge from %s case %s target %s does not exist", ErrInvalidDefinition, edge.From, label, target)
		}
		targets = append(targets, target)
	}
	sort.Strings(targets)
	return targets, nil
}

func validatePermissions(values []string) error {
	for _, value := range values {
		if !safePermission(value) {
			return fmt.Errorf("%w: unsafe permission %s", ErrInvalidDefinition, value)
		}
	}
	return nil
}

func edgeTargets(edge Edge) []string {
	if edge.To != "" {
		return []string{edge.To}
	}
	if edge.Switch == nil {
		return nil
	}
	targets := make([]string, 0, len(edge.Switch.Cases))
	for _, target := range edge.Switch.Cases {
		targets = append(targets, target)
	}
	sort.Strings(targets)
	return targets
}

func snapshotEdges(edges []Edge) []acpx.FlowEdge {
	out := make([]acpx.FlowEdge, 0, len(edges))
	for _, edge := range edges {
		snapshot := acpx.FlowEdge{From: edge.From, To: edge.To}
		if edge.Switch != nil {
			cases := make(map[string]string, len(edge.Switch.Cases))
			for label, target := range edge.Switch.Cases {
				cases[label] = target
			}
			snapshot.Switch = &acpx.SwitchEdge{On: edge.Switch.On, Cases: cases}
		}
		out = append(out, snapshot)
	}
	return out
}

func snapshotPermissions(def Definition) ([]byte, error) {
	nodePermissions := make(map[string][]string)
	for _, node := range def.Nodes {
		if len(node.Requires) > 0 {
			nodePermissions[node.ID] = append([]string(nil), node.Requires...)
		}
	}
	if len(def.Requires) == 0 && len(nodePermissions) == 0 {
		return nil, nil
	}
	payload := struct {
		Requires []string            `json:"requires,omitempty"`
		Nodes    map[string][]string `json:"nodes,omitempty"`
	}{
		Requires: append([]string(nil), def.Requires...),
		Nodes:    nodePermissions,
	}
	return json.Marshal(payload)
}

func hasCycle(node string, graph map[string][]string, visiting, visited map[string]bool) bool {
	if visiting[node] {
		return true
	}
	if visited[node] {
		return false
	}
	visiting[node] = true
	for _, next := range graph[node] {
		if hasCycle(next, graph, visiting, visited) {
			return true
		}
	}
	visiting[node] = false
	visited[node] = true
	return false
}

func reachableNodes(start string, graph map[string][]string) map[string]bool {
	reachable := map[string]bool{}
	var walk func(string)
	walk = func(id string) {
		if reachable[id] {
			return
		}
		reachable[id] = true
		for _, next := range graph[id] {
			walk(next)
		}
	}
	walk(start)
	return reachable
}

func safeIdentifier(id string) bool {
	if id == "" || strings.TrimSpace(id) != id || id == "." || id == ".." {
		return false
	}
	return id == filepath.Base(id) && !strings.ContainsAny(id, `/\`)
}

func safePermission(value string) bool {
	if value == "" || strings.TrimSpace(value) != value {
		return false
	}
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' || r == ':' {
			continue
		}
		return false
	}
	return true
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
