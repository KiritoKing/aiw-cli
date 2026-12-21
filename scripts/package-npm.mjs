#!/usr/bin/env node
import { spawnSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(__dirname, "..");

const SEMVER_RE = /^\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?$/;

const TARGETS = [
  { goos: "darwin", goarch: "arm64", npmOs: "darwin", npmCpu: "arm64", pkg: "@chlrc/aiw-darwin-arm64", dir: "aiw-darwin-arm64" },
  { goos: "darwin", goarch: "amd64", npmOs: "darwin", npmCpu: "x64", pkg: "@chlrc/aiw-darwin-x64", dir: "aiw-darwin-x64" },
  { goos: "linux", goarch: "arm64", npmOs: "linux", npmCpu: "arm64", pkg: "@chlrc/aiw-linux-arm64", dir: "aiw-linux-arm64" },
  { goos: "linux", goarch: "amd64", npmOs: "linux", npmCpu: "x64", pkg: "@chlrc/aiw-linux-x64", dir: "aiw-linux-x64" },
];

function usage() {
  console.error(
    [
      "Usage: node scripts/package-npm.mjs --version <semver|vSemver> [--dist-dir <dir>] [--out-dir <dir>] [--pack]",
      "",
      "Stages @chlrc/aiw and its 4 platform binary packages from dist/aiw-<goos>-<goarch>.",
    ].join("\n"),
  );
}

function parseArgs(argv) {
  const opts = {
    version: process.env.AIW_NPM_VERSION || process.env.AIW_VERSION || "",
    distDir: process.env.AIW_DIST_DIR || path.join(repoRoot, "dist"),
    outDir: path.join(repoRoot, "dist", "npm"),
    pack: false,
  };
  for (let i = 0; i < argv.length; i += 1) {
    const arg = argv[i];
    if (arg === "--help" || arg === "-h") {
      usage();
      process.exit(0);
    } else if (arg === "--version") {
      opts.version = argv[++i] || "";
    } else if (arg === "--dist-dir") {
      opts.distDir = path.resolve(argv[++i] || "");
    } else if (arg === "--out-dir") {
      opts.outDir = path.resolve(argv[++i] || "");
    } else if (arg === "--pack") {
      opts.pack = true;
    } else {
      throw new Error(`Unknown argument: ${arg}`);
    }
  }
  return opts;
}

function normalizeVersion(raw) {
  const stripped = String(raw || "").trim().replace(/^v/, "");
  if (!SEMVER_RE.test(stripped)) {
    throw new Error(`Invalid npm version "${raw}". Provide a valid SemVer version such as 0.3.0 or v0.3.0.`);
  }
  return stripped;
}

function writeJSON(filePath, value) {
  fs.writeFileSync(filePath, `${JSON.stringify(value, null, 2)}\n`, "utf8");
}

function platformReadme(target, mainPkgName) {
  return [
    `# ${target.pkg}`,
    "",
    `Platform-specific Go binary package for **${mainPkgName}** (\`${target.npmOs}-${target.npmCpu}\`, built from Go \`${target.goos}/${target.goarch}\`).`,
    "",
    "Do not install this package directly. Install the main package instead:",
    "",
    "```bash",
    `npx -y ${mainPkgName} --help`,
    `npm install -g ${mainPkgName}`,
    "```",
    "",
    `For full documentation, see <https://github.com/KiritoKing/aiw-cli>.`,
    "",
  ].join("\n");
}

function stagePackages({ version, distDir, outDir, pack }) {
  const npmVersion = normalizeVersion(version);
  const templatePath = path.join(repoRoot, "npm", "aiw", "package.json");
  const mainTemplate = JSON.parse(fs.readFileSync(templatePath, "utf8"));
  const rootReadme = path.join(repoRoot, "README.md");
  const rootLicense = path.join(repoRoot, "LICENSE");

  for (const requiredFile of [rootReadme, rootLicense]) {
    if (!fs.existsSync(requiredFile)) {
      throw new Error(`Required file not found: ${requiredFile}`);
    }
  }

  for (const target of TARGETS) {
    const binPath = path.join(distDir, `aiw-${target.goos}-${target.goarch}`);
    if (!fs.existsSync(binPath)) {
      throw new Error(`Missing built binary: ${binPath}. Run scripts/build-release.sh first.`);
    }
    const stat = fs.statSync(binPath);
    if (!stat.isFile() || stat.size === 0) {
      throw new Error(`Invalid built binary (not a non-empty regular file): ${binPath}`);
    }
  }

  fs.rmSync(outDir, { recursive: true, force: true });
  const packagesDir = path.join(outDir, "packages");
  fs.mkdirSync(packagesDir, { recursive: true });

  const manifestPackages = [];
  const optionalDependencies = {};

  for (const target of TARGETS) {
    optionalDependencies[target.pkg] = npmVersion;

    const pkgDir = path.join(packagesDir, target.dir);
    const binDir = path.join(pkgDir, "bin");
    fs.mkdirSync(binDir, { recursive: true });

    const srcBin = path.join(distDir, `aiw-${target.goos}-${target.goarch}`);
    const dstBin = path.join(binDir, "aiw");
    fs.copyFileSync(srcBin, dstBin);
    fs.chmodSync(dstBin, 0o755);

    const pkgJson = {
      name: target.pkg,
      version: npmVersion,
      description: `Prebuilt ${target.npmOs}-${target.npmCpu} binary for ${mainTemplate.name}.`,
      license: mainTemplate.license,
      homepage: mainTemplate.homepage,
      repository: mainTemplate.repository,
      bugs: mainTemplate.bugs,
      os: [target.npmOs],
      cpu: [target.npmCpu],
      files: ["bin/aiw", "README.md", "LICENSE"],
      preferUnplugged: true,
      publishConfig: mainTemplate.publishConfig,
    };
    writeJSON(path.join(pkgDir, "package.json"), pkgJson);
    fs.writeFileSync(path.join(pkgDir, "README.md"), platformReadme(target, mainTemplate.name), "utf8");
    fs.copyFileSync(rootLicense, path.join(pkgDir, "LICENSE"));

    manifestPackages.push({
      name: target.pkg,
      version: npmVersion,
      role: "platform",
      os: target.npmOs,
      cpu: target.npmCpu,
      dir: path.relative(outDir, pkgDir),
    });
  }

  // Stage main wrapper package last (matching publish order).
  const mainDir = path.join(packagesDir, "aiw");
  fs.mkdirSync(path.join(mainDir, "bin"), { recursive: true });
  fs.mkdirSync(path.join(mainDir, "lib"), { recursive: true });

  const mainPkgJson = { ...mainTemplate, version: npmVersion, optionalDependencies };
  delete mainPkgJson.scripts;
  writeJSON(path.join(mainDir, "package.json"), mainPkgJson);

  fs.copyFileSync(path.join(repoRoot, "npm", "aiw", "bin", "aiw"), path.join(mainDir, "bin", "aiw"));
  fs.chmodSync(path.join(mainDir, "bin", "aiw"), 0o755);
  fs.copyFileSync(path.join(repoRoot, "npm", "aiw", "lib", "resolve.js"), path.join(mainDir, "lib", "resolve.js"));
  fs.copyFileSync(rootReadme, path.join(mainDir, "README.md"));
  fs.copyFileSync(rootLicense, path.join(mainDir, "LICENSE"));

  manifestPackages.push({
    name: mainTemplate.name,
    version: npmVersion,
    role: "main",
    dir: path.relative(outDir, mainDir),
  });

  if (pack) {
    const tarballsDir = path.join(outDir, "tarballs");
    fs.mkdirSync(tarballsDir, { recursive: true });
    for (const entry of manifestPackages) {
      const pkgAbsDir = path.join(outDir, entry.dir);
      const res = spawnSync("npm", ["pack", "--pack-destination", tarballsDir, "--silent"], {
        cwd: pkgAbsDir,
        encoding: "utf8",
      });
      if (res.status !== 0) {
        throw new Error(`npm pack failed for ${entry.name}:\n${res.stderr || res.stdout}`);
      }
      const tarballName = res.stdout.trim().split(/\r?\n/).pop();
      entry.tarball = path.relative(outDir, path.join(tarballsDir, tarballName));
    }
  }

  const manifest = {
    version: npmVersion,
    packages: manifestPackages,
  };
  writeJSON(path.join(outDir, "manifest.json"), manifest);

  for (const entry of manifestPackages) {
    const suffix = entry.tarball ? ` -> ${entry.tarball}` : "";
    console.log(`staged ${entry.name}@${entry.version} (${entry.role})${suffix}`);
  }
}

try {
  stagePackages(parseArgs(process.argv.slice(2)));
} catch (err) {
  console.error(`package-npm error: ${err.message}`);
  process.exit(1);
}
