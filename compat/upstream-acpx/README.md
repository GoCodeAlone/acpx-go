# Upstream ACPX Fixture Generation

This directory contains the opt-in compatibility fixture generator. It is not
part of normal `go test ./...` and it must not become a runtime dependency.

Prerequisites:

- Node 22+
- pnpm
- an ACPX checkout pinned to the commit recorded in `upstream.json`

Regenerate fixtures:

```sh
git clone https://github.com/openclaw/acpx /tmp/acpx-upstream
git -C /tmp/acpx-upstream checkout "$(jq -r .commit compat/upstream-acpx/upstream.json)"
pnpm --dir /tmp/acpx-upstream install --frozen-lockfile
pnpm --dir /tmp/acpx-upstream run build:quiet
node compat/upstream-acpx/generate-fixtures.mjs /tmp/acpx-upstream
go test ./...
```

The generated bundles are normalized so stable Go tests can compare and validate
them without depending on wall-clock timestamps or random run ids.
