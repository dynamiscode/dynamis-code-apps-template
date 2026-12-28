import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { appendFileSync, copyFileSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";
import test from "node:test";

const checker = fileURLToPath(new URL("./check-generated-parity.mjs", import.meta.url));
const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const starterTestsRoot = "internal/scaffold/starter/base/frontend/src";
const starterTestFiles = collectFiles(path.join(repoRoot, starterTestsRoot), /\.test\.mjs$/);
const serverMirrorManifest = "scripts/starter-server-mirrors.txt";
const uxMirrorManifest = "scripts/starter-ux-mirrors.txt";
const mirrors = [serverMirrorManifest, uxMirrorManifest].flatMap((manifest) =>
  readFileSync(path.join(repoRoot, manifest), "utf8")
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter((line) => line && !line.startsWith("#")),
);
for (const relative of mirrors) assert.doesNotMatch(relative, /\.\.|\\|^\//);
const fixtureFiles = [
  "api/private-ui-openapi.json",
  serverMirrorManifest,
  uxMirrorManifest,
  ...mirrors.flatMap((relative) => [
    path.posix.join("frontend/src", relative),
    path.posix.join("internal/scaffold/starter/base/frontend/src", relative),
  ]),
  "api/openapi.json",
  "api/contract.gen.go",
  "frontend/src/server/private-ui-schema.d.ts",
  "internal/scaffold/starter/base/frontend/src/server/private-ui-schema.d.ts",
  "internal/mcpserver/testdata/clients-tools-v1.json",
  "internal/scaffold/starter/capabilities/agent/app/internal/mcpserver/testdata/clients-tools-v1.json",
  "frontend/src/components/AssistantPanel.tsx",
  "internal/scaffold/starter/base/frontend/src/components/AssistantPanel.tsx",
  ...starterTestFiles.flatMap((relative) => [
    path.posix.join("frontend/src", relative),
    path.posix.join(starterTestsRoot, relative),
  ]),
];

test("passes when generated artifacts and template copies match", () => {
  const root = fixture();
  try {
    const result = run(root);
    assert.equal(result.status, 0, result.stderr);
    assert.match(result.stdout, /8 generated mirrors match/);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

test("fails when the frontend private-UI schema is stale against the OpenAPI contract", () => {
  const root = fixture();
  try {
    const specPath = path.join(root, "api/private-ui-openapi.json");
    const spec = JSON.parse(readFileSync(specPath, "utf8"));
    spec.paths["/parity-drift"] = {
      get: {
        operationId: "parityDrift",
        responses: { 200: { description: "Drift" } },
      },
    };
    writeFileSync(specPath, JSON.stringify(spec));

    const result = run(root);
    assert.equal(result.status, 1);
    assert.match(result.stderr, /stale frontend private-UI schema: frontend\/src\/server\/private-ui-schema\.d\.ts does not match api\/private-ui-openapi\.json/);
    assert.match(result.stderr, /cd frontend && npm run generate:private-ui-types/);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

test("fails when the starter template private-UI schema copy drifts from the root schema", () => {
  const root = fixture();
  try {
    appendFileSync(
      path.join(root, "internal/scaffold/starter/base/frontend/src/server/private-ui-schema.d.ts"),
      "\n// starter drift\n",
    );

    const result = run(root);
    assert.equal(result.status, 1);
    assert.match(result.stderr, /starter template schema copy: .*private-ui-schema\.d\.ts drifted from frontend\/src\/server\/private-ui-schema\.d\.ts/);
    assert.match(result.stderr, /sync the starter schema from the root schema/);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

test("fails when the starter MCP client fixture copy drifts from the root fixture", () => {
  const root = fixture();
  try {
    appendFileSync(
      path.join(root, "internal/scaffold/starter/capabilities/agent/app/internal/mcpserver/testdata/clients-tools-v1.json"),
      "\n",
    );

    const result = run(root);
    assert.equal(result.status, 1);
    assert.match(result.stderr, /starter MCP client fixture copy: .*clients-tools-v1\.json drifted from internal\/mcpserver\/testdata\/clients-tools-v1\.json/);
    assert.match(result.stderr, /sync the starter fixture from the root fixture/);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

test("fails when a starter server twin drifts from its root counterpart", () => {
  const root = fixture();
  try {
    const relative = "server/assistant.ts";
    const copy = path.join(root, "internal/scaffold/starter/base/frontend/src", relative);
    const source = path.join(root, "frontend/src", relative);
    appendFileSync(copy, "\n// starter drift\n");

    const result = run(root);
    assert.equal(result.status, 1);
    assert.match(result.stderr, /starter server twin: internal\/scaffold\/starter\/base\/frontend\/src\/.* drifted from frontend\/src\//);
    assert.match(result.stderr, /sync the starter twin from the root file or update scripts\/starter-server-mirrors\.txt/);
    assert.notEqual(readFileSync(copy, "utf8"), readFileSync(source, "utf8"));
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

test("reports shared UX drift and missing files even when both copies disappear", () => {
  const root = fixture();
  try {
    appendFileSync(path.join(root, "frontend/src/components/AccountNav.tsx"), "\n// navigation change\n");
    rmSync(path.join(root, starterTestsRoot, "components/stage-editor.tsx"));
    rmSync(path.join(root, starterTestsRoot, "lib/app-form.tsx"));
    rmSync(path.join(root, "frontend/src/lib/app-form.tsx"));

    const result = run(root);
    assert.equal(result.status, 1, result.stdout);
    assert.match(result.stderr, /AccountNav\.tsx drifted from frontend\/src\/components\/AccountNav\.tsx/);
    assert.ok(result.stderr.includes(`missing ${starterTestsRoot}/components/stage-editor.tsx`));
    assert.match(result.stderr, /missing frontend\/src\/lib\/app-form\.tsx/);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

test("rejects traversal in the shared UX manifest", () => {
  const root = fixture();
  try {
    appendFileSync(path.join(root, uxMirrorManifest), "\ncomponents/../lib/app-form.tsx\n");
    const result = run(root);
    assert.equal(result.status, 1);
    assert.match(result.stderr, /invalid manifest entry components\/\.\.\/lib\/app-form\.tsx/);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

test("fails when a starter frontend test drifts from its root counterpart", () => {
  const root = fixture();
  try {
    appendFileSync(
      path.join(root, "internal/scaffold/starter/base/frontend/src/components/client-date.test.mjs"),
      "\n// starter drift\n",
    );

    const result = run(root);
    assert.equal(result.status, 1);
    assert.match(result.stderr, /starter frontend test copies: internal\/scaffold\/starter\/base\/frontend\/src\/components\/client-date\.test\.mjs drifted from frontend\/src\/components\/client-date\.test\.mjs/);
    assert.match(result.stderr, /sync the starter test from the root test/);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

test("fails when the starter AssistantPanel mock omits an imported server export", () => {
  const root = fixture();
  try {
    const testPath = path.join(root, "internal/scaffold/starter/base/frontend/src/components/AssistantPanel.auto.test.mjs");
    const original = readFileSync(testPath, "utf8");
    const changed = original.replace(/^export const listAssistantConversations = .*\n/m, "");
    assert.notEqual(changed, original);
    writeFileSync(testPath, changed);

    const result = run(root);
    assert.equal(result.status, 1);
    assert.match(result.stderr, /assistant panel mock: internal\/scaffold\/starter\/base\/frontend\/src\/components\/AssistantPanel\.auto\.test\.mjs does not export listAssistantConversations imported from \.\.\/server\/assistant/);
    assert.match(result.stderr, /add the export\(s\) to the mocks string/);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

test("fails when the generated API contract artifact drifts from the OpenAPI document", () => {
  const root = fixture();
  try {
    appendFileSync(path.join(root, "api/openapi.json"), "\n");

    const result = run(root);
    assert.equal(result.status, 1);
    assert.match(result.stderr, /generated API contract artifact: api\/contract\.gen\.go OpenAPISHA256 .* does not match api\/openapi\.json/);
    assert.match(result.stderr, /go generate \.\/api/);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

function fixture() {
  const root = mkdtempSync(path.join(tmpdir(), "generated-parity-"));
  for (const relative of fixtureFiles) {
    const destination = path.join(root, relative);
    mkdirSync(path.dirname(destination), { recursive: true });
    copyFileSync(path.join(repoRoot, relative), destination);
  }
  return root;
}

function run(root) {
  return spawnSync(process.execPath, [checker, root], { encoding: "utf8", timeout: 120000 });
}

function collectFiles(directory, pattern, prefix = "") {
  const out = [];
  for (const entry of readdirSync(path.join(directory, prefix), { withFileTypes: true })) {
    const relative = prefix ? path.posix.join(prefix, entry.name) : entry.name;
    if (entry.isDirectory()) out.push(...collectFiles(directory, pattern, relative));
    else if (pattern.test(entry.name)) out.push(relative);
  }
  return out.sort();
}
