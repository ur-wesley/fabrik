package chatintent

import "strings"

type verbGroup int

const (
	groupNone verbGroup = iota
	groupEdit
	groupBuild
	groupExecute
	groupInspect
	groupPlan
	groupTools
)

func set(items ...string) map[string]bool {
	m := make(map[string]bool, len(items))
	for _, item := range items {
		m[item] = true
	}
	return m
}

func hasAny(ws []string, items map[string]bool) bool {
	for _, w := range ws {
		if items[w] {
			return true
		}
	}
	return false
}

func hasWordIn(ws []string, word string) bool {
	for _, w := range ws {
		if w == word {
			return true
		}
	}
	return false
}

func hasPhrase(ws []string, phrase string) bool {
	return phraseIndex(ws, phrase) >= 0
}

func phraseIndex(ws []string, phrase string) int {
	parts := strings.Fields(phrase)
	if len(parts) == 0 || len(parts) > len(ws) {
		return -1
	}
	for i := 0; i+len(parts) <= len(ws); i++ {
		match := true
		for j := range parts {
			if ws[i+j] != parts[j] {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}

func startsWith(ws, prefix []string) bool {
	if len(prefix) == 0 || len(prefix) > len(ws) {
		return false
	}
	for i := range prefix {
		if ws[i] != prefix[i] {
			return false
		}
	}
	return true
}

//nolint:gochecknoglobals // read-only vocabulary table.
var verbGroups = map[string]verbGroup{
	// Edits and code changes.
	"add": groupEdit, "implement": groupEdit, "fix": groupEdit, "change": groupEdit,
	"rename": groupEdit, "move": groupEdit, "delete": groupEdit, "remove": groupEdit,
	"refactor": groupEdit, "update": groupEdit, "edit": groupEdit, "write": groupEdit,
	"modify": groupEdit, "replace": groupEdit, "migrate": groupEdit, "port": groupEdit,
	"upgrade": groupEdit, "generate": groupEdit, "scaffold": groupEdit, "apply": groupEdit,
	"patch": groupEdit, "adjust": groupEdit, "correct": groupEdit, "extract": groupEdit,
	"inline": groupEdit, "wire": groupEdit, "enable": groupEdit, "integrate": groupEdit,
	"configure": groupEdit, "install": groupEdit, "support": groupEdit, "create": groupEdit,
	"umsetzen": groupEdit, "umsetze": groupEdit, "implementiere": groupEdit,
	"implementieren": groupEdit, "ändere": groupEdit, "ändern": groupEdit,
	"behebe": groupEdit, "beheben": groupEdit, "repariere": groupEdit, "entferne": groupEdit,
	"lösche": groupEdit, "umbenennen": groupEdit, "verschiebe": groupEdit,
	"aktualisiere": groupEdit, "erweitere": groupEdit, "schreibe": groupEdit,
	"korrigiere": groupEdit, "anpassen": groupEdit, "passe": groupEdit, "migriere": groupEdit,
	"integriere": groupEdit, "einbauen": groupEdit, "hinzufügen": groupEdit, "füge": groupEdit,
	"realisiere": groupEdit, "erstelle": groupEdit, "erstellen": groupEdit, "anlegen": groupEdit,

	// Builds.
	"build": groupBuild, "rebuild": groupBuild, "compile": groupBuild, "bundle": groupBuild,
	"package": groupBuild, "baue": groupBuild, "bauen": groupBuild, "kompiliere": groupBuild,
	"kompilieren": groupBuild, "erzeuge": groupBuild, "erzeugen": groupBuild,

	// Other explicit execution.
	"run": groupExecute, "execute": groupExecute, "start": groupExecute, "test": groupExecute,
	"lint": groupExecute, "starte": groupExecute, "starten": groupExecute, "teste": groupExecute,
	"testen": groupExecute, "führe": groupExecute, "ausführen": groupExecute, "ausführe": groupExecute,
	"laufen": groupExecute, "lass": groupExecute,

	// Read-only inspection.
	"check": groupInspect, "inspect": groupInspect, "investigate": groupInspect,
	"confirm": groupInspect, "examine": groupInspect, "review": groupInspect, "audit": groupInspect,
	"verify": groupInspect, "prüfe": groupInspect, "prüfen": groupInspect, "kontrolliere": groupInspect,
	"checke": groupInspect, "schaue": groupInspect, "schauen": groupInspect, "finde": groupInspect,
	"herausfinden": groupInspect,

	// Planning.
	"plan": groupPlan, "outline": groupPlan, "sketch": groupPlan, "draft": groupPlan,
	"propose": groupPlan, "roadmap": groupPlan, "plane": groupPlan, "planen": groupPlan,
	"skizziere": groupPlan, "entwirf": groupPlan, "schlage": groupPlan,

	// Named tool actions.
	"track": groupTools, "tracke": groupTools, "verfolge": groupTools, "file": groupTools,
	"promote": groupTools, "assign": groupTools, "link": groupTools, "queue": groupTools,
	"draw": groupTools, "visualize": groupTools, "visualise": groupTools, "render": groupTools,
	"zeichne": groupTools, "zeichnen": groupTools, "veröffentliche": groupTools,
}

//nolint:gochecknoglobals // read-only vocabulary table.
var contentVerbs = set(
	"implement", "fix", "change", "rename", "delete", "remove", "refactor", "modify",
	"replace", "migrate", "port", "upgrade", "apply", "patch", "configure", "install",
	"inline", "integrate", "implementiere", "implementieren", "ändere", "behebe",
)

//nolint:gochecknoglobals // read-only vocabulary table.
var questionWords = set(
	"how", "what", "why", "when", "where", "which", "who", "whose", "whether",
	"is", "are", "was", "were", "am", "do", "does", "did", "can", "could", "would",
	"will", "should", "shall", "may", "might", "have", "has",
	"wie", "was", "warum", "wieso", "weshalb", "wann", "wo", "wer", "welche", "welcher",
	"ist", "sind", "war", "waren", "wäre", "kann", "können", "könnte", "könnten",
	"würde", "würden", "soll", "sollen", "darf", "dürfen", "muss", "müssen",
	"gibt", "hast", "haben", "bin", "bist",
)

//nolint:gochecknoglobals // read-only vocabulary table.
var askPhrases = []string{
	"would it be possible", "is it possible", "is that possible",
	"would that be possible", "would this be possible", "is this possible",
	"is that impossible", "is it feasible", "is that feasible", "would that be feasible",
	"would that work", "would it work", "is it supported", "is that supported",
	"does it work", "can it work", "is there a way",
	"wäre das möglich", "wäre es möglich", "ist das möglich", "ist es möglich",
	"geht das", "ist das unterstützt", "kann man das",
}

//nolint:gochecknoglobals // read-only vocabulary table.
var imperativeCues = set("please", "bitte", "now", "jetzt", "sofort")

//nolint:gochecknoglobals // read-only vocabulary table.
var modalWords = set("can", "could", "would", "will", "kannst", "könntest", "würdest", "darfst")

//nolint:gochecknoglobals // read-only vocabulary table.
var secondPerson = set("you", "u", "du", "dir", "dich", "ihr")

//nolint:gochecknoglobals // read-only vocabulary table.
var prefixPhrases = [][]string{
	{"go", "ahead", "and"}, {"go", "ahead"}, {"do", "it"}, {"make", "it", "so"},
	{"i", "want", "you", "to"}, {"i", "would", "like", "you", "to"}, {"i'd", "like", "you", "to"},
	{"can", "you"}, {"could", "you"}, {"would", "you"}, {"will", "you"},
	{"kannst", "du", "bitte"}, {"kannst", "du"}, {"könntest", "du"}, {"würdest", "du"},
	{"bitte", "jetzt"}, {"jetzt", "bitte"},
	{"please", "now"}, {"now", "please"}, {"please"}, {"bitte"}, {"jetzt"},
	{"then"}, {"and", "then"}, {"and"}, {"also"}, {"so"}, {"ok"}, {"okay"}, {"just"},
	{"dann"}, {"und"}, {"mach", "das"}, {"mach"}, {"leg", "los"},
}

//nolint:gochecknoglobals // read-only vocabulary table.
var fillerWords = set(
	"the", "a", "an", "this", "that", "these", "those", "my", "our", "your",
	"den", "die", "das", "der", "dem", "einen", "eine", "ein", "mir", "mich", "mal", "doch",
)

//nolint:gochecknoglobals // read-only vocabulary table.
var gateNouns = set(
	"test", "tests", "lint", "gates", "gate", "checks", "quality", "verification", "verify",
	"suite", "suites", "vitest", "jest", "playwright",
)

//nolint:gochecknoglobals // read-only vocabulary table.
var buildNouns = set("build", "builds", "bundle", "compiled", "binary", "dist")

//nolint:gochecknoglobals // read-only vocabulary tables.
var implementationObjects = set("subagent", "subagents", "component", "dashboard", "website", "integration", "ui", "prototype", "page", "widget")

//nolint:gochecknoglobals // read-only vocabulary tables.
var compileTargets = set("flutter", "android", "ios", "release", "binary", "bundle", "dist", "apk", "compile")

//nolint:gochecknoglobals // read-only vocabulary table.
var planNouns = set(
	"plan", "plans", "steps", "step", "outline", "roadmap", "approach", "strategy", "proposal",
	"schritte", "planung",
)

//nolint:gochecknoglobals // read-only vocabulary table.
var planPrefixVerbs = set("make", "create", "generate", "write", "give", "produce", "propose", "draft", "mach", "gib", "schreibe")

//nolint:gochecknoglobals // read-only vocabulary table.
var trackerNouns = set(
	"issue", "issues", "ticket", "tickets", "epic", "epics", "backlog",
)

//nolint:gochecknoglobals // read-only vocabulary table.
var stepNouns = set("task", "tasks", "step", "steps")

//nolint:gochecknoglobals // read-only vocabulary table.
var trackerVerbs = set(
	"create", "file", "open", "close", "claim", "track", "list", "show", "promote",
	"assign", "link", "queue", "update", "add", "move",
	"erstelle", "erstellen", "anlegen", "tracke", "verfolge", "zeige", "liste",
	"schließe", "verschiebe", "verknüpfe",
)

//nolint:gochecknoglobals // read-only vocabulary table.
var boardNouns = set("board", "boards", "canvas", "card", "cards", "backlog")

//nolint:gochecknoglobals // read-only vocabulary table.
var boardVerbs = set(
	"add", "move", "promote", "publish", "queue", "create", "draw", "put", "sync", "update",
	"verschiebe", "hinzufügen", "veröffentliche",
)

//nolint:gochecknoglobals // read-only vocabulary table.
var visualizeVerbs = set("draw", "visualize", "visualise", "render", "zeichne", "zeichnen")

//nolint:gochecknoglobals // read-only vocabulary table.
var visualizeNouns = set(
	"diagram", "diagrams", "diagramm", "chart", "charts", "flowchart", "flow", "graph", "visual",
)

//nolint:gochecknoglobals // read-only vocabulary table.
var ackWords = set(
	"thanks", "thank", "thx", "ty", "cheers", "great", "perfect", "nice", "cool", "awesome",
	"ok", "okay", "k", "yes", "yep", "yeah", "yup", "sure", "right", "correct", "agreed",
	"agree", "lgtm", "good", "fine", "noted", "accepted", "accept", "approve", "approved",
	"sounds", "danke", "super", "passt", "ja", "gerne", "toll", "prima",
)

//nolint:gochecknoglobals // read-only vocabulary table.
var vetoPhrases = []string{
	"do not run anything", "don't run anything", "do not run any command", "don't run any command",
	"do not run commands", "don't run commands", "no commands", "without running anything",
	"do not change anything", "don't change anything", "do not modify anything",
	"don't modify anything", "do not edit anything", "don't edit anything",
	"only explain", "just explain", "explain only", "answer only", "only answer",
	"just an explanation", "only want an explanation",
	"read only", "read-only",
	"führe nichts aus", "nichts ausführen", "ohne auszuführen", "keine befehle",
	"nur erklären", "nur antworten", "nur eine erklärung", "keine änderungen", "nichts ändern",
}

//nolint:gochecknoglobals // read-only vocabulary table.
var exclusionPhrases = []string{
	"do not deploy", "don't deploy", "no deployment", "without deploying",
	"do not publish", "don't publish", "no publish", "without publishing",
	"do not commit", "don't commit", "no commits", "without committing",
	"do not push", "don't push", "without pushing",
	"do not sync", "don't sync", "do not delete tests", "don't delete tests",
	"leave tests alone", "do not touch tests", "don't touch tests",
	"nicht deployen", "nicht veröffentlichen", "nicht committen",
}

//nolint:gochecknoglobals // read-only vocabulary table.
var commandWords = set(
	"go", "npm", "pnpm", "yarn", "bun", "node", "deno", "flutter", "dart", "cargo", "rustc",
	"gradle", "gradlew", "mvn", "make", "cmake", "docker", "podman", "kubectl", "helm",
	"terraform", "python", "python3", "pip", "uv", "poetry", "git", "gh", "rg", "grep",
	"curl", "wget", "ssh", "scp", "systemctl", "cd", "ls", "cat", "rm", "cp", "mv",
	"mkdir", "touch", "export", "sudo", "brew", "apt", "winget", "mise",
)

//nolint:gochecknoglobals // read-only vocabulary table.
var explainCues = set(
	"error", "errors", "fails", "failed", "failing", "why", "mean", "meaning", "means",
	"log", "logs", "output", "traceback", "exception", "shows", "showed", "says", "said",
	"fehler", "bedeutet", "warum", "protokoll", "ausgabe",
)

//nolint:gochecknoglobals // read-only vocabulary table.
var howToPhrases = []string{"how to", "how do i", "how does", "wie funktioniert", "wie kann man"}

//nolint:gochecknoglobals // read-only vocabulary table.
var conditionalWords = set("if", "falls", "wenn", "dann")
