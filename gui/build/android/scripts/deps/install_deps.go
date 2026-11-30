package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

//nolint:errcheck // best-effort CLI dep installer output; write errors have no caller to report to.
func say(args ...any) {
	fmt.Fprintln(os.Stdout, args...)
}

//nolint:errcheck // best-effort CLI dep installer output; write errors have no caller to report to.
func sayf(format string, args ...any) {
	fmt.Fprintf(os.Stdout, format, args...)
}

func main() {
	say("Checking Android development dependencies...")
	say()

	errors := []string{}
	checkGoTool(&errors)
	androidHome := resolveAndroidHome(&errors)
	checkADB(androidHome, &errors)
	checkEmulatorTool(androidHome, &errors)
	checkNDK(androidHome, &errors)
	checkJavaTool(&errors)
	checkAndroidAVDs(androidHome)
	reportAndroidSummary(errors)
}

// checkGoTool verifies Go is installed, recording an error when it is missing.
func checkGoTool(errors *[]string) {
	if !checkCommand("go", "version") {
		*errors = append(*errors, "Go is not installed. Install from https://go.dev/dl/")
		return
	}
	say("✓ Go is installed")
}

// resolveAndroidHome finds the Android SDK location, recording an error when unset.
func resolveAndroidHome(errors *[]string) string {
	androidHome := os.Getenv("ANDROID_HOME")
	if androidHome == "" {
		androidHome = os.Getenv("ANDROID_SDK_ROOT")
	}
	if androidHome == "" {
		androidHome = defaultAndroidHome()
	}
	if androidHome == "" {
		*errors = append(*errors, "ANDROID_HOME not set. Install Android Studio and set ANDROID_HOME environment variable")
		return ""
	}
	sayf("✓ ANDROID_HOME: %s\n", androidHome)
	return androidHome
}

// defaultAndroidHome probes common SDK locations when ANDROID_HOME is unset.
func defaultAndroidHome() string {
	home, homeErr := os.UserHomeDir()
	if homeErr != nil {
		home = ""
	}
	possiblePaths := []string{
		filepath.Join(home, "Android", "Sdk"),
		filepath.Join(home, "Library", "Android", "sdk"),
		"/usr/local/share/android-sdk",
	}
	for _, p := range possiblePaths {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

// checkADB verifies the adb platform tool is on PATH.
func checkADB(androidHome string, errors *[]string) {
	if checkCommand("adb", "version") {
		say("✓ adb is installed")
		return
	}
	if androidHome != "" {
		platformTools := filepath.Join(androidHome, "platform-tools")
		*errors = append(*errors, fmt.Sprintf("adb not found. Add %s to PATH", platformTools))
		return
	}
	*errors = append(*errors, "adb not found. Install Android SDK Platform-Tools")
}

// checkEmulatorTool verifies the emulator binary is on PATH.
func checkEmulatorTool(androidHome string, errors *[]string) {
	if checkCommand("emulator", "-list-avds") {
		say("✓ Android Emulator is installed")
		return
	}
	if androidHome != "" {
		emulatorPath := filepath.Join(androidHome, "emulator")
		*errors = append(*errors, fmt.Sprintf("emulator not found. Add %s to PATH", emulatorPath))
		return
	}
	*errors = append(*errors, "emulator not found. Install Android Emulator via SDK Manager")
}

// checkNDK verifies the Android NDK is installed under the SDK.
func checkNDK(androidHome string, errors *[]string) {
	ndkHome := os.Getenv("ANDROID_NDK_HOME")
	if ndkHome == "" && androidHome != "" {
		ndkHome = newestNDKDir(filepath.Join(androidHome, "ndk"))
	}
	if ndkHome == "" {
		*errors = append(*errors, "Android NDK not found. "+
			"Install NDK via Android Studio > SDK Manager > SDK Tools > NDK (Side by side)")
		return
	}
	sayf("✓ Android NDK: %s\n", ndkHome)
}

// newestNDKDir returns the first subdirectory of ndkDir, or "" when unreadable.
func newestNDKDir(ndkDir string) string {
	entries, err := os.ReadDir(ndkDir)
	if err != nil {
		return ""
	}
	for _, entry := range entries {
		if entry.IsDir() {
			return filepath.Join(ndkDir, entry.Name())
		}
	}
	return ""
}

// checkJavaTool verifies a Java runtime is installed.
func checkJavaTool(errors *[]string) {
	if checkCommand("java", "-version") {
		say("✓ Java is installed")
		return
	}
	*errors = append(*errors, "Java not found. Install JDK 11+ (OpenJDK recommended)")
}

// checkAndroidAVDs lists AVDs or offers to create one from an installed image.
func checkAndroidAVDs(androidHome string) {
	if !checkCommand("emulator", "-list-avds") {
		return
	}
	//nolint:gosec // dev checker runs fixed emulator binary
	cmd := exec.CommandContext(context.Background(), "emulator", "-list-avds")
	output, err := cmd.Output()
	if err == nil && len(strings.TrimSpace(string(output))) > 0 {
		avds := strings.Split(strings.TrimSpace(string(output)), "\n")
		sayf("✓ Found %d Android Virtual Device(s)\n", len(avds))
		return
	}
	// Mirror the iOS installer, which offers to create a simulator when
	// none exist. Only create from an already-installed system image.
	offerCreateAVD(androidHome)
}

// reportAndroidSummary prints setup instructions and exits nonzero when deps are missing.
func reportAndroidSummary(errors []string) {
	say()
	if len(errors) == 0 {
		say("✓ All Android development dependencies are installed!")
		return
	}
	say("❌ Missing dependencies:")
	for _, err := range errors {
		sayf("   - %s\n", err)
	}
	say()
	say("Setup instructions:")
	say("1. Install Android Studio: https://developer.android.com/studio")
	say("2. Open SDK Manager and install:")
	say("   - Android SDK Platform (API 35)")
	say("   - Android SDK Build-Tools")
	say("   - Android SDK Platform-Tools")
	say("   - Android Emulator")
	say("   - NDK (Side by side)")
	say("3. Set environment variables:")
	if runtime.GOOS == "darwin" {
		say("   export ANDROID_HOME=$HOME/Library/Android/sdk")
	} else {
		say("   export ANDROID_HOME=$HOME/Android/Sdk")
	}
	say("   export PATH=$PATH:$ANDROID_HOME/platform-tools:$ANDROID_HOME/emulator")
	say("4. Create an AVD via Android Studio > Tools > Device Manager")
	os.Exit(1)
}

func checkCommand(name string, args ...string) bool {
	//nolint:gosec // dev dependency checker runs fixed binaries (adb, java, emulator) with static args
	cmd := exec.CommandContext(context.Background(), name, args...)
	cmd.Stdout = nil
	cmd.Stderr = nil
	return cmd.Run() == nil
}

// offerCreateAVD mirrors the iOS installer's simulator offer: when no AVD
// exists, offer to create one — but ONLY from a system image that is already
// installed. We never run sdkmanager here (a multi-GB download with a license
// prompt is a surprise the user should trigger themselves).
func offerCreateAVD(androidHome string) {
	abi := "x86_64"
	if runtime.GOARCH == "arm64" {
		abi = "arm64-v8a"
	}

	// Find the highest-API installed system image matching the host ABI.
	// The API level must be compared numerically: lexicographic sorting
	// would rank android-9 above android-35.
	var img string
	if androidHome != "" {
		matches, globErr := filepath.Glob(filepath.Join(androidHome, "system-images", "android-*", "*", abi))
		if globErr != nil {
			matches = nil
		}
		bestAPI := -1
		for _, m := range matches {
			apiDir := filepath.Base(filepath.Dir(filepath.Dir(m)))
			api, err := strconv.Atoi(strings.TrimPrefix(apiDir, "android-"))
			if err != nil {
				continue // preview/extension images (e.g. android-35-ext14)
			}
			if api > bestAPI {
				bestAPI = api
				img = m
			}
		}
	}

	avdmanager := findAVDManager(androidHome)

	if img == "" || avdmanager == "" {
		say("⚠ No Android Virtual Devices found.")
		say("   Install a system image and create an AVD, e.g.:")
		sayf("     sdkmanager 'system-images;android-35;google_apis;%s'\n", abi)
		sayf("     avdmanager create avd --name wails --package "+
			"'system-images;android-35;google_apis;%s' --device pixel_7\n", abi)
		return
	}

	// Derive the package path from the installed image directory, e.g.
	//   <sdk>/system-images/android-35/google_apis/arm64-v8a
	//   -> system-images;android-35;google_apis;arm64-v8a
	rel := strings.TrimPrefix(img, filepath.Join(androidHome, "system-images")+string(os.PathSeparator))
	pkg := "system-images;" + strings.ReplaceAll(rel, string(os.PathSeparator), ";")

	say("⚠ No Android Virtual Devices found.")
	sayf("   Would you like to create a 'wails' AVD from %s?\n", pkg)
	if !promptUser("Create AVD?") {
		say("   Skipping AVD creation.")
		sayf("   Create manually: avdmanager create avd --name wails --package '%s' --device pixel_7\n", pkg)
		return
	}

	//nolint:gosec // dev tool creates AVD from locally installed system image, user-confirmed
	cmd := exec.CommandContext(
		context.Background(),
		avdmanager,
		"create",
		"avd",
		"--name",
		"wails",
		"--package",
		pkg,
		"--device",
		"pixel_7",
		"--force",
	)
	cmd.Stdin = strings.NewReader("no\n") // decline the custom hardware-profile prompt
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		sayf("   Failed to create AVD: %v\n", err)
	} else {
		say("   ✅ 'wails' AVD created")
	}
}

// findAVDManager returns the avdmanager path from PATH, or from the SDK's
// cmdline-tools (preferring the newest version), or "" if not found.
func findAVDManager(androidHome string) string {
	if p, err := exec.LookPath("avdmanager"); err == nil {
		return p
	}
	if androidHome != "" {
		matches, globErr := filepath.Glob(filepath.Join(androidHome, "cmdline-tools", "*", "bin", "avdmanager"))
		if globErr != nil {
			matches = nil
		}
		// Prefer the "latest" alias; otherwise compare versions numerically
		// ("9.0" would lexicographically outrank "11.0").
		best := ""
		bestVersion := -1.0
		for _, m := range matches {
			version := filepath.Base(filepath.Dir(filepath.Dir(m)))
			if version == "latest" {
				return m
			}
			v, err := strconv.ParseFloat(version, 64)
			if err != nil {
				v = 0
			}
			if v > bestVersion {
				bestVersion = v
				best = m
			}
		}
		return best
	}
	return ""
}

func promptUser(question string) bool {
	if os.Getenv("CI") != "" || os.Getenv("TASK_FORCE_YES") == "true" {
		sayf("%s [y/N]: y (auto-accepted)\n", question)
		return true
	}
	reader := bufio.NewReader(os.Stdin)
	sayf("%s [y/N]: ", question)
	response, err := reader.ReadString('\n')
	if err != nil {
		return false
	}
	response = strings.ToLower(strings.TrimSpace(response))
	return response == "y" || response == "yes"
}
