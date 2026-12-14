import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { fileURLToPath } from "node:url";
import test from "node:test";
import { BUILTIN_SCENARIOS, summarizeProbe, tabSequenceFailures } from "./ui-sdk-verify.mjs";

const script = fileURLToPath(new URL("./ui-sdk-verify.mjs", import.meta.url));

test("probe flags overflow and disabled focus only", () => {
  const clean = { overflowX: false, activeIsDisabled: false, active: "button#ok" };
  assert.deepEqual(summarizeProbe(clean, "desktop"), []);
  assert.equal(summarizeProbe({ ...clean, overflowX: true }, "desktop").length, 1);
  assert.match(summarizeProbe({ ...clean, activeIsDisabled: true }, "rtl-390")[0], /disabled element took focus/);
});

test("tab sequence flags a stuck stop, not normal wrapping", () => {
  assert.deepEqual(tabSequenceFailures(["a", "b", "a", "b"], "desktop"), []);
  assert.match(tabSequenceFailures(["a", "b", "b", "b"], "desktop")[0], /Tab stuck on b/);
});

test("--checklist and --help need no server", () => {
  for (const flag of ["--checklist", "--help"]) {
    const result = spawnSync(process.execPath, [script, flag], { encoding: "utf8", timeout: 10000 });
    assert.equal(result.status, 0, result.stderr);
    assert.match(result.stdout, /ui-sdk-verify|Manual walkthrough/);
  }
});

test("built-in scenarios exercise state, not just gallery presence", () => {
  const names = Object.keys(BUILTIN_SCENARIOS);
  assert.ok(names.length >= 20, `expected >=20 built-ins, got ${names.length}`);
  for (const [name, scenario] of Object.entries(BUILTIN_SCENARIOS)) {
    assert.ok(scenario.route.startsWith("/"), `${name}: route must be a path`);
    assert.ok(scenario.steps.length >= 3, `${name}: too few steps`);
    assert.ok(
      scenario.steps.some((s) => s.action.startsWith("assert")),
      `${name}: needs at least one assert step`,
    );
    assert.ok(
      scenario.steps.some((s) => ["click", "key", "hover", "type", "outsideClick"].includes(s.action)),
      `${name}: needs at least one state-changing step`,
    );
  }
});

test("--list-scenarios needs no server; unknown scenario exits 2", () => {
  const list = spawnSync(process.execPath, [script, "--list-scenarios"], { encoding: "utf8", timeout: 10000 });
  assert.equal(list.status, 0, list.stderr);
  assert.match(list.stdout, /checkbox\t\/dev-gallery/);
  const unknown = spawnSync(process.execPath, [script, "--scenario", "no-such-wrapper"], { encoding: "utf8", timeout: 10000 });
  assert.equal(unknown.status, 2);
  assert.match(unknown.stderr, /built-ins:/);
});

test("fails with exit 2 when the server is down", () => {
  const result = spawnSync(process.execPath, [script], {
    encoding: "utf8",
    timeout: 20000,
    env: { ...process.env, UI_SDK_VERIFY_BASE_URL: "http://127.0.0.1:59998" },
  });
  assert.equal(result.status, 2);
  assert.match(result.stderr, /server not reachable at http:\/\/127\.0\.0\.1:59998/);
});
