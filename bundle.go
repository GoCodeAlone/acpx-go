package acpx

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

func LoadBundle(ctx context.Context, root string) (*Bundle, error) {
	manifest, err := readJSONFile[Manifest](ctx, filepath.Join(root, "manifest.json"))
	if err != nil {
		return nil, err
	}
	if err := ValidateManifest(manifest); err != nil {
		return nil, err
	}
	bundle := &Bundle{
		Root:     root,
		Manifest: manifest,
	}
	flowPath, err := resolveBundlePath(root, manifest.Paths.Flow)
	if err != nil {
		return nil, err
	}
	if _, statErr := os.Stat(flowPath); statErr == nil {
		flow, err := readJSONFile[FlowSnapshot](ctx, flowPath)
		if err != nil {
			return nil, err
		}
		if err := ValidateFlowSnapshot(flow); err != nil {
			return nil, err
		}
		bundle.Flow = &flow
	} else if !os.IsNotExist(statErr) {
		return nil, statErr
	}
	tracePath, err := resolveBundlePath(root, manifest.Paths.Trace)
	if err != nil {
		return nil, err
	}
	trace, err := ReadTraceFile(ctx, tracePath)
	if err != nil {
		return nil, err
	}
	if err := ValidateTrace(trace, manifest.Status); err != nil {
		return nil, err
	}
	for _, session := range manifest.Sessions {
		if err := validateDeclaredFile(root, session.BindingPath); err != nil {
			return nil, err
		}
		if err := validateDeclaredFile(root, session.RecordPath); err != nil {
			return nil, err
		}
		if err := validateDeclaredFile(root, session.EventsPath); err != nil {
			return nil, err
		}
	}
	bundle.Trace = trace
	return bundle, nil
}

func ValidateBundle(ctx context.Context, root string) error {
	_, err := LoadBundle(ctx, root)
	return err
}

func ReadTraceFile(ctx context.Context, filePath string) ([]TraceEvent, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return ReadTrace(ctx, file)
}

func ReadTrace(ctx context.Context, r io.Reader) ([]TraceEvent, error) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	var events []TraceEvent
	for scanner.Scan() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var event TraceEvent
		if err := json.Unmarshal(line, &event); err != nil {
			return nil, fmt.Errorf("decode trace line %d: %w", len(events)+1, err)
		}
		events = append(events, event)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return events, nil
}

func resolveBundlePath(root, relativePath string) (string, error) {
	if err := ValidateBundlePath(relativePath); err != nil {
		return "", err
	}
	return filepath.Join(root, filepath.FromSlash(relativePath)), nil
}

func readJSONFile[T any](ctx context.Context, filePath string) (T, error) {
	var value T
	if err := ctx.Err(); err != nil {
		return value, err
	}
	data, err := os.ReadFile(filePath)
	if err != nil {
		return value, err
	}
	if err := json.Unmarshal(data, &value); err != nil {
		return value, fmt.Errorf("decode %s: %w", filePath, err)
	}
	return value, nil
}

func validateDeclaredFile(root, relativePath string) error {
	filePath, err := resolveBundlePath(root, relativePath)
	if err != nil {
		return err
	}
	info, err := os.Stat(filePath)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return fmt.Errorf("%s is a directory", relativePath)
	}
	return nil
}
