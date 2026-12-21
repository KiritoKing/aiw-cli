"use strict";

const fs = require("node:fs");
const os = require("node:os");
const { spawn } = require("node:child_process");

const PLATFORMS = Object.freeze({
  "darwin-arm64": "@chlrc/aiw-darwin-arm64",
  "darwin-x64": "@chlrc/aiw-darwin-x64",
  "linux-arm64": "@chlrc/aiw-linux-arm64",
  "linux-x64": "@chlrc/aiw-linux-x64",
});

const FORWARDED_SIGNALS = ["SIGINT", "SIGTERM", "SIGHUP"];

function platformPackageFor(platform = process.platform, arch = process.arch) {
  return PLATFORMS[`${platform}-${arch}`] || null;
}

function supportedTargets() {
  return Object.keys(PLATFORMS).join(", ");
}

function formatUnsupportedPlatformError(platform, arch) {
  return [
    `aiw does not publish a prebuilt npm binary for ${platform}-${arch}.`,
    `Supported platforms: ${supportedTargets()}.`,
    "You can build from source with Go 1.22+: go install github.com/KiritoKing/aiw-cli/cmd/aiw@latest",
  ].join("\n");
}

function formatMissingPackageError(platform, arch, pkgName) {
  return [
    `aiw could not find its platform binary package (${pkgName}) for ${platform}-${arch}.`,
    "Common causes:",
    "  - Package manager ran with --no-optional or --omit=optional",
    "  - node_modules was installed on a different OS/CPU architecture",
    `  - Your npm mirror has not synced ${pkgName}`,
    "Try reinstalling @chlrc/aiw with optional dependencies enabled, or set AIW_BINARY_PATH to a local aiw binary.",
  ].join("\n");
}

function resolveBinaryPath(options = {}) {
  const env = options.env || process.env;
  const platform = options.platform || process.platform;
  const arch = options.arch || process.arch;
  const resolve = options.resolve || require.resolve;
  const existsSync = options.existsSync || fs.existsSync;

  const override = env.AIW_BINARY_PATH;
  if (override && override.trim() !== "") {
    if (!existsSync(override)) {
      throw new Error(`AIW_BINARY_PATH does not exist: ${override}`);
    }
    return override;
  }

  const pkgName = platformPackageFor(platform, arch);
  if (!pkgName) {
    throw new Error(formatUnsupportedPlatformError(platform, arch));
  }

  const specifier = `${pkgName}/bin/aiw`;
  try {
    return resolve(specifier);
  } catch (err) {
    const error = new Error(formatMissingPackageError(platform, arch, pkgName));
    error.cause = err;
    throw error;
  }
}

function runCLI(argv = process.argv.slice(2), options = {}) {
  let binaryPath;
  try {
    binaryPath = resolveBinaryPath(options);
  } catch (err) {
    process.stderr.write(`${err.message}\n`);
    process.exit(1);
    return;
  }

  const child = spawn(binaryPath, argv, {
    stdio: "inherit",
    windowsHide: true,
  });

  const signalHandlers = new Map();
  for (const sig of FORWARDED_SIGNALS) {
    const handler = () => {
      if (!child.killed) {
        try {
          child.kill(sig);
        } catch {
          // Ignore races where child has already exited.
        }
      }
    };
    signalHandlers.set(sig, handler);
    process.on(sig, handler);
  }

  const cleanupListeners = () => {
    for (const [sig, handler] of signalHandlers.entries()) {
      process.off(sig, handler);
    }
  };

  child.on("error", (err) => {
    cleanupListeners();
    process.stderr.write(`Failed to launch aiw binary (${binaryPath}): ${err.message}\n`);
    process.exit(1);
  });

  child.on("exit", (code, signal) => {
    cleanupListeners();
    if (signal) {
      try {
        process.kill(process.pid, signal);
        return;
      } catch {
        const sigNum = os.constants.signals[signal] || 1;
        process.exit(128 + sigNum);
        return;
      }
    }
    process.exit(code === null ? 1 : code);
  });
}

module.exports = {
  PLATFORMS,
  platformPackageFor,
  resolveBinaryPath,
  runCLI,
};
