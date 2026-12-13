package chatintent

import "strings"

const clarifyPrompt = "Do you want me to check feasibility or go ahead and do it?"

// decide resolves the message body once the role and exclusions are known.
func (t turn) decide() Decision {
	if target := t.entityTarget(); target != "" && !contentVerbIn(words(t.text)) {
		return Decision{Kind: KindTools, Target: target, Reason: "message-references-tools", Source: "message"}
	}
	if t.pastedCommand() && !t.hasImperativeCue() {
		return Decision{Kind: KindAnswer, Reason: "pasted-command", Source: "message"}
	}

	var (
		best        Decision
		question    Decision
		haveQuest   bool
		conditional bool
	)
	for _, seg := range t.segments() {
		ws := words(seg.text)
		if len(ws) == 0 || isAck(ws) {
			continue
		}
		if isConditional(ws) {
			conditional = true
			continue
		}
		asked := t.isQuestion(seg, ws)
		if decision, ok := t.actionFor(ws); ok && (!asked || t.upgradeCue(ws)) {
			if stronger(decision, best) {
				best = decision
			}
			continue
		}
		if asked && !haveQuest {
			question = t.questionFor(ws)
			haveQuest = true
		}
	}

	switch {
	case best.Kind != "":
		return best
	case conditional:
		return Decision{Kind: KindInspect, Reason: "conditional-request", Source: "message"}
	case haveQuest:
		return question
	case t.desireStatement():
		return Decision{Kind: KindClarify, Reason: "ambiguous-goal", Question: clarifyPrompt, Source: "message"}
	}
	return Decision{Kind: KindAnswer, Reason: "no-explicit-action", Source: "message"}
}

// actionFor reads one segment as an instruction. A segment that only explains
// a topic is not an instruction even when it names an action.
func (t turn) actionFor(ws []string) (Decision, bool) {
	if explainsHow(ws) {
		return Decision{}, false
	}
	if toolsRequest(ws) && !contentVerbIn(ws) {
		return Decision{Kind: KindTools, Target: toolsTarget(ws), Reason: "explicit-tools-request", Source: "message"}, true
	}
	core, stripped := stripPrefixes(ws)
	if planRequest(core) {
		return Decision{Kind: KindPlan, Reason: "explicit-plan-request", Source: "message"}, true
	}

	if stripped {
		core = dropFillers(core)
	}
	if len(core) == 0 {
		return Decision{}, false
	}
	// "Create a build" requests an artifact. "Create a build script"
	// requests code. Keep the former out of the implementation provider.
	if requestsArtifact(core) {
		return Decision{Kind: KindBuild, Target: buildTarget(t.raw), Reason: "explicit-build", Source: "message"}, true
	}
	// A polite prefix doesn't turn a later topic into an imperative (e.g.
	// "could you explain the build"). German may put the verb last.
	group := verbGroups[core[0]]
	if group == groupNone && stripped && core[len(core)-1] == "ausführen" {
		group = groupExecute
	}
	if len(core) > 1 && (explainCues[core[1]] || core[1] == "is" || core[1] == "was") {
		return Decision{}, false
	}

	switch group {
	case groupNone:
		return Decision{}, false
	case groupEdit:
		return Decision{Kind: KindImplement, Reason: "explicit-implementation", Source: "message"}, true
	case groupBuild:
		if hasAny(core, implementationObjects) && !hasAny(core, compileTargets) {
			return Decision{Kind: KindImplement, Reason: "explicit-implementation", Source: "message"}, true
		}
		return Decision{Kind: KindBuild, Target: buildTarget(t.raw), Reason: "explicit-build", Source: "message"}, true
	case groupExecute:
		return t.executeDecision(ws), true
	case groupInspect:
		return Decision{Kind: KindInspect, Reason: "explicit-inspection", Source: "message"}, true
	case groupPlan:
		return Decision{Kind: KindPlan, Reason: "explicit-plan-request", Source: "message"}, true
	case groupTools:
		return Decision{Kind: KindTools, Target: toolsTarget(ws), Reason: "explicit-tools-request", Source: "message"}, true
	}
	return Decision{}, false
}

func requestsArtifact(ws []string) bool {
	switch ws[0] {
	case "make", "create", "generate", "produce", "erstelle", "erzeuge":
	default:
		return false
	}
	for i, word := range ws {
		if word != "build" && word != "bundle" {
			continue
		}
		if i+1 == len(ws) {
			return true
		}
		switch ws[i+1] {
		case "for", "of", "from", "using", "with", "now", "please", "locally", "für", "von", "jetzt":
			return true
		}
	}
	return false
}

// verificationDecision is the shared shape for gate runs: execution without
// edits.
func verificationDecision(reason string) Decision {
	return Decision{Kind: KindImplement, Target: "quality gates", Reason: reason, Source: "message"}
}

// executeDecision separates verification gates, builds and other execution.
func (t turn) executeDecision(ws []string) Decision {
	if hasAny(ws, buildNouns) && buildTarget(t.raw) != "" {
		return Decision{Kind: KindBuild, Target: buildTarget(t.raw), Reason: "explicit-build", Source: "message"}
	}
	if hasAny(ws, gateNouns) {
		return verificationDecision("explicit-verification")
	}
	if hasAny(ws, buildNouns) || buildTarget(t.raw) != "" {
		return Decision{Kind: KindBuild, Target: buildTarget(t.raw), Reason: "explicit-build", Source: "message"}
	}
	return Decision{Kind: KindImplement, Target: "run", Reason: "explicit-execution", Source: "message"}
}

func (t turn) questionFor(ws []string) Decision {
	switch {
	case toolsRequest(ws):
		return Decision{Kind: KindTools, Target: toolsTarget(ws), Reason: "question-about-tools", Source: "message"}
	case hasAny(ws, planNouns) || planRequest(ws):
		return Decision{Kind: KindPlan, Reason: "question-about-plan", Source: "message"}
	case hasAny(ws, verbSet(groupInspect)):
		return Decision{Kind: KindInspect, Reason: "question-about-feasibility", Source: "message"}
	}
	return Decision{Kind: KindAnswer, Reason: "question", Source: "message"}
}

// verbSet returns the words that belong to one verb group.
func verbSet(group verbGroup) map[string]bool {
	items := make(map[string]bool)
	for word, candidate := range verbGroups {
		if candidate == group {
			items[word] = true
		}
	}
	return items
}

func (t turn) isQuestion(seg segment, ws []string) bool {
	if seg.asked {
		return true
	}
	if len(ws) == 0 {
		return false
	}
	if questionWords[ws[0]] {
		return true
	}
	for _, phrase := range askPhrases {
		if hasPhrase(ws, phrase) {
			return true
		}
	}
	return false
}

// upgradeCue turns a polite question form into a request only when the user
// asks for it now or addresses the agent directly.
func (t turn) upgradeCue(ws []string) bool {
	for _, phrase := range askPhrases {
		if hasPhrase(ws, phrase) {
			return false
		}
	}
	if hasAny(ws, imperativeCues) {
		return true
	}
	for i := 0; i+1 < len(ws); i++ {
		if modalWords[ws[i]] && secondPerson[ws[i+1]] {
			return true
		}
	}
	return false
}

func (t turn) hasImperativeCue() bool {
	return hasAny(words(t.text), imperativeCues)
}

func (t turn) desireStatement() bool {
	ws := words(t.text)
	for _, phrase := range []string{
		"i want", "i'd like", "i would like", "i need", "we need", "we want",
		"let's", "lets", "ich möchte", "ich will", "ich brauche", "wir brauchen", "wir wollen",
	} {
		if hasPhrase(ws, phrase) {
			return true
		}
	}
	return false
}

func isConditional(ws []string) bool {
	return len(ws) > 0 && conditionalWords[ws[0]]
}

func isAck(ws []string) bool {
	if len(ws) == 0 || len(ws) > 4 {
		return false
	}
	for _, w := range ws {
		if !ackWords[w] {
			return false
		}
	}
	return true
}

func stronger(candidate, current Decision) bool {
	return rank(candidate.Kind) > rank(current.Kind)
}

func rank(kind Kind) int {
	switch kind {
	case KindImplement:
		return 7
	case KindBuild:
		return 6
	case KindTools:
		return 5
	case KindPlan:
		return 4
	case KindInspect:
		return 3
	case KindClarify:
		return 2
	case KindAnswer:
		return 1
	}
	return 0
}

func stripPrefixes(ws []string) ([]string, bool) {
	stripped := false
	for range 3 {
		matched := false
		for _, prefix := range prefixPhrases {
			if startsWith(ws, prefix) {
				ws = ws[len(prefix):]
				matched = true
				stripped = true
				break
			}
		}
		if !matched {
			break
		}
	}
	return ws, stripped
}

func dropFillers(ws []string) []string {
	index := 0
	for index < len(ws) && fillerWords[ws[index]] {
		index++
	}
	return ws[index:]
}

func toolsRequest(ws []string) bool {
	if hasAny(ws, trackerNouns) && hasAny(ws, trackerVerbs) {
		return true
	}
	if hasAny(ws, stepNouns) && hasAny(ws, trackerVerbs) {
		return true
	}
	if hasAny(ws, boardNouns) && hasAny(ws, boardVerbs) {
		return true
	}
	return hasAny(ws, visualizeVerbs)
}

func toolsTarget(ws []string) string {
	switch {
	case hasAny(ws, trackerNouns), hasAny(ws, stepNouns):
		return "issues"
	case hasAny(ws, boardNouns):
		return "board"
	case hasAny(ws, visualizeNouns), hasAny(ws, visualizeVerbs):
		return "visualize"
	}
	return "tool"
}

func planRequest(ws []string) bool {
	if len(ws) == 0 {
		return false
	}
	switch ws[0] {
	case "plan", "plans", "outline", "sketch", "roadmap", "propose", "draft":
		return true
	}
	return planPrefixVerbs[ws[0]] && hasAny(ws[1:], planNouns)
}

func buildTarget(raw string) string {
	ws := words(raw)
	flutter := hasWordIn(ws, "flutter") || hasWordIn(ws, "dart")
	switch {
	case hasPhrase(ws, "go build"):
		return "go build"
	case hasPhrase(ws, "npm run build"):
		return "npm run build"
	case hasPhrase(ws, "bun run build"):
		return "bun run build"
	case flutter && hasWordIn(ws, "web"):
		return "flutter web"
	case flutter && hasWordIn(ws, "android"):
		return "flutter android"
	case flutter && hasWordIn(ws, "ios"):
		return "flutter ios"
	case flutter:
		return "flutter"
	case hasWordIn(ws, "apk"):
		return "android apk"
	case hasWordIn(ws, "web"):
		return "web"
	case hasWordIn(ws, "android"):
		return "android"
	case hasWordIn(ws, "ios"):
		return "ios"
	case hasWordIn(ws, "windows"):
		return "windows"
	case hasWordIn(ws, "linux"):
		return "linux"
	case hasWordIn(ws, "macos"):
		return "macos"
	case hasWordIn(ws, "desktop"):
		return "desktop"
	}
	return ""
}

func explainsHow(ws []string) bool {
	for _, phrase := range howToPhrases {
		if index := phraseIndex(ws, phrase); index >= 0 && index <= 3 {
			return true
		}
	}
	return false
}

func contentVerbIn(ws []string) bool {
	return hasAny(ws, contentVerbs)
}

func (t turn) vetoCue() string {
	ws := words(t.text)
	for _, phrase := range vetoPhrases {
		if hasPhrase(ws, phrase) {
			return phrase
		}
	}
	return ""
}

func scopeExclusions(raw string) []string {
	ws := words(raw)
	var out []string
	for _, phrase := range exclusionPhrases {
		if hasPhrase(ws, phrase) && !contains(out, phrase) {
			out = append(out, phrase)
		}
	}
	return out
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

// pastedCommand reports a message that is mostly a copied command or log. A
// quoted command counts only together with an explanation cue.
func (t turn) pastedCommand() bool {
	if t.fenced {
		return true
	}
	commands := 0
	for _, line := range strings.Split(t.raw, "\n") {
		if commandLike(line) {
			commands++
		}
	}
	if commands >= 2 {
		return true
	}
	ws := words(t.text)
	if commands == 1 && hasAny(ws, explainCues) {
		return true
	}
	if hasAny(ws, explainCues) {
		for _, quoted := range t.quoted {
			if commandLike(quoted) {
				return true
			}
		}
	}
	return false
}

func commandLike(line string) bool {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return false
	}
	for _, prompt := range []string{"$ ", "> ", "PS> ", "% ", "# "} {
		if strings.HasPrefix(trimmed, prompt) {
			return true
		}
	}
	ws := words(trimmed)
	if len(ws) < 2 {
		return false
	}
	return commandWords[ws[0]]
}

func (t turn) entityTarget() string {
	lower := strings.ToLower(t.raw)
	if strings.Contains(lower, "@issue:") || strings.Contains(lower, "@card:") || strings.Contains(lower, "@task:") {
		return "issue"
	}
	if hasIssueID(lower) {
		return "issue"
	}
	return ""
}

func hasIssueID(s string) bool {
	for i := 0; i+2 < len(s); i++ {
		if s[i] != 'f' && s[i] != 'e' {
			continue
		}
		if s[i+1] != '-' {
			continue
		}
		if i > 0 && isWordByte(s[i-1]) {
			continue
		}
		j := i + 2
		for j < len(s) && isHex(s[j]) {
			j++
		}
		if j-(i+2) >= 6 {
			return true
		}
	}
	return false
}

func isHex(b byte) bool {
	return b >= '0' && b <= '9' || b >= 'a' && b <= 'f'
}
