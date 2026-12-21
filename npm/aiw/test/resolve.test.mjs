import assert from "node:assert/strict";
import { spawn, spawnSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const __dirname = path.dirname(fileURLToPath(import.meta.url));
const binScript = path.resolve(__dirname, "../bin/aiw");
const { PLATFORMS, platformPackageFor, resolveBinaryPath } = require("../lib/resolve.js");

test("platformPackageFor maps all supported OS/CPU pairs", () => {
  assert.equal(platformPackageFor("darwin", "arm64"), "@chlrc/aiw-darwin-arm64");
  assert.equal(platformPackageFor("darwin", "x64"), "@chlrc/aiw-darwin-x64");
  assert.equal(platformPackageFor("linux", "arm64"), "@chlrc/aiw-linux-arm64");
  assert.equal(platformPackageFor("linux", "x64"), "@chlrc/aiw-linux-x64");
  assert.equal(Object.keys(PLATFORMS).length, 4);
});

test("platformPackageFor returns null on unsupported targets", () => {
  assert.equal(platformPackageFor("win32", "x64"), null);
  assert.equal(platformPackageFor("linux", "ia32"), null);
  assert.equal(platformPackageFor("freebsd", "x64"), null);
});

test("resolveBinaryPath honors AIW_BINARY_PATH override", () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "aiw-npm-test-"));
  try {
    const fakeBin = path.join(dir, "aiw");
    fs.writeFileSync(fakeBin, "#!/bin/sh\nexit 0\n", { mode: 0o755 });
    const resolved = resolveBinaryPath({
      env: { AIW_BINARY_PATH: fakeBin },
      platform: "win32",
      arch: "x64",
    });
    assert.equal(resolved, fakeBin);
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
});

test("resolveBinaryPath rejects missing AIW_BINARY_PATH", () => {
  assert.throws(
    () =>
      resolveBinaryPath({
        env: { AIW_BINARY_PATH: "/nonexistent/aiw-bin" },
        platform: "darwin",
        arch: "arm64",
      }),
    /AIW_BINARY_PATH does not exist/,
  );
});

test("resolveBinaryPath resolves optional platform package binary", () => {
  let requested = null;
  const resolved = resolveBinaryPath({
    env: {},
    platform: "linux",
    arch: "x64",
    resolve(specifier) {
      requested = specifier;
      return "/fake/node_modules/@chlrc/aiw-linux-x64/bin/aiw";
    },
  });
  assert.equal(requested, "@chlrc/aiw-linux-x64/bin/aiw");
  assert.equal(resolved, "/fake/node_modules/@chlrc/aiw-linux-x64/bin/aiw");
});

test("resolveBinaryPath reports actionable error for unsupported platform", () => {
  assert.throws(
    () =>
      resolveBinaryPath({
        env: {},
        platform: "win32",
        arch: "x64",
      }),
    /does not publish a prebuilt npm binary for win32-x64[\s\S]*go install github\.com\/KiritoKing\/aiw-cli\/cmd\/aiw@latest/,
  );
});

test("resolveBinaryPath reports actionable error when optional package is missing", () => {
  assert.throws(
    () =>
      resolveBinaryPath({
        env: {},
        platform: "darwin",
        arch: "arm64",
        resolve() {
          throw new Error("MODULE_NOT_FOUND");
        },
      }),
    /@chlrc\/aiw-darwin-arm64[\s\S]*--omit=optional/,
  );
});

test("bin/aiw forwards arguments, stdio, and exit codes 0, 1, 2", () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "aiw-npm-shim-"));
  try {
    const fakeBin = path.join(dir, "fake-aiw.sh");
    fs.writeFileSync(
      fakeBin,
      [
        "#!/bin/sh",
        'code="$1"',
        "shift",
        'printf "ARGS:%s\\n" "$*"',
        'printf "ERR:ok\\n" >&2',
        'exit "$code"',
      ].join("\n") + "\n",
      { mode: 0o755 },
    );

    for (const expectedCode of [0, 1, 2]) {
      const result = spawnSync(process.execPath, [binScript, String(expectedCode), "--json", "hello world"], {
        env: { ...process.env, AIW_BINARY_PATH: fakeBin },
        encoding: "utf8",
      });
      assert.equal(result.status, expectedCode);
      assert.equal(result.stdout, "ARGS:--json hello world\n");
      assert.equal(result.stderr, "ERR:ok\n");
    }
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
});

test("bin/aiw forwards SIGTERM to child process", async () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "aiw-npm-sig-"));
  try {
    const marker = path.join(dir, "caught");
    const fakeBin = path.join(dir, "trap-aiw.sh");
    fs.writeFileSync(
      fakeBin,
      [
        "#!/bin/sh",
        `trap 'echo terminated > "${marker}"; exit 42' TERM`,
        "echo ready",
        "while true; do sleep 1; done",
      ].join("\n") + "\n",
      { mode: 0o755 },
    );

    const child = spawn(process.execPath, [binScript], {
      env: { ...process.env, AIW_BINARY_PATH: fakeBin },
      stdio: ["ignore", "pipe", "pipe"],
    });

    await new Promise((resolve, reject) => {
      const timeout = setTimeout(() => reject(new Error("timed out waiting for child ready")), 5000);
      child.stdout.on("data", (chunk) => {
        if (chunk.toString("utf8").includes("ready")) {
          clearTimeout(timeout);
          resolve();
        }
      });
      child.on("error", reject);
    });

    child.kill("SIGTERM");

    const exitCode = await new Promise((resolve, reject) => {
      const timeout = setTimeout(() => reject(new Error("timed out waiting for exit")), 5000);
      child.on("exit", (code) => {
        clearTimeout(timeout);
        resolve(code);
      });
    });

    assert.equal(exitCode, 42);
    assert.equal(fs.readFileSync(marker, "utf8").trim(), "terminated");
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
});
