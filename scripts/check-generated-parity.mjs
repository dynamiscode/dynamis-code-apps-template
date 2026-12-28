import { spawnSync } from "node:child_process";
import { createHash } from "node:crypto";
import { existsSync, readFileSync, readdirSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const scriptRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const root = path.resolve(process.argv[2] ?? scriptRoot);
const checks = [];
const failures = [];

const openapiCli = findOpenapiTypescriptCli();
if (!openapiCli) {
  console.error("check-generated-parity: install frontend dependencies first (cd frontend && npm ci)");
  process.exit(2);
}

checkPrivateUiSchema();
checkMirror(
  "starter template schema copy",
  "frontend/src/server/private-ui-schema.d.ts",
  "internal/scaffold/starter/base/frontend/src/server/private-ui-schema.d.ts",
  "sync the starter schema from the root schema",
);
checkMirror(
  "starter MCP client fixture copy",
  "internal/mcpserver/testdata/clients-tools-v1.json",
  "internal/scaffold/starter/capabilities/agent/app/internal/mcpserver/testdata/clients-tools-v1.json",
  "sync the starter fixture from the root fixture",
);
checkStarterFrontendTests();
checkStarterMirrors("server", /^server\/[A-Za-z0-9._/-]+$/);
checkStarterMirrors("ux", /^(components|lib|routes|settings)\/(?:[\w$-]+\/)*[\w-]+\.tsx?$/);
checkAssistantPanelMocks();
checkContractArtifact();

if (failures.length) {
  console.error(`check-generated-parity: ${failures.length} drift failure(s)`);
  for (const failure of failures) console.error(`  - ${failure}`);
  process.exitCode = 1;
} else {
  console.log(`check-generated-parity: ${checks.length} generated mirrors match`);
}

function findOpenapiTypescriptCli() {
  const relative = path.join("frontend", "node_modules", "openapi-typescript", "bin", "cli.js");
  for (const candidate of [path.join(root, relative), path.join(scriptRoot, relative)]) {
    if (existsSync(candidate)) return candidate;
  }
  for (let directory = scriptRoot; ; directory = path.dirname(directory)) {
    const candidate = path.join(directory, relative);
    if (existsSync(candidate)) return candidate;
    const parent = path.dirname(directory);
    if (parent === directory) return null;
  }
}

function checkPrivateUiSchema() {
  const spec = path.join(root, "api/private-ui-openapi.json");
  const schema = path.join(root, "frontend/src/server/private-ui-schema.d.ts");
  if (!existsSync(spec)) {
    failures.push("stale frontend private-UI schema: missing api/private-ui-openapi.json");
    return;
  }
  if (!existsSync(schema)) {
    failures.push("stale frontend private-UI schema: missing frontend/src/server/private-ui-schema.d.ts; regenerate with: cd frontend && npm run generate:private-ui-types");
    return;
  }
  const result = spawnSync(process.execPath, [openapiCli, spec, "-o", schema, "--check"], {
    cwd: root,
    encoding: "utf8",
  });
  if (result.error) {
    failures.push(`stale frontend private-UI schema: could not run openapi-typescript: ${result.error.message}`);
    return;
  }
  if (result.status !== 0) {
    const detail = `${result.stderr ?? ""}\n${result.stdout ?? ""}`
      .split(/\r?\n/)
      .map((line) => line.trim())
      .find((line) => line && !line.startsWith("✨"));
    failures.push(
      `stale frontend private-UI schema: frontend/src/server/private-ui-schema.d.ts does not match api/private-ui-openapi.json${detail ? ` (${detail})` : ""}; regenerate with: cd frontend && npm run generate:private-ui-types`,
    );
    return;
  }
  checks.push("frontend private-UI schema matches api/private-ui-openapi.json");
}

function checkMirror(label, sourceRelative, copyRelative, hint) {
  const source = path.join(root, sourceRelative);
  const copy = path.join(root, copyRelative);
  if (!existsSync(source)) {
    failures.push(`${label}: missing ${sourceRelative}`);
    return;
  }
  if (!existsSync(copy)) {
    failures.push(`${label}: missing ${copyRelative}`);
    return;
  }
  const expected = readFileSync(source, "utf8");
  const actual = readFileSync(copy, "utf8");
  if (expected !== actual) {
    failures.push(
      `${label}: ${copyRelative} drifted from ${sourceRelative} (${firstDifference(expected, actual)}); ${hint}`,
    );
    return;
  }
  checks.push(`${label}: ${copyRelative} matches ${sourceRelative}`);
}

function checkStarterFrontendTests() {
  const starterRoot = "internal/scaffold/starter/base/frontend/src";
  const rootTests = "frontend/src";
  const starterDirectory = path.join(root, starterRoot);
  if (!existsSync(starterDirectory)) {
    failures.push(`starter frontend test copies: missing ${starterRoot}`);
    return;
  }
  const tests = collectFiles(starterDirectory, /\.test\.mjs$/);
  if (tests.length === 0) {
    failures.push(`starter frontend test copies: no *.test.mjs files under ${starterRoot}`);
    return;
  }
  let compared = 0;
  for (const relative of tests) {
    const sourceRelative = path.posix.join(rootTests, relative);
    const copyRelative = path.posix.join(starterRoot, relative);
    const source = path.join(root, sourceRelative);
    const copy = path.join(root, copyRelative);
    if (!existsSync(source)) {
      failures.push(`starter frontend test copy: missing ${sourceRelative} for ${copyRelative}; add the root test or remove the starter copy`);
      continue;
    }
    const expected = readFileSync(source, "utf8");
    const actual = readFileSync(copy, "utf8");
    if (expected !== actual) {
      failures.push(
        `starter frontend test copies: ${copyRelative} drifted from ${sourceRelative} (${firstDifference(expected, actual)}); sync the starter test from the root test`,
      );
      continue;
    }
    compared += 1;
  }
  if (compared === tests.length) {
    checks.push(`starter frontend test copies: ${compared} test file(s) match root tests`);
  }
}

function checkStarterMirrors(kind, allowedPath) {
  const manifestRelative = `scripts/starter-${kind}-mirrors.txt`;
  const label = `starter ${kind} twin`;
  const manifest = path.join(root, manifestRelative);
  if (!existsSync(manifest)) {
    failures.push(`${label}s: missing ${manifestRelative}`);
    return;
  }
  const entries = readFileSync(manifest, "utf8")
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter((line) => line && !line.startsWith("#"));
  if (entries.length === 0) {
    failures.push(`${label}s: ${manifestRelative} has no entries`);
    return;
  }
  let compared = 0;
  for (const relative of entries) {
    if (!allowedPath.test(relative) || relative.includes("..")) {
      failures.push(`${label}s: invalid manifest entry ${relative}`);
      continue;
    }
    const sourceRelative = path.posix.join("frontend/src", relative);
    const copyRelative = path.posix.join("internal/scaffold/starter/base/frontend/src", relative);
    const source = path.join(root, sourceRelative);
    const copy = path.join(root, copyRelative);
    if (!existsSync(source)) {
      failures.push(`${label}: missing ${sourceRelative} listed in ${manifestRelative}`);
      continue;
    }
    if (!existsSync(copy)) {
      failures.push(`${label}: missing ${copyRelative}; create the starter counterpart or remove ${relative} from ${manifestRelative}`);
      continue;
    }
    const expected = readFileSync(source, "utf8");
    const actual = readFileSync(copy, "utf8");
    if (expected !== actual) {
      failures.push(
        `${label}: ${copyRelative} drifted from ${sourceRelative} (${firstDifference(expected, actual)}); sync the starter twin from the root file or update ${manifestRelative} if divergence is intentional`,
      );
      continue;
    }
    compared += 1;
  }
  if (compared === entries.length) checks.push(`${label}s: ${compared} file(s) match root counterparts`);
}

function checkAssistantPanelMocks() {
  const panels = [
    {
      component: "frontend/src/components/AssistantPanel.tsx",
      tests: [
        "frontend/src/components/AssistantPanel.auto.test.mjs",
        "frontend/src/components/AssistantPanel.unrestricted.test.mjs",
      ],
    },
    {
      component: "internal/scaffold/starter/base/frontend/src/components/AssistantPanel.tsx",
      tests: [
        "internal/scaffold/starter/base/frontend/src/components/AssistantPanel.auto.test.mjs",
        "internal/scaffold/starter/base/frontend/src/components/AssistantPanel.unrestricted.test.mjs",
      ],
    },
  ];
  let checked = 0;
  for (const { component, tests } of panels) {
    const componentPath = path.join(root, component);
    if (!existsSync(componentPath)) {
      failures.push(`assistant panel mock: missing ${component}`);
      continue;
    }
    const imports = assistantServerImports(readFileSync(componentPath, "utf8"));
    if (imports.length === 0) {
      failures.push(`assistant panel mock: ${component} does not import from ../server/assistant`);
      continue;
    }
    for (const testRelative of tests) {
      const testPath = path.join(root, testRelative);
      if (!existsSync(testPath)) {
        failures.push(`assistant panel mock: missing ${testRelative}`);
        continue;
      }
      const source = readFileSync(testPath, "utf8");
      const mocks = source.match(/const mocks = `([\s\S]*?)`/)?.[1];
      if (mocks === undefined) {
        failures.push(`assistant panel mock: ${testRelative} has no mocks template literal`);
        continue;
      }
      const exported = new Set(
        [...mocks.matchAll(/export\s+(?:const|let|var|function)\s+([A-Za-z_$][\w$]*)/g)].map((match) => match[1]),
      );
      const missing = imports.filter((name) => !exported.has(name));
      if (missing.length > 0) {
        failures.push(
          `assistant panel mock: ${testRelative} does not export ${missing.join(", ")} imported from ../server/assistant by ${component}; add the export(s) to the mocks string`,
        );
        continue;
      }
      checked += 1;
    }
  }
  if (checked > 0 && failures.length === 0) {
    checks.push(`assistant panel mocks export every imported server function (${checked} test file(s))`);
  }
}

function assistantServerImports(source) {
  const match = source.match(/^import\s*\{([^}]*)\}\s*from\s*['"]\.\.\/server\/assistant['"]/m);
  if (!match) return [];
  return match[1]
    .split(",")
    .map((entry) => entry.trim())
    .filter(Boolean)
    .map((entry) => entry.split(/\s+as\s+/)[0].trim());
}

function collectFiles(directory, pattern, prefix = "") {
  const out = [];
  for (const entry of readdirSync(path.join(directory, prefix), { withFileTypes: true })) {
    const relative = prefix ? path.posix.join(prefix, entry.name) : entry.name;
    if (entry.isDirectory()) out.push(...collectFiles(directory, pattern, relative));
    else if (pattern.test(entry.name)) out.push(relative);
  }
  return out.sort(compareText);
}

function checkContractArtifact() {
  const contract = path.join(root, "api/contract.gen.go");
  const spec = path.join(root, "api/openapi.json");
  if (!existsSync(contract)) {
    failures.push("generated API contract artifact: missing api/contract.gen.go");
    return;
  }
  if (!existsSync(spec)) {
    failures.push("generated API contract artifact: missing api/openapi.json");
    return;
  }
  const contractSource = readFileSync(contract, "utf8");
  const rawSpec = readFileSync(spec);
  const digest = createHash("sha256").update(rawSpec).digest("hex");
  const recordedDigest = contractSource.match(/const OpenAPISHA256 = "([0-9a-f]{64})"/)?.[1];
  if (!recordedDigest) {
    failures.push("generated API contract artifact: api/contract.gen.go has no OpenAPISHA256; run: go generate ./api");
    return;
  }
  if (recordedDigest !== digest) {
    failures.push(
      `generated API contract artifact: api/contract.gen.go OpenAPISHA256 ${recordedDigest} does not match api/openapi.json ${digest}; run: go generate ./api`,
    );
    return;
  }

  let document;
  try {
    document = JSON.parse(rawSpec.toString("utf8"));
  } catch (error) {
    failures.push(`generated API contract artifact: api/openapi.json is invalid JSON (${error.message})`);
    return;
  }
  const methods = new Set(["get", "post", "put", "patch", "delete"]);
  const expectedOperations = Object.entries(document.paths ?? {})
    .flatMap(([operationPath, operations]) =>
      Object.entries(operations ?? {})
        .filter(([method]) => methods.has(method))
        .map(([method, operation]) => ({
          method: method.toUpperCase(),
          path: operationPath,
          id: operation?.operationId ?? "",
        }))
    )
    .sort((a, b) => compareText(a.path, b.path) || compareText(a.method, b.method));
  const actualOperations = [...contractSource.matchAll(/\{Method: "([^"]+)", Path: "([^"]+)", ID: "([^"]+)"\},/g)].map(
    (match) => ({ method: match[1], path: match[2], id: match[3] }),
  );
  if (expectedOperations.length !== actualOperations.length) {
    failures.push(
      `generated API contract artifact: api/contract.gen.go lists ${actualOperations.length} operation(s), api/openapi.json declares ${expectedOperations.length}; run: go generate ./api`,
    );
    return;
  }
  for (let index = 0; index < expectedOperations.length; index += 1) {
    const expected = expectedOperations[index];
    const actual = actualOperations[index];
    if (expected.method !== actual.method || expected.path !== actual.path || expected.id !== actual.id) {
      failures.push(
        `generated API contract artifact: api/contract.gen.go operation ${index + 1} is ${actual.method} ${actual.path} (${actual.id}), api/openapi.json declares ${expected.method} ${expected.path} (${expected.id}); run: go generate ./api`,
      );
      return;
    }
  }
  checks.push("api/contract.gen.go matches api/openapi.json");
}

function compareText(left, right) {
  if (left < right) return -1;
  if (left > right) return 1;
  return 0;
}

function firstDifference(expected, actual) {
  const expectedLines = expected.split("\n");
  const actualLines = actual.split("\n");
  const limit = Math.min(expectedLines.length, actualLines.length);
  for (let index = 0; index < limit; index += 1) {
    if (expectedLines[index] !== actualLines[index]) {
      return `first difference at line ${index + 1}`;
    }
  }
  return `line count differs: ${expectedLines.length} vs ${actualLines.length}`;
}
