import { spawnSync } from "node:child_process";
import { unlinkSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const ROOT = path.resolve(__dirname, "..");
const CLI_DIR = path.join(ROOT, "cli");
const GUI_DIR = path.join(ROOT, "gui");

function fail(msg) {
  console.error(`dev-gui: ${msg}`);
  process.exit(1);
}

function main() {
  const outName = process.platform === "win32" ? "fabrik.exe" : "fabrik";
  const absOut = path.join(CLI_DIR, outName);

  try {
    unlinkSync(absOut);
  } catch (err) {
    if (err && err.code !== "ENOENT") {
      fail(`cannot remove ${absOut}: ${err.message}`);
    }
  }

  console.log(`dev-gui: CGO_ENABLED=0 go build -> ${absOut}`);
  const build = spawnSync(
    "go",
    ["build", "-trimpath", "-buildvcs=false", "-ldflags", "-s -w", "-o", absOut, "./cmd/fabrik"],
    {
      cwd: CLI_DIR,
      stdio: "inherit",
      env: { ...process.env, CGO_ENABLED: "0" },
    },
  );
  if (build.error || build.status !== 0) {
    fail(`go build failed (exit ${build.status ?? build.error})`);
  }

  console.log(`dev-gui: FABRIK_BIN=${absOut}`);

  const wails = spawnSync("wails3", ["dev"], {
    cwd: GUI_DIR,
    stdio: "inherit",
    env: { ...process.env, FABRIK_BIN: absOut },
    shell: process.platform === "win32",
  });
  if (wails.error) {
    fail(`wails3 dev failed to start: ${wails.error.message}`);
  }
  process.exit(wails.status ?? 1);
}

main();