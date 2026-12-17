#!/usr/bin/env node
import { execFileSync } from "node:child_process";
import { createRequire } from "node:module";
import { mkdtempSync, readdirSync, readFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join, relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const require = createRequire(join(root, "frontend", "package.json"));
let ts;
try {
  ts = require("typescript");
} catch {
  console.error("check-scaffold-frontend-syntax: install frontend dependencies first (cd frontend && npm ci)");
  process.exit(2);
}

function files(directory) {
  const out = [];
  const visit = (current) => {
    for (const entry of readdirSync(current, { withFileTypes: true })) {
      const path = join(current, entry.name);
      if (entry.isDirectory()) visit(path);
      else if (/\.(?:ts|tsx)$/.test(entry.name) && !/\.d\.ts$/.test(entry.name)) out.push(path);
    }
  };
  visit(directory);
  return out;
}

const work = mkdtempSync(join(tmpdir(), "dynamis-scaffold-syntax-"));
try {
  const output = join(work, "full");
  const common = [
    "-name", "Ledger",
    "-module", "example.com/acme/ledger",
    "-repository", "https://github.com/acme/ledger",
    "-security-url", "https://github.com/acme/ledger/security/advisories/new",
    "-maintainer", "@acme/platform",
    "-source", "https://github.com/dynamiscode/dynamis-code-apps-template",
    "-version", "0.1.0",
    "-commit", "0123456789abcdef0123456789abcdef01234567",
  ];
  execFileSync("go", ["run", "./cmd/scaffold", "-output", output, ...common, "-capabilities", "Core,Identity,Agent,Files,Clients,Catalog,Transactions"], {
    cwd: root,
    stdio: "inherit",
  });

  const generatedRoot = join(output, "frontend", "src");
  const failures = [];
  const sourceFiles = files(generatedRoot);
  for (const path of sourceFiles) {
    const source = readFileSync(path, "utf8");
    const result = ts.transpileModule(source, {
      fileName: path,
      reportDiagnostics: true,
      compilerOptions: {
        jsx: ts.JsxEmit.Preserve,
        module: ts.ModuleKind.ESNext,
        target: ts.ScriptTarget.ESNext,
      },
    });
    for (const diagnostic of result.diagnostics ?? []) {
      if (diagnostic.category !== ts.DiagnosticCategory.Error) continue;
      const message = ts.flattenDiagnosticMessageText(diagnostic.messageText, "\n");
      const at = diagnostic.start != null
        ? (() => {
            const position = ts.getLineAndCharacterOfPosition(result.sourceFile ?? ts.createSourceFile(path, source, ts.ScriptTarget.ESNext, true), diagnostic.start);
            return `:${position.line + 1}:${position.character + 1}`;
          })()
        : "";
      failures.push(`${relative(output, path)}${at} ${message}`);
    }
  }
  if (failures.length) {
    console.error(`check-scaffold-frontend-syntax: ${failures.length} syntax error(s)`);
    for (const failure of failures.slice(0, 20)) console.error(`  ${failure}`);
    if (failures.length > 20) console.error(`  ... ${failures.length - 20} more`);
    process.exitCode = 1;
  } else {
    console.log(`check-scaffold-frontend-syntax: ${sourceFiles.length} generated frontend source files parsed`);
  }
} finally {
  rmSync(work, { recursive: true, force: true });
}
