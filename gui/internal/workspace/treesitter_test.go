package workspace

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLinguistRecognizesDart(t *testing.T) {
	pre := preclassifyFileLinguist("lib/main.dart", "main.dart", nil)
	cls := finalizeFileLinguist(pre, nil)
	if cls.Language != "Dart" {
		t.Fatalf("Dart classification = %+v", cls)
	}
	if !cls.EligibleForCode {
		t.Fatal("Dart must be eligible for static Languages")
	}
	if got := colorForLanguage("Dart"); got != "#00B4AB" {
		t.Fatalf("Dart color = %q", got)
	}
	if got := languageForFile("main.dart"); got != "Dart" {
		t.Fatalf("languageForFile(main.dart) = %q", got)
	}
}

func TestTokeiCountsDart(t *testing.T) {
	src := []byte("// comment\nvoid main() {\n  /* block */\n  final s = \"x\";\n}\n")
	lines, code, comments, blanks := countTokeiContent(src, "Dart")
	if lines != 5 || code != 3 || comments != 2 || blanks != 0 {
		t.Fatalf("Dart LOC = lines:%d code:%d comments:%d blanks:%d", lines, code, comments, blanks)
	}
}

func TestDiscoverDartTasks(t *testing.T) {
	root := t.TempDir()
	manifest := "name: demo\ndependencies:\n  flutter:\n    sdk: flutter\n"
	if err := os.WriteFile(filepath.Join(root, "pubspec.yaml"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	discovery, err := DiscoverRepoTasks(root)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, task := range discovery.Tasks {
		got[task.Runner+":"+task.Name] = true
	}
	for _, want := range []string{"flutter:flutter test", "flutter:flutter analyze", "flutter:flutter pub get", "flutter:flutter build"} {
		if !got[want] {
			t.Fatalf("missing task %q in %+v", want, discovery.Tasks)
		}
	}
}
