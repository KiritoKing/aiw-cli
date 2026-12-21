#!/usr/bin/env node
import { spawnSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(__dirname, "..");

function usage() {
  console.error(
    [
      "Usage: node scripts/publish-npm.mjs [options]",
      "",
      "Publishes platform packages first, then @chlrc/aiw, from dist/npm/manifest.json.",
      "",
      "Options:",
      "  --out-dir <dir>      Staged npm directory (default: dist/npm)",
      "  --dry-run            Pass --dry-run to npm publish",
      "  --tag <dist-tag>     Override dist-tag (default: latest, or next for prereleases)",
      "  --registry <url>     Target npm registry URL",
      "  --access <mode>      npm access level (default: public)",
      "  --provenance         Pass --provenance to npm publish (GitHub Actions OIDC)",
      "  --ignore-existing    Skip packages whose exact version already exists on the registry",
    ].join("\n"),
  );
}

function parseArgs(argv) {
  const opts = {
    outDir: path.join(repoRoot, "dist", "npm"),
    dryRun: false,
    tag: "",
    registry: "",
    access: "public",
    provenance: false,
    ignoreExisting: false,
  };
  for (let i = 0; i < argv.length; i += 1) {
    const arg = argv[i];
    if (arg === "--help" || arg === "-h") {
      usage();
      process.exit(0);
    } else if (arg === "--out-dir") {
      opts.outDir = path.resolve(argv[++i] || "");
    } else if (arg === "--dry-run") {
      opts.dryRun = true;
    } else if (arg === "--tag") {
      opts.tag = argv[++i] || "";
    } else if (arg === "--registry") {
      opts.registry = argv[++i] || "";
    } else if (arg === "--access") {
      opts.access = argv[++i] || "public";
    } else if (arg === "--provenance") {
      opts.provenance = true;
    } else if (arg === "--ignore-existing") {
      opts.ignoreExisting = true;
    } else {
      throw new Error(`Unknown argument: ${arg}`);
    }
  }
  return opts;
}

function packageExistsOnRegistry(name, version, registry) {
  const args = ["view", `${name}@${version}`, "version"];
  if (registry) {
    args.push("--registry", registry);
  }
  const res = spawnSync("npm", args, { encoding: "utf8" });
  return res.status === 0 && res.stdout.trim() === version;
}

function publishAll(opts) {
  const manifestPath = path.join(opts.outDir, "manifest.json");
  if (!fs.existsSync(manifestPath)) {
    throw new Error(`Manifest not found: ${manifestPath}. Run scripts/package-npm.mjs first.`);
  }
  const manifest = JSON.parse(fs.readFileSync(manifestPath, "utf8"));
  if (!Array.isArray(manifest.packages) || manifest.packages.length === 0) {
    throw new Error(`Manifest contains no packages: ${manifestPath}`);
  }

  // Enforce strict order: platform packages first, main wrapper last.
  const ordered = [
    ...manifest.packages.filter((p) => p.role === "platform"),
    ...manifest.packages.filter((p) => p.role === "main"),
  ];
  if (ordered.length !== manifest.packages.length) {
    throw new Error("Manifest contains packages with unknown roles.");
  }

  const distTag = opts.tag || (String(manifest.version).includes("-") ? "next" : "latest");

  for (const entry of ordered) {
    if (opts.ignoreExisting && !opts.dryRun && packageExistsOnRegistry(entry.name, entry.version, opts.registry)) {
      console.log(`skipping ${entry.name}@${entry.version} (already published)`);
      continue;
    }

    const pkgDir = path.join(opts.outDir, entry.dir);
    const args = ["publish", "--access", opts.access, "--tag", distTag];
    if (opts.registry) {
      args.push("--registry", opts.registry);
    }
    if (opts.provenance) {
      args.push("--provenance");
    }
    if (opts.dryRun) {
      args.push("--dry-run");
    }

    console.log(`publishing ${entry.name}@${entry.version} (${entry.role}, tag=${distTag}${opts.dryRun ? ", dry-run" : ""})`);
    const res = spawnSync("npm", args, {
      cwd: pkgDir,
      stdio: "inherit",
    });
    if (res.status !== 0) {
      throw new Error(`npm publish failed for ${entry.name}@${entry.version} with exit code ${res.status}`);
    }
  }
}

try {
  publishAll(parseArgs(process.argv.slice(2)));
} catch (err) {
  console.error(`publish-npm error: ${err.message}`);
  process.exit(1);
}
