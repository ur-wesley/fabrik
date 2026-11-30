// install_deps.go - iOS development dependency checker
// This script checks for required iOS development tools.
// It's designed to be portable across different shells by using Go instead of shell scripts.
//
// Usage:
//   go run install_deps.go                      # Interactive mode
//   TASK_FORCE_YES=true go run install_deps.go  # Auto-accept prompts
//   CI=true go run install_deps.go              # CI mode (auto-accept)

package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

type Dependency struct {
	CheckFunc  func() (bool, string) // Returns (success, details)
	Name       string
	InstallMsg string
	SuccessMsg string
	FailureMsg string
	InstallCmd []string
	Required   bool
}

//nolint:errcheck // best-effort CLI dep installer output; write errors have no caller to report to.
func say(args ...any) {
	fmt.Fprintln(os.Stdout, args...)
}

//nolint:errcheck // best-effort CLI dep installer output; write errors have no caller to report to.
func sayf(format string, args ...any) {
	fmt.Fprintf(os.Stdout, format, args...)
}

func main() {
	say("Checking iOS development dependencies...")
	say("=" + strings.Repeat("=", 50))
	say()

	hasErrors := checkIOSDependencies(iosDependencies())
	if checkIOSSimulators() {
		hasErrors = true
	}
	reportIOSSummary(hasErrors)
}

// checkIOSDependencies runs every declared dependency check, offering fixes.
func checkIOSDependencies(dependencies []Dependency) bool {
	hasErrors := false
	for _, dep := range dependencies {
		if !checkIOSDependency(dep) {
			hasErrors = true
		}
	}
	return hasErrors
}

// checkIOSDependency runs one dependency check; true means a required dep failed.
func checkIOSDependency(dep Dependency) bool {
	success, details := dep.CheckFunc()
	if success {
		msg := dep.SuccessMsg
		if details != "" {
			msg = fmt.Sprintf("%s (%s)", dep.SuccessMsg, details)
		}
		say(msg)
		return false
	}
	say(dep.FailureMsg)
	if details != "" {
		sayf("   Details: %s\n", details)
	}
	if !dep.Required {
		return false
	}
	if len(dep.InstallCmd) == 0 {
		say("   " + dep.InstallMsg)
		return true
	}
	say()
	say("   " + dep.InstallMsg)
	sayf("   Fix command: %s\n", strings.Join(dep.InstallCmd, " "))
	if promptUser("Do you want to run this command?") {
		runIOSInstallCommand(dep)
		return true
	}
	sayf("   Please run manually: %s\n", strings.Join(dep.InstallCmd, " "))
	return true
}

// runIOSInstallCommand executes a user-confirmed fix command, exiting on failure.
func runIOSInstallCommand(dep Dependency) {
	say("Running command...")
	//nolint:gosec // user-confirmed install command from fixed dependency list
	cmd := exec.CommandContext(context.Background(), dep.InstallCmd[0], dep.InstallCmd[1:]...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	if err := cmd.Run(); err != nil {
		sayf("Command failed: %v\n", err)
		os.Exit(1)
	}
	say("✅ Command completed. Please run this check again.")
}

// checkIOSSimulators verifies iPhone simulator devices exist; true means errors found.
func checkIOSSimulators() bool {
	say()
	say("Checking for iPhone simulator devices...")
	if !checkCommand([]string{"xcrun", "simctl", "list", "devices"}) {
		say("❌ Cannot check for iPhone simulators")
		return true
	}
	//nolint:gosec // dev checker runs fixed binary
	out, err := exec.CommandContext(context.Background(), "xcrun", "simctl", "list", "devices").Output()
	if err != nil {
		say("❌ Failed to list simulator devices")
		return true
	}
	if strings.Contains(string(out), "iPhone") {
		sayf("✅ %d iPhone simulator device(s) available\n", countIPhoneDevices(string(out)))
		return false
	}
	offerIOSSimulator()
	return false
}

// countIPhoneDevices counts available iPhone lines in simctl device output.
func countIPhoneDevices(out string) int {
	count := 0
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "iPhone") && !strings.Contains(line, "unavailable") {
			count++
		}
	}
	return count
}

// offerIOSSimulator offers to create an iPhone simulator from the latest runtime.
func offerIOSSimulator() {
	say("⚠️  No iPhone simulator devices found")
	say()
	//nolint:gosec // dev checker runs fixed binary
	runtimeOut, err := exec.CommandContext(context.Background(), "xcrun", "simctl", "list", "runtimes").Output()
	if err != nil {
		say("   Failed to get iOS runtimes:", err)
		return
	}
	latestRuntime := latestIOSRuntime(string(runtimeOut))
	if latestRuntime == "" {
		say("   No iOS runtime found. Please install iOS simulators in Xcode:")
		say("   Xcode → Settings → Platforms → iOS")
		return
	}
	say("   Would you like to create an iPhone 15 Pro simulator?")
	createCmd := []string{"xcrun", "simctl", "create", "iPhone 15 Pro", "iPhone 15 Pro", latestRuntime}
	sayf("   Command: %s\n", strings.Join(createCmd, " "))
	if !promptUser("Create simulator?") {
		say("   Skipping simulator creation")
		sayf("   Create manually: %s\n", strings.Join(createCmd, " "))
		return
	}
	//nolint:gosec // user-confirmed simulator creation with fixed xcrun binary
	cmd := exec.CommandContext(context.Background(), createCmd[0], createCmd[1:]...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if runErr := cmd.Run(); runErr != nil {
		sayf("   Failed to create simulator: %v\n", runErr)
		return
	}
	say("   ✅ iPhone 15 Pro simulator created")
}

// latestIOSRuntime returns the last available iOS runtime identifier in simctl output.
func latestIOSRuntime(runtimeOut string) string {
	latestRuntime := ""
	for _, line := range strings.Split(runtimeOut, "\n") {
		if !strings.Contains(line, "iOS") || strings.Contains(line, "unavailable") {
			continue
		}
		if parts := strings.Fields(line); len(parts) > 0 {
			latestRuntime = parts[len(parts)-1]
		}
	}
	return latestRuntime
}

// reportIOSSummary prints the final verdict, exiting nonzero when deps are missing.
func reportIOSSummary(hasErrors bool) {
	say()
	say("=" + strings.Repeat("=", 50))
	if !hasErrors {
		say("✅ All required dependencies are installed!")
		say("   You're ready for iOS development with Wails!")
		return
	}
	say("❌ Some required dependencies are missing or misconfigured.")
	say()
	say("Quick setup guide:")
	say("1. Install Xcode from Mac App Store (if not installed)")
	say("2. Open Xcode once and agree to the license")
	say("3. Install additional components when prompted")
	say("4. Run: sudo xcode-select -s /Applications/Xcode.app/Contents/Developer")
	say("5. Download iOS simulators: Xcode → Settings → Platforms → iOS")
	say("6. Run this check again")
	os.Exit(1)
}

// iosDependencies declares every iOS development tool check.
func iosDependencies() []Dependency {
	return []Dependency{
		{
			Name:       "Xcode",
			CheckFunc:  checkXcodeVersion,
			Required:   true,
			InstallMsg: "Please install Xcode from the Mac App Store:\n" +
				"   https://apps.apple.com/app/xcode/id497799835\n" +
				"   Xcode is REQUIRED for iOS development (includes iOS SDKs, simulators, and frameworks)",
			SuccessMsg: "✅ Xcode found",
			FailureMsg: "❌ Xcode not found (REQUIRED)",
		},
		{
			Name:       "Xcode Developer Path",
			CheckFunc:  checkXcodeDeveloperPath,
			Required:   true,
			InstallCmd: []string{"sudo", "xcode-select", "-s", "/Applications/Xcode.app/Contents/Developer"},
			InstallMsg: "Xcode developer path needs to be configured",
			SuccessMsg: "✅ Xcode developer path configured",
			FailureMsg: "❌ Xcode developer path not configured correctly",
		},
		{
			Name:       "iOS SDK",
			CheckFunc:  checkIOSSIMSDK,
			Required:   true,
			InstallMsg: "iOS SDK comes with Xcode. Please ensure Xcode is properly installed.",
			SuccessMsg: "✅ iOS SDK found with UIKit framework",
			FailureMsg: "❌ iOS SDK not found or incomplete",
		},
		{
			Name:       "iOS Simulator Runtime",
			CheckFunc:  checkIOSSimulatorRuntime,
			Required:   true,
			InstallMsg: "iOS Simulator runtimes come with Xcode. You may need to download them:\n" +
				"   Xcode → Settings → Platforms → iOS",
			SuccessMsg: "✅ iOS Simulator runtime available",
			FailureMsg: "❌ iOS Simulator runtime not available",
		},
	}
}

// checkXcodeVersion reports the installed Xcode version.
func checkXcodeVersion() (bool, string) {
	if !checkCommand([]string{"xcodebuild", "-version"}) {
		return false, ""
	}
	//nolint:gosec // dev checker runs fixed Xcode binary
	out, err := exec.CommandContext(context.Background(), "xcodebuild", "-version").Output()
	if err != nil {
		return false, ""
	}
	if lines := strings.Split(string(out), "\n"); len(lines) > 0 {
		return true, strings.TrimSpace(lines[0])
	}
	return true, ""
}

// checkXcodeDeveloperPath verifies xcode-select points at Xcode.app.
func checkXcodeDeveloperPath() (bool, string) {
	//nolint:gosec // dev checker runs fixed binary
	out, err := exec.CommandContext(context.Background(), "xcode-select", "-p").Output()
	if err != nil {
		return false, "xcode-select not configured"
	}
	path := strings.TrimSpace(string(out))
	if _, statErr := os.Stat(path); statErr != nil {
		return false, "Invalid Xcode path"
	}
	if !strings.Contains(path, "Xcode.app") {
		return false, fmt.Sprintf("Points to %s (should be Xcode.app)", path)
	}
	return true, path
}

// checkIOSSIMSDK verifies the iPhone simulator SDK and UIKit exist.
func checkIOSSIMSDK() (bool, string) {
	//nolint:gosec // dev checker runs fixed binary
	cmd := exec.CommandContext(context.Background(), "xcrun", "--sdk", "iphonesimulator", "--show-sdk-path")
	output, err := cmd.Output()
	if err != nil {
		return false, "Cannot find iOS SDK"
	}
	sdkPath := strings.TrimSpace(string(output))
	if _, statErr := os.Stat(sdkPath); statErr != nil {
		return false, "iOS SDK path not found"
	}
	uikitPath := fmt.Sprintf("%s/System/Library/Frameworks/UIKit.framework", sdkPath)
	if _, statErr := os.Stat(uikitPath); statErr != nil {
		return false, "UIKit.framework not found"
	}
	//nolint:gosec // dev checker runs fixed binary
	versionCmd := exec.CommandContext(
		context.Background(),
		"xcrun",
		"--sdk",
		"iphonesimulator",
		"--show-sdk-version",
	)
	versionOut, versionErr := versionCmd.Output()
	if versionErr != nil {
		versionOut = nil
	}
	return true, fmt.Sprintf("iOS %s SDK", strings.TrimSpace(string(versionOut)))
}

// checkIOSSimulatorRuntime counts installed iOS simulator runtimes.
func checkIOSSimulatorRuntime() (bool, string) {
	if !checkCommand([]string{"xcrun", "simctl", "help"}) {
		return false, ""
	}
	//nolint:gosec // dev checker runs fixed binary
	out, err := exec.CommandContext(context.Background(), "xcrun", "simctl", "list", "runtimes").Output()
	if err != nil {
		return false, "Cannot access simulator"
	}
	count, versions := countIOSRuntimes(strings.Split(string(out), "\n"))
	if count > 0 {
		return true, fmt.Sprintf("%d runtime(s): %s", count, strings.Join(versions, ", "))
	}
	return false, "No iOS runtimes installed"
}

// countIOSRuntimes tallies available iOS runtimes and their versions.
func countIOSRuntimes(lines []string) (int, []string) {
	count := 0
	var versions []string
	for _, line := range lines {
		if !strings.Contains(line, "iOS") || strings.Contains(line, "unavailable") {
			continue
		}
		count++
		if parts := strings.Fields(line); len(parts) > 2 {
			for _, part := range parts {
				if strings.HasPrefix(part, "(") && strings.HasSuffix(part, ")") {
					versions = append(versions, strings.Trim(part, "()"))
					break
				}
			}
		}
	}
	return count, versions
}

func checkCommand(args []string) bool {
	if len(args) == 0 {
		return false
	}
	//nolint:gosec // dev checker runs fixed binaries
	cmd := exec.CommandContext(context.Background(), args[0], args[1:]...)
	cmd.Stdout = nil
	cmd.Stderr = nil
	err := cmd.Run()
	return err == nil
}

func promptUser(question string) bool {
	// Check if we're in a non-interactive environment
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