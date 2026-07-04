#!/usr/bin/env node
import fs from "node:fs/promises";
import os from "node:os";
import path from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

const scriptDir = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(scriptDir, "../..");
const upstream = path.resolve(process.argv[2] ?? "");

if (!upstream) {
  throw new Error("usage: node compat/upstream-acpx/generate-fixtures.mjs <acpx-upstream-dir>");
}

const upstreamMeta = JSON.parse(
  await fs.readFile(path.join(scriptDir, "upstream.json"), "utf8"),
);
const packageJSON = JSON.parse(await fs.readFile(path.join(upstream, "package.json"), "utf8"));
if (packageJSON.version !== upstreamMeta.version) {
  throw new Error(`upstream package version ${packageJSON.version} does not match ${upstreamMeta.version}`);
}

const flowsModule = await import(pathToFileURL(path.join(upstream, "dist/flows.js")).href);
const { FlowRunner, defineFlow, acp, compute, shell, extractJsonObject } = flowsModule;
const outputRoot = await fs.mkdtemp(path.join(os.tmpdir(), "acpx-go-upstream-fixtures-"));
const fixtureRoot = path.join(repoRoot, "testdata/upstream");
await fs.rm(fixtureRoot, { recursive: true, force: true });
await fs.mkdir(fixtureRoot, { recursive: true });

const agentCommand = `pnpm --dir ${JSON.stringify(upstream)} exec tsx test/mock-agent.ts --supports-load-session`;

await generateFixture("branch", defineFlow({
  name: "go-compat-branch",
  startAt: "classify",
  nodes: {
    classify: compute({
      run: ({ input }) => {
        const route = input && typeof input === "object" && input.route === "right" ? "right" : "left";
        return { route };
      },
    }),
    left: compute({ run: () => ({ lane: "left" }) }),
    right: compute({ run: () => ({ lane: "right" }) }),
  },
  edges: [{
    from: "classify",
    switch: {
      on: "$.route",
      cases: {
        left: "left",
        right: "right",
      },
    },
  }],
}), { route: "left" });

await generateFixture("shell", defineFlow({
  name: "go-compat-shell",
  startAt: "shell_step",
  nodes: {
    shell_step: shell({
      exec: () => ({
        command: process.execPath,
        args: ["-e", "process.stdout.write(JSON.stringify({ok:true,source:'shell'}))"],
      }),
      parse: (result) => extractJsonObject(result.stdout),
    }),
    done: compute({ run: ({ outputs }) => outputs.shell_step }),
  },
  edges: [{ from: "shell_step", to: "done" }],
}), { kind: "shell" });

await generateFixture("acp-session", defineFlow({
  name: "go-compat-acp",
  startAt: "ask",
  nodes: {
    ask: acp({
      prompt: () => 'echo {"ok":true,"source":"acp"}',
      parse: (text) => extractJsonObject(text),
    }),
    done: compute({ run: ({ outputs }) => outputs.ask }),
  },
  edges: [{ from: "ask", to: "done" }],
}), { kind: "acp" });

await fs.writeFile(
  path.join(fixtureRoot, "SOURCE.json"),
  `${JSON.stringify(upstreamMeta, null, 2)}\n`,
);

async function generateFixture(name, flow, input) {
  const runner = new FlowRunner({
    resolveAgent: () => ({
      agentName: "mock",
      agentCommand,
      cwd: upstream,
    }),
    permissionMode: "approve-all",
    outputRoot,
  });
  const result = await runner.run(flow, input);
  const target = path.join(fixtureRoot, name);
  await copyDir(result.runDir, target);
  await normalizeFixture(target, result.state.runId, name);
}

async function copyDir(src, dst) {
  await fs.mkdir(dst, { recursive: true });
  for (const entry of await fs.readdir(src, { withFileTypes: true })) {
    const srcPath = path.join(src, entry.name);
    const dstPath = path.join(dst, entry.name);
    if (entry.isDirectory()) {
      await copyDir(srcPath, dstPath);
      continue;
    }
    await fs.copyFile(srcPath, dstPath);
  }
}

async function normalizeFixture(root, runId, fixtureName) {
  for await (const filePath of walkFiles(root)) {
    if (filePath.endsWith(".json")) {
      const parsed = JSON.parse(await fs.readFile(filePath, "utf8"));
      const normalized = normalizeValue(parsed, runId, fixtureName);
      await fs.writeFile(filePath, `${JSON.stringify(normalized, null, 2)}\n`);
      continue;
    }
    if (filePath.endsWith(".ndjson")) {
      const lines = (await fs.readFile(filePath, "utf8")).trim().split("\n").filter(Boolean);
      const normalized = lines.map((line) =>
        JSON.stringify(normalizeValue(JSON.parse(line), runId, fixtureName)),
      );
      await fs.writeFile(filePath, normalized.length > 0 ? `${normalized.join("\n")}\n` : "");
    }
  }
}

async function* walkFiles(root) {
  for (const entry of await fs.readdir(root, { withFileTypes: true })) {
    const filePath = path.join(root, entry.name);
    if (entry.isDirectory()) {
      yield* walkFiles(filePath);
    } else {
      yield filePath;
    }
  }
}

function normalizeValue(value, runId, fixtureName) {
  if (Array.isArray(value)) {
    return value.map((item) => normalizeValue(item, runId, fixtureName));
  }
  if (value && typeof value === "object") {
    return Object.fromEntries(
      Object.entries(value).map(([key, entry]) => [key, normalizeValue(entry, runId, fixtureName)]),
    );
  }
  if (typeof value !== "string") {
    return value;
  }
  return value
    .replaceAll(runId, fixtureName)
    .replaceAll(upstream, "/tmp/acpx-upstream")
    .replace(/\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}\.\d{3}Z/g, "2026-07-04T00:00:00.000Z")
    .replace(/\d{4}-\d{2}-\d{2}T\d{6}\d{3}Z-[a-z0-9-]+-[a-f0-9]{8}/g, fixtureName);
}
