package chatintent

import (
	"regexp"
	"strings"
)

// Operations a host mutation may propose through Fabrik discovery. The host
// validates the operation again against the live turn and the concrete target;
// this file only answers whether the current user message supports it.
const (
	OperationGitInspect = "git_inspect"
	OperationGitCommit  = "git_commit"
	OperationGitFetch   = "git_fetch"
	OperationGitPull    = "git_pull"
	OperationGitPush    = "git_push"
	OperationLocalBuild = "local_build"
	OperationImplement  = "implement"
)

// AllowsProposal reports whether the current user message supports the proposed
// host operation.
//
// evidence must be quoted from the actual current message: quoted examples,
// pasted logs and role-labelled transcripts are never accepted as evidence.
// The check reads the whole message, not only the quoted excerpt: the clauses the
// quote touches decide the conflicts, so a narrow quote cannot hide a plan lead,
// a read-only lead, a negation, a terminal question, a Git/build boundary or a
// ticket request. It never requires a recognised verb for ordinary
// implementation work — the selected agent resolves that intent.
func AllowsProposal(message, operation, evidence string) bool {
	op := strings.ToLower(strings.TrimSpace(operation))
	switch op {
	case OperationGitInspect, OperationGitCommit, OperationGitFetch,
		OperationGitPull, OperationGitPush, OperationLocalBuild, OperationImplement:
	default:
		return false
	}
	t := newTurn(message)
	ev := proposalEvidence(evidence)
	if ev == "" || t.text == "" {
		return false
	}
	// /ask is a hard veto. A role-labelled transcript, a fence or a pasted
	// command list is reference data, not a request from this user.
	if askCommandRe.MatchString(message) || roleLineRe.MatchString(message) || t.fenced || t.pastedCommand() {
		return false
	}
	if t.vetoCue() != "" || isAck(words(t.text)) {
		return false
	}
	if !proposalEvidenceInText(t.text, ev) {
		return false
	}
	// The quoted words name the operation; the clauses they cover carry the
	// conflicts around them.
	win := proposalWindow(t.text, ev)
	if win == "" {
		win = strings.ToLower(ev)
	}
	switch op {
	case OperationGitInspect:
		return proposalInspectAllowed(t, win, ev)
	case OperationGitCommit:
		return proposalCommitAllowed(t, win, ev)
	case OperationGitFetch:
		return proposalFetchAllowed(t, win, ev)
	case OperationGitPull:
		return proposalPullAllowed(t, win, ev)
	case OperationGitPush:
		return proposalPushAllowed(t, win, ev)
	case OperationLocalBuild:
		return proposalBuildAllowed(t, win, ev)
	case OperationImplement:
		return proposalImplementAllowed(t, win, ev)
	}
	return false
}

//nolint:gochecknoglobals // read-only conflict table, intentionally package-level.
var (
	proposalSpaceRe = regexp.MustCompile(`\s+`)
	roleLineRe      = regexp.MustCompile(`(?im)^\s*(?:user|human|assistant|system|prompt|you|ai|me|ich|du)\s*:`)
	askCommandRe    = regexp.MustCompile(`(?i)^\s*/ask\b`)

	// proposalClauseRe splits the message on sentence punctuation and
	// coordinating conjunctions so a negation stays local to its clause.
	proposalClauseRe = regexp.MustCompile(`(?i)[.!?;,\n]+|\s+(?:and|but|however|then|also|plus|aber|und|dann)\s+`)

	denyRe = regexp.MustCompile(`(?i)\b(?:not|never|no|don['’]t|do not|does not|did not|should not|shouldn['’]t|won['’]t|without|avoid|skip|stop|cannot|can['’]t|nicht|kein(?:e|en|er)?|ohne|unterlasse|vermeide)\b`)

	askPhraseRe = regexp.MustCompile(`(?i)\b(?:would it be possible|is it possible|is that possible|would that be possible|is this possible|is it feasible|is that feasible|would that be feasible|would that work|would it work|is it supported|is that supported|is there a way|wäre das möglich|wäre es möglich|ist das möglich|ist es möglich|geht das|ist das unterstützt|kann man das)\b`)
	//nolint:misspell // German verb "committe" in regex pattern.
	howToRe = regexp.MustCompile(`(?i)\b(?:how (?:to|do i|does|would i|can i|should i|would you|do you)|wie (?:funktioniert|kann man|mache ich|committe ich|baue ich|commiten|bauen))\b`)

	commitRe            = regexp.MustCompile(`(?i)\b(?:commit|commits|committed|committing|committ(?:e|en|est|et)|einchecken|einchecke|festschreiben)\b`)
	commitMessageTailRe = regexp.MustCompile(`(?i)^(?:-|\s)*(?:message|msg|nachricht)\b`)
	buildRe             = regexp.MustCompile(`(?i)\b(?:build|builds|rebuild|compile|compiles|bundle|package|baue|bauen|kompiliere|kompilieren|erzeuge|erzeugen)\b`)
	buildArtifactRe     = regexp.MustCompile(`(?i)\b(?:build|bundle)\s+(?:scripts?|config(?:uration)?s?|pipelines?|systems?|tooling|tools?|files?|setup|docs?|documentation|targets?)\b`)
	buildRunRe          = regexp.MustCompile(`(?i)\b(?:run|runs|running|execute|executes|start|starts|perform|do|starte|führe|ausführen|ausführe)\b`)
	inspectRe           = regexp.MustCompile(`(?i)\b(?:status|diff|diffs|staged|unstaged|changes?|changed|modified|untracked|show|display|inspect|review|summari[sz]e|list|zeige|änderungen|geändert|snapshot)\b`)
	fetchRe             = regexp.MustCompile(`(?i)\b(?:fetch|fetches|fetched|fetching|fetchen|abrufen)\b`)
	pullRe              = regexp.MustCompile(`(?i)\b(?:pull|pulls|pulled|pulling|pulle|pullen|herunterziehen)\b`)
	pushRe              = regexp.MustCompile(`(?i)\b(?:push|pushes|pushed|pushing|pushe|pushen|hochladen)\b`)

	gitOperationRe = regexp.MustCompile(`(?i)\b(?:git|commit|commits|push|pull|fetch|merge|rebase|tag|release|branch|checkout|stash|stage|diff|status)\b`)
	broadenRe      = regexp.MustCompile(`(?i)\b(?:deploy|deployment|publish|publizieren|veröffentlichen|deployen|hochladen|ship)\b`)
	// codeWorkRe names the code a change touches. It is only a supporting
	// signal: an unfamiliar verb ("swap", "rework", "tausche") still authorizes
	// implementation when the clause names real code, so no verb allowlist is
	// required. German nouns stay beside their English counterparts.
	codeWorkRe     = regexp.MustCompile(`(?i)\b(?:code|source|functions?|funktionen?|methods?|class(?:es)?|klassen?|files?|dateien?|components?|komponenten?|renderers?|modules?|modul(?:e|en)?|tests?|implementations?|apis?|endpoints?|endpunkte?|schemas?|queries|query|abfragen?|fix|refactor|feature|bug|fehler|interface|schnittstellen?|ui|frontend|backend|services?|dienste?|handlers?|middleware|logic|logik|sql|scripts?|config(?:uration)?s?|konfigurationen?|manifests?|buttons?|widgets?|tools?|cache|parser|router|serializer|speicher|einstellungen?|seiten?)\b`)
	readOnlyLeadRe = regexp.MustCompile(`(?i)^(?:show|display|list|status|diff|read|explain|describe|summari[sz]e|review|report|recap|check|inspect|zeige|zeig|liste|lies|erkläre|erklär|beschreibe|beschreib|fasse|zusammen|prüfe|checke|schaue)$`)
)

// proposalWindow is the span of the message the evidence covers, widened to
// whole clauses on both sides, so a conflict next to the quote stays visible.
// It is lowercased and space-collapsed like turn.text.
func proposalWindow(text, ev string) string {
	hay := strings.ToLower(proposalEvidence(text))
	needle := strings.ToLower(proposalEvidence(ev))
	if needle == "" {
		return ""
	}
	start := strings.Index(hay, needle)
	if start < 0 {
		return ""
	}
	first := proposalClauseStart(hay, start)
	last := start + len(needle) - 1
	for _, loc := range proposalClauseRe.FindAllStringIndex(hay, -1) {
		if loc[0] >= last {
			return strings.TrimSpace(hay[first:loc[0]])
		}
	}
	return strings.TrimSpace(hay[first:])
}

// proposalEvidence normalizes the quoted evidence the same way as turn.text.
func proposalEvidence(evidence string) string {
	return strings.TrimSpace(proposalSpaceRe.ReplaceAllString(evidence, " "))
}

func proposalEvidenceInText(text, evidence string) bool {
	hay := strings.ToLower(proposalSpaceRe.ReplaceAllString(strings.TrimSpace(text), " "))
	needle := strings.ToLower(evidence)
	return needle != "" && strings.Contains(hay, needle)
}

// firstIndex returns the position of the first word matching re, or -1.
func firstIndex(ws []string, re *regexp.Regexp) int {
	for i, w := range ws {
		if re.MatchString(w) {
			return i
		}
	}
	return -1
}

func proposalInspectAllowed(t turn, _ string, ev string) bool {
	if !inspectRe.MatchString(ev) && !commitRe.MatchString(ev) && !buildRe.MatchString(ev) &&
		!fetchRe.MatchString(ev) && !pullRe.MatchString(ev) && !pushRe.MatchString(ev) {
		return false
	}
	// Inspection is read-only: a question about the working tree may still use
	// it. The hard vetoes (/ask, acknowledgement, a broad "don't run anything")
	// were already applied by AllowsProposal.
	return t.vetoCue() == ""
}

func proposalCommitAllowed(t turn, win, ev string) bool {
	if !commitRe.MatchString(ev) || commitAsMessageOnly(win) {
		return false
	}
	if negatedBefore(win, commitRe) {
		return false
	}
	return baseProposalAllowed(t, win, ev)
}

func proposalFetchAllowed(t turn, win, ev string) bool {
	if !fetchRe.MatchString(ev) || negatedBefore(win, fetchRe) {
		return false
	}
	return baseProposalAllowed(t, win, ev)
}

func proposalPullAllowed(t turn, win, ev string) bool {
	if !pullRe.MatchString(ev) || negatedBefore(win, pullRe) {
		return false
	}
	return baseProposalAllowed(t, win, ev)
}

func proposalPushAllowed(t turn, win, ev string) bool {
	if !pushRe.MatchString(ev) || negatedBefore(win, pushRe) {
		return false
	}
	return baseProposalAllowed(t, win, ev)
}

func proposalBuildAllowed(t turn, win, ev string) bool {
	if !buildRe.MatchString(ev) || negatedBefore(win, buildRe) {
		return false
	}
	// "Create a build script" asks for code, not a local build. Only a request
	// to run the build may use the fixed local-build operation.
	if buildArtifactRe.MatchString(win) && !buildRunRe.MatchString(win) {
		return false
	}
	return baseProposalAllowed(t, win, ev)
}

func proposalImplementAllowed(t turn, win, ev string) bool {
	if !baseProposalAllowed(t, win, ev) {
		return false
	}
	ww := words(win)
	if len(ww) == 0 {
		return false
	}
	// A ticket, board or diagram request is a different operation.
	if toolsRequest(ww) && !contentVerbIn(ww) {
		return false
	}
	edit := imperativeEditIndex(ww)
	work := codeWorkRe.MatchString(win) || hasAny(ww, implementationObjects)
	// A read-only lead ("explain", "show", "check", "zeige") answers a question.
	// It becomes an implementation request only with a real edit in the clause.
	if (readOnlyLeadRe.MatchString(ww[0]) || verbGroups[ww[0]] == groupInspect) && edit < 0 {
		return false
	}
	if verbGroups[ww[0]] == groupPlan {
		return false
	}
	// Operation boundary: a Git, deploy or publish request is not source work,
	// even when the same clause also names the changed file. A leading edit
	// keeps the clause ("Fix the bug, then commit it").
	if i := firstIndex(ww, gitOperationRe); i >= 0 && (edit < 0 || i < edit) {
		return false
	}
	if i := firstIndex(ww, broadenRe); i >= 0 && (edit < 0 || i < edit) {
		return false
	}
	// A pure local build ("build the project locally") is local_build, not
	// implementation work.
	if i := firstIndex(ww, buildRe); i >= 0 && i == edit && !work {
		return false
	}
	if edit < 0 && !work {
		return false
	}
	return !negatedEdit(win)
}

// imperativeEditIndex returns the position of the first change or build verb
// that is an instruction, or -1. An edit word inside a purpose phrase ("the
// files to change") is not an instruction.
func imperativeEditIndex(ws []string) int {
	for i, w := range ws {
		group := verbGroups[w]
		if group != groupEdit && group != groupBuild {
			continue
		}
		if i == 0 || !purposeWordBefore(ws[i-1]) {
			return i
		}
	}
	return -1
}

func purposeWordBefore(word string) bool {
	switch word {
	case "to", "will", "should", "would", "can", "could", "must", "that", "which",
		"zu", "zum", "zur", "die", "der", "das", "den":
		return true
	}
	return false
}

// decisiveIndex is the first word that names the change itself: an edit or
// build verb, or a concrete work object when the request uses an unfamiliar
// verb ("swap the cache implementation").
func decisiveIndex(ws []string) int {
	for i, w := range ws {
		switch verbGroups[w] {
		case groupEdit, groupBuild:
			return i
		case groupNone, groupExecute, groupInspect, groupPlan, groupTools:
		}
		if codeWorkRe.MatchString(w) {
			return i
		}
	}
	return -1
}

// negatedEdit reports a negation in front of the change in the clause that
// carries it. "Fix the cache without changing the public API" keeps the fix;
// "Don't fix the code" does not.
func negatedEdit(win string) bool {
	for _, clause := range proposalClauseRe.Split(win, -1) {
		ws := words(clause)
		idx := decisiveIndex(ws)
		if idx < 0 {
			continue
		}
		return idx > 0 && denyRe.MatchString(strings.Join(ws[:idx], " "))
	}
	return false
}

// baseProposalAllowed applies the conflicts shared by the mutation proposals:
// questions without a direct imperative, feasibility/how-to wording, plans,
// conditional clauses, acknowledgements, filler-only evidence and a message
// that ends on an unresolved question.
func baseProposalAllowed(t turn, win, ev string) bool {
	ws := words(ev)
	if len(ws) == 0 || allFillers(ws) {
		return false
	}
	ww := words(win)
	if askPhraseRe.MatchString(t.text) || howToRe.MatchString(t.text) ||
		explainsHow(ws) || explainsHow(ww) {
		return false
	}
	if isConditional(ws) || planRequest(ws) || planRequest(ww) {
		return false
	}
	// A question only becomes a request through a direct imperative or
	// second-person modal ("Can you commit it now?"). "Is commit safe?" stays
	// a question even when the quoted evidence is just "commit".
	messageWords := words(t.text)
	if proposalQuestion(messageWords) && !t.upgradeCue(messageWords) &&
		!t.upgradeCue(ws) && !t.upgradeCue(ww) {
		return false
	}
	if proposalQuestion(ws) && !t.upgradeCue(ws) && !t.upgradeCue(ww) {
		return false
	}
	if proposalQuestion(ww) && !t.upgradeCue(ww) {
		return false
	}
	// A message that ends on an unresolved question proposes nothing yet.
	return !t.terminalQuestion()
}

// terminalQuestion reports a message that ends on an unresolved question, such
// as "…would that work?" or "…can we commit?". A direct request upgrades the
// question ("Can you commit it now?") and is not terminal.
func (t turn) terminalQuestion() bool {
	segs := t.segments()
	if len(segs) == 0 {
		return false
	}
	last := segs[len(segs)-1]
	if !last.asked {
		return false
	}
	ws := words(last.text)
	if isAck(ws) || t.upgradeCue(ws) {
		return false
	}
	return true
}

func proposalQuestion(ws []string) bool {
	return len(ws) > 0 && questionWords[ws[0]]
}

func allFillers(ws []string) bool {
	for _, w := range ws {
		if !fillerWords[w] {
			return false
		}
	}
	return true
}

// commitAsMessageOnly reports evidence that only asks for a commit message
// ("suggest a commit message") rather than a commit.
func commitAsMessageOnly(ev string) bool {
	locs := commitRe.FindAllStringIndex(ev, -1)
	if len(locs) == 0 {
		return false
	}
	for _, loc := range locs {
		if !commitMessageTailRe.MatchString(strings.TrimSpace(ev[loc[1]:])) {
			return false
		}
	}
	return true
}

// negatedBefore reports an unnegated action word: a negation in the same clause
// before the word vetoes it. "Commit but don't push" keeps the commit.
func negatedBefore(text string, re *regexp.Regexp) bool {
	for _, loc := range re.FindAllStringIndex(text, -1) {
		if denyRe.MatchString(text[proposalClauseStart(text, loc[0]):loc[0]]) {
			return true
		}
	}
	return false
}

func proposalClauseStart(text string, idx int) int {
	start := 0
	for _, loc := range proposalClauseRe.FindAllStringIndex(text, -1) {
		if loc[1] > idx {
			break
		}
		start = loc[1]
	}
	return start
}
