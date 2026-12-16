#!/usr/bin/env node
// Cross-platform Gradle runner for the Android project.
// - Detects a JDK 21 (preferred) or JDK 17: FABRIK_JAVA_HOME, JAVA_HOME,
//   Eclipse Adoptium, mise, Android Studio JBR, and common JDK install dirs.
// - Detects the Android SDK (ANDROID_HOME, ANDROID_SDK_ROOT, platform defaults),
//   and writes android/local.properties when it is missing or stale.
// - Forwards every argument to android/gradlew(.bat).

import { spawnSync } from "node:child_process";
import { existsSync, readFileSync, readdirSync, statSync, writeFileSync } from "node:fs";
import { homedir } from "node:os";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const scriptDir = dirname(fileURLToPath(import.meta.url));
const repoRoot = resolve(scriptDir, "..");
const androidDir = join(repoRoot, "android");
const isWindows = process.platform === "win32";
const exe = isWindows ? ".exe" : "";
const preferredJavaMajors = [21, 17];

function log(message) {
  process.stdout.write(`[android-gradle] ${message}\n`);
}

function isDirectory(path) {
  try {
    return statSync(path).isDirectory();
  } catch {
    return false;
  }
}

function safeReaddir(path) {
  try {
    return readdirSync(path);
  } catch {
    return [];
  }
}

function readJavaMajor(javaHome) {
  const releaseFile = join(javaHome, "release");
  if (existsSync(releaseFile)) {
    try {
      const match = readFileSync(releaseFile, "utf8").match(/^JAVA_VERSION="([^"]+)"/m);
      if (match) {
        const parts = match[1].split(".");
        if (parts[0] === "1" && parts.length > 1) {
          return Number.parseInt(parts[1], 10);
        }
        return Number.parseInt(parts[0], 10);
      }
    } catch {
      // Fall through to parsing the directory name.
    }
  }
  const name = javaHome.split(/[\\/]/).filter(Boolean).pop() ?? "";
  const match =
    name.match(/(?:jdk|jbr|java|zulu|temurin|openjdk)[-_]?(\d+)/i) ?? name.match(/^(\d+)/);
  if (!match) {
    return Number.NaN;
  }
  const major = Number.parseInt(match[1], 10);
  return major === 1 ? Number.NaN : major;
}

function isUsableJdk(javaHome) {
  if (!javaHome || !isDirectory(javaHome)) {
    return false;
  }
  if (!existsSync(join(javaHome, "bin", `java${exe}`))) {
    return false;
  }
  return preferredJavaMajors.includes(readJavaMajor(javaHome));
}

function candidateJavaHomes() {
  const candidates = [];
  const push = (home) => {
    if (home) {
      candidates.push(home);
    }
  };

  push(process.env.FABRIK_JAVA_HOME);
  push(process.env.JAVA_HOME);

  const programFiles = process.env.ProgramFiles ?? "C:\\Program Files";
  const programFilesX86 = process.env["ProgramFiles(x86)"] ?? "C:\\Program Files (x86)";
  const localAppData = process.env.LOCALAPPDATA ?? join(homedir(), "AppData", "Local");

  if (isWindows) {
    for (const root of [
      join(programFiles, "Eclipse Adoptium"),
      join(programFiles, "AdoptOpenJDK"),
      join(programFiles, "Java"),
      join(programFiles, "Microsoft"),
      join(programFiles, "Zulu"),
      join(programFiles, "BellSoft"),
      join(programFilesX86, "Eclipse Adoptium"),
    ]) {
      for (const entry of safeReaddir(root)) {
        push(join(root, entry));
      }
    }
    push(join(programFiles, "Android", "Android Studio", "jbr"));
    push(join(localAppData, "Programs", "Android Studio", "jbr"));
  } else if (process.platform === "darwin") {
    for (const root of [
      "/Library/Java/JavaVirtualMachines",
      join(homedir(), "Library/Java/JavaVirtualMachines"),
    ]) {
      for (const entry of safeReaddir(root)) {
        push(join(root, entry, "Contents", "Home"));
      }
    }
    push("/Applications/Android Studio.app/Contents/jbr/Contents/Home");
  } else {
    for (const root of [
      "/usr/lib/jvm",
      "/usr/lib64/jvm",
      "/opt/java",
      join(homedir(), ".jdks"),
    ]) {
      for (const entry of safeReaddir(root)) {
        push(join(root, entry));
      }
    }
    for (const studioJbr of [
      "/opt/android-studio/jbr",
      "/usr/local/android-studio/jbr",
      "/snap/android-studio/current/android-studio/jbr",
    ]) {
      push(studioJbr);
    }
  }

  // mise installs (all platforms) and legacy asdf installs.
  const miseDataDirs = [
    process.env.MISE_DATA_DIR,
    join(homedir(), ".local", "share", "mise"),
    join(localAppData, "mise"),
  ];
  for (const dataDir of miseDataDirs) {
    if (!dataDir) {
      continue;
    }
    for (const entry of safeReaddir(join(dataDir, "installs", "java"))) {
      push(join(dataDir, "installs", "java", entry));
    }
  }
  for (const entry of safeReaddir(join(homedir(), ".asdf", "installs", "java"))) {
    push(join(homedir(), ".asdf", "installs", "java", entry));
  }

  return candidates;
}

function selectJavaHome() {
  const seen = new Set();
  const usable = [];
  for (const candidate of candidateJavaHomes()) {
    const home = resolve(candidate);
    if (seen.has(home) || !isUsableJdk(home)) {
      continue;
    }
    seen.add(home);
    usable.push({ home, major: readJavaMajor(home) });
  }
  usable.sort(
    (a, b) =>
      preferredJavaMajors.indexOf(a.major) - preferredJavaMajors.indexOf(b.major) ||
      a.home.localeCompare(b.home),
  );
  return usable[0]?.home ?? null;
}

function selectAndroidHome() {
  const localAppData = process.env.LOCALAPPDATA ?? join(homedir(), "AppData", "Local");
  const candidates = [process.env.ANDROID_HOME, process.env.ANDROID_SDK_ROOT];
  if (isWindows) {
    candidates.push(join(localAppData, "Android", "Sdk"));
  } else if (process.platform === "darwin") {
    candidates.push(join(homedir(), "Library", "Android", "sdk"));
  } else {
    candidates.push(
      join(homedir(), "Android", "Sdk"),
      join(homedir(), "Android", "sdk"),
      "/opt/android-sdk",
      "/usr/lib/android-sdk",
    );
  }
  for (const candidate of candidates) {
    if (!candidate) {
      continue;
    }
    const home = resolve(candidate);
    if (isDirectory(join(home, "platforms")) || isDirectory(join(home, "cmdline-tools"))) {
      return home;
    }
  }
  return null;
}

function propertiesEscape(value) {
  return value.replace(/\\/g, "\\\\").replace(/:/g, "\\:");
}

function ensureLocalProperties(androidHome) {
  const localProperties = join(androidDir, "local.properties");
  const desired = `sdk.dir=${propertiesEscape(androidHome)}\n`;
  if (!existsSync(localProperties)) {
    writeFileSync(localProperties, desired, "utf8");
    log(`wrote ${localProperties}`);
    return;
  }
  try {
    const current = readFileSync(localProperties, "utf8");
    const match = current.match(/^sdk\.dir=(.*)$/m);
    if (match) {
      const configured = match[1].replace(/\\([:\\ ])/g, "$1").trim();
      if (isDirectory(configured)) {
        return;
      }
    }
  } catch {
    // Rewrite a malformed file below.
  }
  writeFileSync(localProperties, desired, "utf8");
  log(`updated ${localProperties}`);
}

function quoteCmdArg(arg) {
  if (arg.length > 0 && /^[A-Za-z0-9_\-.:=*\/\\]+$/.test(arg)) {
    return arg;
  }
  return `"${arg.replace(/"/g, '""')}"`;
}

function runGradle(gradleArgs, env) {
  if (isWindows) {
    const gradlewBat = join(androidDir, "gradlew.bat");
    if (!existsSync(gradlewBat)) {
      console.error(`[android-gradle] Missing Gradle wrapper at ${gradlewBat}`);
      process.exit(1);
    }
    const comSpec = process.env.ComSpec ?? "cmd.exe";
    const forwarded = gradleArgs.map(quoteCmdArg).join(" ");
    // cmd /s /c strips the outermost quote pair, so wrap the whole command once more;
    // windowsVerbatimArguments preserves these quotes instead of Node re-escaping them.
    const commandLine = `""${gradlewBat}" ${forwarded}"`;
    return spawnSync(comSpec, ["/d", "/s", "/c", commandLine], {
      cwd: androidDir,
      stdio: "inherit",
      env,
      windowsVerbatimArguments: true,
    });
  }
  const gradlew = join(androidDir, "gradlew");
  if (!existsSync(gradlew)) {
    console.error(`[android-gradle] Missing Gradle wrapper at ${gradlew}`);
    process.exit(1);
  }
  let result = spawnSync(gradlew, gradleArgs, { cwd: androidDir, stdio: "inherit", env });
  if (result.error?.code === "EACCES") {
    result = spawnSync("sh", [gradlew, ...gradleArgs], { cwd: androidDir, stdio: "inherit", env });
  }
  return result;
}

function main() {
  const gradleArgs = process.argv.slice(2);
  if (gradleArgs.length === 0) {
    gradleArgs.push("tasks");
  }

  const javaHome = selectJavaHome();
  if (!javaHome) {
    console.error(
      "[android-gradle] No JDK 21 or JDK 17 found. Install Eclipse Adoptium JDK 21 or set JAVA_HOME / FABRIK_JAVA_HOME.",
    );
    process.exit(1);
  }
  log(`JAVA_HOME=${javaHome}`);

  const env = { ...process.env, JAVA_HOME: javaHome };
  const pathKey = Object.keys(env).find((key) => key.toLowerCase() === "path") ?? "PATH";
  env[pathKey] = `${join(javaHome, "bin")}${isWindows ? ";" : ":"}${env[pathKey] ?? ""}`;

  const androidHome = selectAndroidHome();
  if (androidHome) {
    env.ANDROID_HOME = androidHome;
    env.ANDROID_SDK_ROOT = androidHome;
    log(`ANDROID_HOME=${androidHome}`);
    ensureLocalProperties(androidHome);
  } else {
    log("warning: Android SDK not found; relying on existing android/local.properties");
  }

  const result = runGradle(gradleArgs, env);
  if (result.error) {
    console.error(`[android-gradle] Failed to launch Gradle: ${result.error.message}`);
  }
  process.exit(result.status ?? (result.error ? 1 : 0));
}

main();
