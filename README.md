# acpx-go

Go-native ACPX durable-format compatibility library.

`acpx-go` reads and validates ACPX flow run bundles without requiring a
TypeScript runtime. It targets the durable replay/archive surface used by
ACPX-compatible tools:

- `manifest.json`
- `flow.json`
- `trace.ndjson`
- `projections/run.json`
- `projections/live.json`
- `projections/steps.json`
- `sessions/*`
- `artifacts/*`

The package is intentionally small. It does not execute `.flow.ts` files and it
does not implement an ACP transport. Hosts such as `ratchet-cli` remain
responsible for agent execution, policy decisions, and CLI UX.

## Install

```sh
go get github.com/GoCodeAlone/acpx-go
```

## Example

```go
bundle, err := acpx.LoadBundle(ctx, "/path/to/run")
if err != nil {
    return err
}
fmt.Println(bundle.Manifest.RunID)
```

## Compatibility

This repository tracks upstream ACPX durable bundle compatibility through typed
Go validators and golden fixtures. Optional upstream TypeScript fixture
generation lives in compatibility tests only; normal Go tests do not require
Node or pnpm.
