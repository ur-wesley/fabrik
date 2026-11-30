# Produkt- & Architektur-Spezifikation: Graph-basiertes AI Agentic Workflow & Ideation Tool (Fabrik Canvas)

> **Status:** Standard-Spezifikation für die komplette Überarbeitung des Canvas-Features
> **Scope:** `cli/`, `gui/`, `DESIGN.md`, `solidjs-ui`

---

## 1. Vision & Kernkonzept ("Software Loop Factory")

### 1.1 Das Problem
Bei komplexen Software- und Architektur-Entscheidungen verliert man sich in linearen KI-Chats schnell in Tangenten und Nebenschauplätzen. Gleichzeitig führt das unkontrollierte, parallele Ausführen von Code-Änderungen durch mehrere KI-Agenten oft zu Merge-Konflikten, „Thrashing“ an denselben Dateien und hohem Token-Verbrauch. Zudem entstehen mitten im Flow oft spontane Geistesblitze, die man sofort festhalten möchte, ohne den aktuellen Fokus zu verlieren.

### 1.2 Die Lösung
Eine native Wails v3 + SolidJS Desktop-Anwendung auf Basis des bestehenden Fabrik-Stacks (`gui` + `cli`), die als visuelle Agenten-Orchestrierungs- und Ideation-Maschine dient:

- **Reibungsloser Drop-Bereich (Brain-Dump / Scratchpad):** Ein jederzeit erreichbares Ablagefach für rohe, unsortierte Gedanken, Snippets, Links oder Sprachnotizen. Diese können später per Drag-and-Drop auf den Canvas gezogen oder von einem KI-Agenten automatisch geclustert und bestehenden Branches zugeordnet werden.
- **Parallele Exploration (Tangenten abspalten):** Du kannst jederzeit aus einer laufenden Unterhaltung heraus neue Agenten-Sessions als eigene Nodes abspalten, parallel diskutieren lassen und deren komprimiertes Ergebnis (Outcome) wieder in den Hauptstrang zurückführen (Roll-up) und bei Bedarf dauerhaft in `~/.fabrik/memory.db` sichern.
- **Sequenzielle Implementierungs-Queue:** Während Discuss- und Thread-Nodes beliebig parallel laufen können, werden Build- und Task-Nodes in einer kontrollierten Execution Queue nacheinander abgearbeitet. So bauen Agenten sauber auf den Ergebnissen des vorherigen Schrittes auf, ohne sich gegenseitig im Repository zu überschreiben.
- **Nahtloser Loop (Task → Root-Node):** Jedes Fabrik-native Issue aus `.fabrik/issues.db` (Tasks-Liste oder `fabrik issue ready`) lässt sich mit einem Klick als neuer Root-Node auf den Graph-Canvas legen, um es tiefer zu explorieren.
- **Multi-Provider & SDK-nativ:** Volle Unterstützung für das Cursor SDK, OpenCode SDK, Pi, TanStack AI sowie weitere erweiterbare CLI/LLM-Provider über `cli/internal/canvasacp`.

---

## 2. UI-Navigation & Hauptansichten (6-Tab-Architektur + Globaler Drop-Drawer)

Die App verfügt über eine schlanke Top-Navigation (`.chrome-toolbar` Segmented Nav in `HeaderBar`) mit sechs spezialisierten Ansichten sowie einem globalen Drop-Drawer (Scratchpad), der über alle Views hinweg aufrufbar ist. Alle Icons nutzen `@iconify/tailwind4` (`prefix: "i"`) + `@iconify-json/mdi` als CSS-Klassen (`i-mdi-*`, dekorativ mit `aria-hidden="true"`, Icon-Buttons mit `aria-label`):

| Tab / Ansicht | MDI Icon-Klasse | Hauptfunktion & Workflow |
| --- | --- | --- |
| **1. Next** | `i-mdi-star-four-points` / `i-mdi-inbox-arrow-down` | **Triage & Fokus-Inbox:** Zeigt die aktuell wichtigsten nächsten Schritte, offene Entscheidungen aus Discuss-Nodes, fertige Outcomes, die auf einen Roll-up warten, bereite Fabrik-Issues (`fabrik issue ready`) sowie unsortierte Items aus dem Drop-Bereich zur Triage. |
| **2. Tasks** | `i-mdi-checkbox-marked-outline` | **Fabrik-native Task-Backlog & Queue-Management:** Tabellarische/Kanban-Übersicht aller Fabrik-Issues (`.fabrik/issues.db`, inkl. aus Task Cards materialisierter Tickets). Hier lassen sich Issues priorisieren, claimen (`fabrik issue claim`), in die Build-Queue einreihen oder per Klick als neuer Root-Node in den Graph laden. |
| **3. Chats** | `i-mdi-forum-outline` | **Session- & Thread-Browser:** Eine klassische, schnelle Listenansicht aller laufenden und abgeschlossenen Agenten-Gespräche (Threads und Discuss-Sessions) für fokussiertes Schreiben ohne Canvas-Ablenkung – inklusive Direkt-Link zum jeweiligen Node im Graphen. |
| **4. Graph** | `i-mdi-graph-outline` | **Der visuelle Haupt-Canvas:** Unendliche Arbeitsfläche zum Abspalten von Agenten, Erstellen von Tangenten, Zusammenführen von Outcomes und Steuern der gesamten Feature-Architektur – inklusive andockbarer Drop-Sidebar für Drag-and-Drop-Sortierung. |
| **5. Tracker** | `i-mdi-pulse` / `i-mdi-console-line` | **Live Execution & Queue Monitor:** Echtzeit-Überwachung der aktiven Hintergrund-Agenten. Zeigt an, welche Discuss-Sessions gerade parallel laufen, welcher Build-Node aktuell in der sequenziellen Queue ausgeführt wird, inklusive Live-Logs, Diffs und Token-Verbrauch (`tnum`). |
| **6. Improve** | `i-mdi-auto-fix` / `i-mdi-refresh-auto` | **Async Improve (Kontinuierlicher Verbesserungs-Loop):** Asynchrone Hintergrund-Agenten analysieren abgeschlossene Build-Ergebnisse, Git-Diffs oder die Codebasis (`.fabrik/graph.db`) auf Tech-Debt, Edge-Cases, fehlende Tests oder Refactoring-Potenzial und schlagen automatisch neue Root-Nodes oder Fabrik-Issues vor. |
| **Global: Drop** | `i-mdi-tray-arrow-down` | **Unsorted Thought Drop-Zone (`⌘D` / `Ctrl+D`):** Ein einklappbares Side-Panel (`@corvu/drawer` bzw. Side-Drawer) zum blitzschnellen Abwerfen von Texten, Code-Snippets, Dateien oder Ideen, ohne sofort eine Struktur oder einen Node-Typ festlegen zu müssen. |

---

## 3. Desktop-Only UI & UX Architektur (Layouts & Core Components)

Da die Anwendung speziell als native Desktop-App entwickelt wird, verzichtet das Design bewusst auf mobile Kompromisse (keine verschachtelten Hamburger-Menüs oder einspaltigen Ansichten). Stattdessen nutzt das Interface große Bildschirmflächen, Multi-Pane-Layouts, hohe Informationsdichte, flache Hierarchien (maximal 1 visuelle Containment-Ebene, keine „Card-in-Card“-Verschachtelung) und tastaturgesteuerte Workflows.

Die visuelle Sprache folgt dem Fabrik Cupertino Liquid-Glass-Theme (`DESIGN.md` & `gui/frontend/src/index.css`):
- **Farbmodus:** Light & Dark Mode folgen automatisch `prefers-color-scheme` über OKLCH-Semantik-Tokens (`bg-base`, `bg-panel`, `bg-raised`, `bg-card`, `bg-field`, `bg-pop`, `text-fg`, `text-muted`, `border-line`, `border-card-line`). Kein In-App-Theme-Toggle.
- **Akzent & Semantik:** Interaktiver Primär-Akzent ist OKLCH-Blau (`bg-accent`, `text-on-accent`, `text-accent-text`, `bg-accent-bg`); Sekundär-Violett (`bg-purple`, `bg-purple-bg`) dient ausschließlich als Kind-/Badge-Farbe; Status-Feedback nutzt `success`, `warning`, `danger`.
- **Elevation-Disziplin:** Frosted Glass (`.chrome-header`, `.chrome-toolbar`, `.chrome-card`) ist **nur** für schwebendes Chrome (Topbar, Segmented Nav, Toolbars, Dialoge, Command Palette) reserviert. Scrollbare Listen, Tabellen, Chat-Verläufe und Canvas-Cards bleiben **flach und synthetisch** (`bg-card`, `border-card-line`, ohne `backdrop-filter`).
- **Typografie & Radien:** Ausschließlich self-hosted `@fontsource/*`-Schriften (`IBM Plex Sans Condensed` als UI-Body `text-xs`/`text-sm`/`text-base`, `IBM Plex Serif` `font-display` für Wordmark/`SectionLabel`/`DialogTitle`, `JetBrains Mono Variable` `font-mono` für IDs/Pfade/Symbole/`kbd`/`pre` + `@utility tnum` für Zahlen/Tokens). Radien strikt nach Token-Skala (`rounded-md`, `rounded-lg`, `rounded-2xl`, `rounded-full`).

### 3.1 Globales Window- & Frame-Layout (Wails v3 Frameless Window)

```text
+---------------------------------------------------------------------------------------------------+
| Fabrik  [Next] [Tasks] [Chats] [Graph] [Tracker] [Improve]  ~~~~ wails-drag ~~~~  [📥4] [_ □ ×]   |  <- .chrome-header (44px / h-11)
+---------------------------------------------------------------------------------------------------+
| [+]  Repo: my-saas-app (main*)  |  Canvas: Auth-Refactor                                          |  <- .chrome-toolbar ProjectTabs (36px / h-9)
+---------------------------------------------------------------------------------------------------+
| +-----------------+                                                                               |
| | DROP SCRATCHPAD |                                                                               |
| | (Collapsible)   |                                                                               |
| | • Auth edgecase |                        AKTIVER VIEW-BEREICH (Multi-Pane)                      |  <- flex-1 (calc(100vh - 104px))
| | • Redis cache?  |                                                                               |
| | • UI shortcut   |                                                                               |
| | [AI Auto-Sort]  |                                                                               |
| +-----------------+                                                                               |
+---------------------------------------------------------------------------------------------------+
| ● live | ▶ Build #2 (Cursor SDK) [42s] | Parallel: 3 Discuss | Tokens: 14.2k | 18 issues | [⌘K]  |  <- .chrome-toolbar FooterBar (24px / h-6)
+---------------------------------------------------------------------------------------------------+
```

- **Custom Native Titlebar (`.chrome-header`, `44px` / `h-11`):**
  - Links: **Fabrik** Wordmark (`font-display`) + die 6-Tab-Segmented-Pill-Navigation (`.chrome-toolbar`, gesteuert über `@tanstack/solid-router` / `AppContext` mit URL-/Deep-Link-Search-Params für aktive Nodes/Filter) mit Live-Badges.
  - Mitte: `wails-drag wails-nc-caption` Drag-Bereich für das rahmenlose Wails-v3-Fenster.
  - Rechts: Drop-Drawer-Toggle (`i-mdi-tray-arrow-down` mit Counter), Quick-Capture-Shortcut (`⌘D` / `Ctrl+D`), Neuer Root-Node (`⌘N` / `Ctrl+N`), Provider-Status-Indikator sowie native `WindowChrome`-Controls (`wails-nc-minimize`, `wails-nc-maximize`, `wails-nc-close` für Windows Snap Layouts bzw. macOS Traffic Lights).
- **Project-Tab-Strip (`.chrome-toolbar`, `36px` / `h-9`, `border-b border-line`):**
  - Zeigt geöffnete Git-Repositories (`RepoProjectTabs`) bzw. Canvas-Projekte (`CanvasProjectTabs`) und den Projekt-Switcher (`Ctrl+P` / `⌘P`).
- **Collapsible Left Drop-Drawer (`280px` Breite, optional fixierbar):**
  - Kann in jeder Ansicht (besonders effektiv neben dem Graph-Canvas) aufgeklappt werden.
  - Oben ein schnelles Eingabefeld (`bg-field border-field-line`, ohne `shadow-xs`: „Gedanken abwerfen… Enter zum Speichern“), darunter die flache Liste aller unsortierten Drop-Items.
  - Unterstützt natives OS-Drag-and-Drop (Texte, Bilder, Dateien aus dem Finder/Explorer direkt hineinziehen).
- **Haupt-Arbeitsfläche (`flex-1 flex overflow-hidden` in `h-screen` App-Shell):**
  - Nutzt vollflächige, resizable Split-Panes (`ResizableSplitPane`), um Kontext und Detailansicht gleichzeitig sichtbar zu halten.
- **Persistente Telemetry- & Queue-Statusbar (`FooterBar` `.chrome-toolbar`, `24px` / `h-6`, `border-t border-line`):**
  - Immer sichtbare Fußzeile: Zeigt Live-Status-Dot (`bg-success`/`bg-muted`), den aktuell laufenden Build-Queue-Worker (mit Fortschritt und Abbrechen-Button), die Anzahl paralleler Discuss-Sessions, kumulierte Token-Metriken (`tnum`), den aktiven Repo-Pfad (`font-mono`) inkl. Fabrik-Issue-Count sowie den Trigger für die Command Palette (`⌘K` / `Ctrl+K`).

### 3.2 Spezifische Desktop-Layouts der 6 Ansichten

- **Graph View (`/graph?nodeId=...` – Spatial Multi-Pane Canvas):**
  - *Left (Optional, 280px):* Drop-Scratchpad-Sidebar – unsortierte Gedanken lassen sich direkt per Drag-and-Drop auf den Canvas ziehen (wird automatisch zu einer `Note Card` oder `Root Card`) oder direkt auf einen bestehenden Thread-Node fallen lassen, um ihn dort als Kontext einzuspeisen.
  - *Center (Flex Canvas):* Unendlicher Pan/Zoom-Canvas auf `bg-base` mit Minimap unten rechts und schwebender Floating-Toolbar (`.chrome-toolbar`: Auto-Layout, Filter nach Card-Typ, Pfad-Isolations-Fokus).
  - *Right Inspector Drawer (`420px–600px`, resizable):* Öffnet sich bei Klick auf einen Node (via Search-Param/Deep-Link `nodeId`), ohne den Graphen zu verdecken. Zeigt den vollständigen Chat-Verlauf des Threads, das Discuss-Outcome oder die Akzeptanzkriterien (`acceptance`) und das verknüpfte Fabrik-Issue einer Task Card.
- **Next View (`/next` – 2-Spalten Triage-Layout):**
  - *Links (45%):* Priorisierte, flache Liste aller wartenden Entscheidungen („Discuss #4 hat ein Outcome bereit zum Roll-up“, „Build #1 bereit für Verify“, bereite Fabrik-Issues aus `fabrik issue ready`, „5 unsortierte Drop-Gedanken bereit zur KI-Sortierung“).
  - *Rechts (55%):* Sofortige Live-Vorschau des Outcomes bzw. der KI-Sortiervorschläge inkl. Diff- oder Graph-Ausschnitt und Ein-Klick-Aktionen (`Roll up & Continue`, `In Graph einsortieren`, `Als Root-Node öffnen`, `Verwerfen` mit `0ms` Feedback + `toast()`-Undo).
- **Tasks View (`/tasks` – Master-Detail & Kanban-Switch):**
  - Umschaltbar zwischen dichter Daten-Tabelle (`@tanstack/solid-table` mit Keyboard-Navigation `J`/`K`) und tonalem Status-Board (`bg-panel/40` Lanes ohne Glas-Verschachtelung: `Backlog / Open`, `In Build-Queue`, `In Progress / Claimed`, `Verified / Closed` – direkt gespeist aus `.fabrik/issues.db`).
  - Jedes Fabrik-Issue besitzt eine direkte Action-Leiste: `Claim`, `In Build-Queue einreihen` oder `In Graph als Root-Node abspalten`.
- **Chats View (`/chats?sessionId=...` – 3-Spalten Desktop-Messenger):**
  - *Links (260px):* Gruppierte Liste aller Threads und aktiven Discuss-Tangenten (mit Status-Punkt: `Thinking`, `Waiting for Input`, `Done` über semantische Token-Dots, nie nur farbcodiert).
  - *Mitte (Flex):* Fokus-Chat-Editor (`.composer-surface`, `.canvas-chat-prose`) mit Markdown- & Code-Highlighting.
  - *Rechts (300px):* Graph-Mini-Kontext (zeigt Eltern-Node, aktive Constraints, verknüpftes Fabrik-Issue und angehängte Repo-Context-Dateien aus `.fabrik/graph.db`).
- **Tracker View (`/tracker` – 3-Spalten Execution Control Center):**
  - *Links (300px):* Die Sequenzielle Build-Queue (Drag-and-Drop-Reihenfolge, laufender Job oben, wartende Jobs darunter) + Liste paralleler Discuss-Worker.
  - *Mitte (Flex):* Live-Terminal- & Agent-Action-Stream (zeigt Echtzeit-Tool-Calls von Cursor/OpenCode wie `read_file`, `edit_file`, `run_tests`).
  - *Rechts (380px):* Live-Git-Diff-Viewer für die Änderungen des aktuell laufenden oder ausgewählten Build-Schritts.
- **Improve View (`/improve` – Split-Review-Layout):**
  - *Links (40%):* Asynchron gefundene Verbesserungs-Karten (kategorisiert nach `Tests`, `Security`, `Tech-Debt`, `Performance`).
  - *Rechts (60%):* Betroffene Code-Stelle + KI-Begründung und Button `Als Root-Node in Graph übernehmen` (oder direkt als Fabrik-Issue anlegen).

### 3.3 Core UI-Komponenten (SolidJS Component Library)

Alle Primitives liegen domänen-agnostisch in `src/components/ui/` (auf Basis von `@kobalte/core`, `@corvu/drawer`, `cmdk-solid`, `solid-sonner`), größere Organismen unter `src/components/<organism>/` und Layout-Container unter `src/components/layout/`. Alle Komponenten nutzen `cn()`, exportierte `readonly`-Props-Interfaces, `splitProps` (kein Destructuring) und `0ms` `pointerdown`-Feedback ohne Single-/Double-Click-Überladung:

- `<DropScratchpadDrawer />` (**Globaler Brain-Dump & Triage-Drawer** auf Basis von `@corvu/drawer` / Side-Drawer):
  - Reaktives Panel (gespeichert in `~/.fabrik/canvas.db`), in dem Gedanken sofort als kompakte, flache Karten landen.
  - *Manuelles Sortieren:* Drag-and-Drop auf den Canvas (wandelt sich je nach Drop-Ziel in `Root`, `Constraint`, `Context` oder `Discuss` um).
  - *KI-Sortierung (AI Auto-Triage):* Ein Klick lässt einen Hintergrund-Agenten alle unsortierten Drop-Notizen analysieren, thematisch gruppieren und konkrete Platzierungsvorschläge im bestehenden Graphen machen (z. B. „Notiz #2 passt als Constraint an Branch 'Auth'“, „Notiz #1 & #4 ergeben zusammen einen neuen Root-Node“).
- `<CommandPalette />` (`⌘K` / `Ctrl+K`, gebaut auf `cmdk-solid` + `.chrome-card`):
  - Zentrale Tastatur-Steuerung über alle Views hinweg: Nodes & Fabrik-Issues suchen, direkt einen Gedanken in den Drop-Bereich werfen (`> drop: ...`), eine neue Tangente abspalten, Provider wechseln oder die Build-Queue pausieren.
- `<GraphCard />` (**Polymorphe Canvas-Node-Komponente**, flache `Card` ohne `backdrop-filter`):
  - Einheitlicher Rahmen (`border-card-line bg-card rounded-lg`) mit semantischem Kind-Dot/Badge je nach Card-Typ (`Root`, `Thread`, `Discuss`, `Task`, `Build`, `Spec`, `Verify`, `Note`), `i-mdi-*` Provider- & Status-Icons, reduktionsbewusster Live-Pulse-Animation (`prefers-reduced-motion` kompatibel) bei aktiver Berechnung und dedizierten Quick-Handle-Buttons (`+ Discuss`, `+ Task`, `Roll up`).
- `<ResizableSplitPane />`:
  - Hardware-beschleunigte Split-Container für alle Desktop-Ansichten (`src/components/layout/`), die ihre Breiten über den zentralen Storage-Contract (`src/core/storage.ts` / `src/core/constants.ts`) bzw. SQLite lokal merken.
- `<AgentStreamConsole />`:
  - Hochperformante Log- und Chat-Komponente (powered by `@tanstack/ai` + `@tanstack/ai-solid` Streaming-Primitives & Virtual Scrolling), die Token-Streams, Tool-Aufrufe und kollabierbare „Thinking“-Blöcke ruckelfrei in `.canvas-chat-prose` darstellt.
- `<RollupPreviewModal />` (`@kobalte/core` Dialog + `.chrome-card`):
  - Visueller Vergleich beim Zusammenführen einer Discuss-Tangente in einen Haupt-Thread: Zeigt links die komplette Diskussion und rechts das komprimierte Outcome, das vor dem Einfügen noch editiert werden kann.
- `<DiffInspector />`:
  - Side-by-Side- oder Unified-Code-Diff-Komponente für Build- und Verify-Cards, um Änderungen vor dem nächsten Queue-Schritt zu prüfen.

---

## 4. Das Node- & Card-System auf dem Graph-Canvas

Alle Elemente auf dem Canvas sind interaktive Cards mit eigenem Status, zugewiesenem KI-Provider und klaren Ein-/Ausgängen:

### 4.1 Kern-Nodes (Exploration & Struktur)
- **Root Card (`root` – `i-mdi-source-commit-start`):**
  - *Zweck:* Der Ausgangspunkt eines Features, Problems oder einer neuen Exploration. Kann manuell erstellt, aus dem Drop-Bereich hochgestuft oder aus einem bestehenden Fabrik-Issue in der Tasks-Ansicht abgespalten werden (`issue_id` bleibt verknüpft).
- **Thread Card (`thread` – `i-mdi-message-text-outline`):**
  - *Zweck:* Eine fortlaufende, interaktive Konversation mit einem Agenten (z. B. Cursor SDK, OpenCode oder TanStack AI). Von jedem Punkt eines Threads lässt sich eine Tangente als neuer Thread- oder Discuss-Node abspalten, ohne den Hauptkontext zu verschmutzen.
- **Discuss Card (`discuss` – `i-mdi-call-split` – Isolierte Session mit Outcome):**
  - *Zweck:* Für tiefgehende Architektur-Fragen oder Seitenthemen („Tangenten“). Startet eine eigene, parallele Agenten-Session mit isoliertem Kontext.
  - *Roll-up Mechanismus:* Sobald die Diskussion zu einem Ergebnis führt, generiert der Node ein kompaktes Outcome-Summary. Über eine Roll-up Edge (`i-mdi-call-merge`) wird ausschließlich dieses Destillat (ohne den gesamten Chat-Ballast) zurück in den übergeordneten Thread oder Blueprint injiziert und optional als Entscheidung in `~/.fabrik/memory.db` persistiert.

### 4.2 Ausführungs- & Produktions-Cards (Queue & Code)
- **Task Card (`task` – `i-mdi-clipboard-check-outline`):**
  - *Zweck:* Eine klar abgegrenzte, umsetzbare Arbeitseinheit (inkl. Akzeptanzkriterien `--acceptance`, Priorität `0..4`, `kind` und verifizierten `file_refs` aus `.fabrik/graph.db`). Mappt 1:1 auf ein Fabrik-natives Issue in `.fabrik/issues.db` (`issue_id`), synchronisiert Abhängigkeiten bidirektional in `issue_deps` (`blocks`, `relates`), erscheint automatisch im `Tasks`-Tab (`fabrik issue ready`) und kann jederzeit wieder als neuer Root-Node aufgefächert werden.
- **Build Card (`build` – `i-mdi-hammer-wrench` – Sequenzielle Execution Queue):**
  - *Zweck:* Repräsentiert einen konkreten Code-Implementierungsschritt für ein geclaimtes Fabrik-Issue (`fabrik issue claim`, z. B. via Cursor SDK oder OpenCode SDK).
  - *Queue-Verhalten:* Im Gegensatz zu parallelen Discuss-Cards reihen sich Build-Cards automatisch in eine FIFO-Execution-Queue ein. Jeder Build-Agent arbeitet auf dem aktuellen Git-State des vorherigen Builds auf, verhindert Datei-Konflikte und reduziert Token-Overhead.

### 4.3 Empfohlene Ergänzungs-Cards (Für den kompletten Software-Loop)
- **Blueprint / Spec Card (`spec` – `i-mdi-file-document-edit-outline`):**
  - *Zweck:* Verdichtet mehrere Threads und Discuss-Outcomes zu einer verbindlichen technischen Spezifikation (z. B. `.fabrik/specs/<slug>.md`). Dient als direkter Input-Contract für nachgelagerte Task- und Build-Cards.
- **Constraint Card (`constraint` – `i-mdi-shield-lock-outline`):**
  - *Zweck:* Ein „Leitplanken-Node“ (z. B. „Keine neuen npm-Packages“, „Muss abwärtskompatibel zur v2-API sein“), der an beliebige Branches angedockt wird und den System-Prompt aller nachfolgenden Agenten steuert.
- **Verify / Review Card (`verify` – `i-mdi-check-decagram-outline`):**
  - *Zweck:* Hängt direkt hinter einer Build Card in der Queue. Führt automatisiert die Fabrik-Qualitäts-Gates (`test`, `lint`, `build`) oder einen kritischen Code-Review-Agenten aus, bevor das verknüpfte Fabrik-Issue geschlossen wird (`fabrik issue close`). Schlägt der Check fehl, kann automatisch ein Fix-Loop zurück an die Build Card getriggert werden.
- **Context / Repo-Ref Card (`context` – `i-mdi-folder-pound-outline`):**
  - *Zweck:* Verankert spezifische Dateien, Symbole aus `.fabrik/graph.db`, Git-Commits oder externe Dokumentation direkt visuell als Kontext-Anker an einem Thread oder Build.
- **Raw Note / Scratch Card (`note` – `i-mdi-note-text-outline`):**
  - *Zweck:* Entsteht, wenn ein unsortierter Gedanke aus dem Drop-Bereich auf den Canvas gezogen wird. Ein leichtgewichtiger Post-it-Node ohne aktiven Agenten, der gesammelt, gruppiert und später per Klick in einen Root-, Discuss-, Task- oder Constraint-Node umgewandelt werden kann.

---

## 5. Kern-Mechaniken des Workflows

### 5.1 Drop-to-Graph Workflow (Gedanken sammeln & später sortieren)
- **Zero-Friction Capture:** Über einen globalen OS-Hotkey (Wails v3 Global Shortcut) oder `⌘D` / `Ctrl+D` innerhalb der App öffnet sich ein minimales Quick-Drop-Eingabefeld. Du tippst einen Gedanken ein (oder ziehst ein Snippet hinein) und drückst Enter – der Gedanke landet sofort im Drop-Scratchpad (`~/.fabrik/canvas.db`), ohne deinen aktuellen Arbeitsfluss zu unterbrechen.
- **Manuelle Sortierung:** Später öffnest du das Drop-Panel neben dem Graph-Canvas und ziehst die Gedanken per Drag-and-Drop an die gewünschte Stelle:
  - Auf freie Fläche ziehen → Erzeugt eine `Note Card` oder einen neuen `Root-Node`.
  - Auf einen bestehenden Thread/Discuss ziehen → Hängt den Gedanken als `Constraint` oder `Context`-Notiz an diesen Branch an.
- **KI-gestützte Auto-Sortierung (Sort with AI):** Wenn sich 10–20 unsortierte Gedanken angesammelt haben, klickst du auf `AI Sort`. Ein Agent gleicht alle Drop-Items mit den bestehenden Branches im Graphen ab und schlägt vor:
  - Welche Gedanken zusammengefasst (geclustert) werden sollten.
  - Welche Gedanken als neue `Root-Nodes` angelegt werden sollten.
  - Welche Gedanken direkt als `Task` (Fabrik-Issue) oder `Constraint` in bestehende Feature-Branches gehören.

### 5.2 Parallele Tangenten & Outcome Roll-up
- **Branching (Split):** Während du in einem Thread über ein Feature nachdenkst, taucht eine Detailfrage auf (z. B. „Welches Datenbank-Schema nutzen wir für Historien?“). Du klickst auf `Spin up Discuss`.
- **Parallelität:** Der neue Discuss-Node läuft asynchron im Hintergrund mit eigenem Agenten-Kontext, während du im Haupt-Thread weiterarbeitest.
- **Roll-up:** Ist die Frage geklärt, klickst du auf `Roll up Outcome`. Der Discuss-Node komprimiert die Lösung auf die wesentlichen Fakten, hängt sie als Kontext-Block an deinen Haupt-Thread (oder an eine Spec Card) an und persistiert Architekturentscheidungen über `mem_save` in `~/.fabrik/memory.db`.

### 5.3 Parallele Diskussion vs. Sequenzielle Build-Queue
Das Go-Backend trennt die Ausführung in zwei unterschiedliche Scheduler:
- **Concurrency Pool (Unbegrenzt / Konfigurbar):** Für `thread`, `discuss`, `improve` und `drop-triage`. Diese Nodes lesen nur aus dem Repo oder denken über Architektur nach – sie können problemlos gleichzeitig laufen.
- **Sequential Execution Queue (1 aktiver Worker pro Repo):** Für `build` und `verify`. Sobald mehrere Build Cards gestartet werden, wandern sie in die Queue (sichtbar im `Tracker`-Tab). Jeder Schritt claimt sein verknüpftes Fabrik-Issue (`fabrik issue claim`). Erst wenn Build #1 inkl. `Verify` sauber abgeschlossen ist, die Qualitäts-Gates grün sind (`fabrik issue close`) und Änderungen im Workspace vorliegen, startet Build #2 auf dieser neuen Basis.

### 5.4 Async Improve Loop
- Im Tab `Improve` (oder über einen Hintergrund-Trigger nach abgeschlossenen Builds) laufen leichtgewichtige Analyse-Agenten asynchron über das Repository und `.fabrik/graph.db`.
- Sie erkennen z. B. ungetestete Edge-Cases aus dem letzten Build und erzeugen neue Improve-Vorschläge, die im `Next`-Tab erscheinen und mit einem Klick als neuer `Root-Node` auf den Canvas oder als Fabrik-Issue in `.fabrik/issues.db` übernommen werden können.

---

## 6. System-Architektur (Wails v3 + Go + SolidJS)

```text
+-------------------------------------------------------------------+
|                     Wails v3 Native Desktop App                   |
|                                                                   |
|  +-------------------------------------------------------------+  |
|  |         SolidJS Frontend (gui/frontend)               |  |
|  |  - HeaderBar: [Next][Tasks][Chats][Graph][Tracker][Improve] |  |
|  |  - Global Collapsible Drop-Scratchpad (@corvu/drawer / DnD) |  |
|  |  - Tailwind CSS v4 (@theme inline) + Puppertino + MDI (i-mdi)| |
|  |  - Infinite Canvas (Pan/Zoom, SVG Edges, flache GraphCards) |  |
|  |  - ELKjs Worker (Asynchrones Auto-Layout für Branches)      |  |
|  +------------------------------+------------------------------+  |
|                                 |                                 |
|             Wails v3 Bindings (FabrikService) & Live Events       |
|                                 |                                 |
|  +------------------------------v------------------------------+  |
|  |           Go Core Backend (gui + cli/canvasapi)       |  |
|  |  - Graph Engine (Context-Isolation & Outcome Roll-up)       |  |
|  |  - Drop Inbox & AI Clustering Service                       |  |
|  |  - Dual Scheduler:                                          |  |
|  |      * Parallel Worker Pool (Discuss / Thread / Improve)    |  |
|  |      * Sequential FIFO Queue (Build / Verify Execution)     |  |
|  |  - Fabrik-Native Persistenz:                                |  |
|  |      * ~/.fabrik/canvas.db (Drop/Graph/Chats/Queue)         |  |
|  |      * .fabrik/issues.db + .fabrik/export/issues.jsonl      |  |
|  |      * .fabrik/graph.db & ~/.fabrik/memory.db               |  |
|  |  - Provider Registry (cli/internal/canvasacp)               |  |
|  +------+-----------------------+-----------------------+------+  |
|         |                       |                       |         |
+---------|-----------------------|-----------------------|---------+
          |                       |                       |
          v                       v                       v
+-------------------+   +-------------------+   +-------------------+
|    Cursor SDK     |   |   OpenCode SDK    |   | Pi / TanStack AI  |
| (Agentic Coding & |   | (opencode-go /    |   | (Erweiterbare Go  |
| MCP Integration)  |   | Local Server)     |   |  & TS Adapter)    |
+-------------------+   +-------------------+   +-------------------+
```

### 6.1 Erweiterbare Provider-Schnittstelle (Go Interface)
Jeder KI- und Coding-Agent wird in `cli/internal/canvasacp` über ein einheitliches Interface angebunden, sodass pro Node oder Card-Typ der beste Anbieter gewählt werden kann:

```go
type AgentProvider interface {
	ID() string
	Name() string
	Supports() []CardType // z.B. [Thread, Discuss, Build, Verify, Improve]

	// Für parallele Sessions (Thread, Discuss, Improve)
	RunSession(ctx context.Context, req SessionRequest, stream chan<- AgentEvent) error

	// Extrahiert das kompakte Outcome für den Roll-up in andere Nodes & memory.db
	SummarizeOutcome(ctx context.Context, sessionID string) (Outcome, error)

	// Sortiert & clustert unsortierte Drop-Items gegen den aktuellen Graphen
	TriageDropItems(ctx context.Context, items []DropItem, graphSummary string) ([]TriageSuggestion, error)

	// Für die sequenzielle Build- & Verify-Queue (gekoppelt an Fabrik-Issues)
	ExecuteBuild(ctx context.Context, req BuildRequest, stream chan<- AgentEvent) (BuildResult, error)
}
```

- **Cursor SDK Adapter:** Direkte Integration des Cursor Agent SDKs sowie eines eingebetteten MCP-Servers (`cli/internal/mcpserver` auf Basis von `github.com/modelcontextprotocol/go-sdk`) für nahtlose Code-Edits und Kontext-Synchronisation.
- **OpenCode SDK Adapter:** Nutzt das OpenCode Go-SDK / die lokale Server-API für parallele Codebase-Diskussionen und sequenzielle Implementierungs-Runs.
- **TanStack AI & Pi Adapter:** Ermöglicht einheitliches Streaming, Tool-Calling und Multi-Provider-Routing (OpenAI, Anthropic, Gemini, Ollama) direkt über `@tanstack/ai` sowie lokale CLI-Agenten wie Pi.

### 6.2 Decision Models & Gate-Orchestrierung (`cli/internal/canvasdecide`)
Neben den konversationalen ACP-Providern (`canvasacp`) nutzt Fabrik Canvas strukturierte **Decision Models** (`local`, `jev`, `gemini-decision-1`) zur Reversibilitäts-Klassifikation (Type-1 One-Way-Door vs. Type-2 Two-Way-Door), zur automatisierten Bewertung von Branch-Optionen (Trade-off-Matrix) und für interaktive Chat-Rückfragen:

| Modell-Key | Modus / API | Default-Endpoint & Auth | Einsatzbereich im Loop |
| --- | --- | --- | --- |
| **`local`** | Deterministischer Graph- & Keyword-Klassifikator (`classifier.go`) | Lokal über `.fabrik/graph.db` (God-Nodes, Communities, Routes, Migrations) + Heuristiken | Schneller, offline-fähiger Baseline-Check & automatischer Fallback (`auto_fallback_to_local`) |
| **`jev`** | Hosted Typesafe SystemOne (`noul`, `choice`, `score`) | `https://api.typesafe.ai/v1/systemone` (`Bearer`, `TYPESAFE_API_KEY`) | Typ-1/Typ-2-Klassifikation, Option-Scoring auf Rubric-Kriterien & Empfehlungen für interaktive Chat-Fragen (`RecommendQuestion`) |
| **`gemini-decision-1`** | Hosted Gemini Decision API (`noul`, `choice`, `score`) | `https://generativelanguage.googleapis.com/v1beta/decisions` (`x-goog-api-key`, `GEMINI_API_KEY`) | Alternative bzw. Fallback-Decision-Engine für Klassifikation, Trade-off-Scoring und Frage-Empfehlungen |

- **Integration im Produkt-Flow:**
  - **Settings (`Providers`):** Konfiguration von `decision.default_model`, `auto_fallback_to_local`, `rubric.auto_score_options_with_model`, API-Keys (gespeichert in `~/.fabrik/canvas.db` oder Env-Vars) sowie Connectivity-Test (`CanvasTestDecisionModel`).
  - **Chats (`InteractiveQuestionCard`):** Bei offenen Agent-Rückfragen (`QuestionRequest`) fragt `RecommendChatQuestion` automatisch `jev` (oder das konfigurierte Decision Model) ab und markiert empfohlene Optionen inkl. Konfidenz.
  - **Graph (`GraphInspectorDrawer` Decision Gate):** Entscheidungs-Nodes (`decision` / `discuss` / `root`) lassen sich per `EvaluateThought` klassifizieren, Branch-Alternativen über `ScoreOptionsWithModel` entlang der Google-Rubric (`1..5`) vorbewerten, bei Type-1 über das **Working Backwards**-Gate absichern und über `CommitDecision` verbindlich in `.fabrik/issues.db` (Note) sowie `~/.fabrik/memory.db` (`kind=decision`) persistieren.
  - **Next (`Triage`):** Unentschiedene `decision`-Nodes ohne `selected_branch_id` erscheinen direkt in der Triage-Inbox für schnelle Klassifikation oder Sprung in das Graph-Decision-Gate.
  - **CLI & MCP:** `fabrik canvas decide classify|score|upsert|commit` sowie das MCP-Tool `canvas_decide` teilen denselben `canvasdecide`-Core.

---

## 7. Zu verwendende Libraries & Tech-Stack

### 7.1 Core Framework
- **Wails v3** (`github.com/wailsapp/wails/v3` + `@wailsio/runtime`): Native Desktop-App mit direkter Go-zu-TypeScript-Binding-Generierung, nativen OS-Fenstern (`Frameless: true`, Windows/macOS WindowChrome), globalen System-Shortcuts (für schnelles Drop-Capture), System-Tray-Support und Echtzeit-Event-Streaming (`Event.Emit`).

### 7.2 Backend (Go – `cli` & `gui`)
| Kategorie | Library / Paket | Verwendungszweck |
| --- | --- | --- |
| **Cursor & MCP** | `github.com/modelcontextprotocol/go-sdk` + Cursor SDK Bridge (`cli/internal/mcpserver`, `cli/internal/canvasacp`) | Anbindung des Cursor SDKs und Bereitstellung des lokalen Fabrik-MCP-Servers für bidirektionalen Kontext-Austausch. |
| **OpenCode SDK** | OpenCode SDK / HTTP/SSE Client (`cli/internal/canvasacp`) | Programmatische Sessions für Discuss- und Build-Nodes gegen das lokale Repository. |
| **Graph & DAG** | `cli/internal/graph` (`.fabrik/graph.db` + `gotreesitter`) & `github.com/dominikbraun/graph` | Code-Kontext, Pfad-Isolation, Outcome-Roll-up-Traversierung und Zyklus-Prüfung für die Abhängigkeiten zwischen Task- (`issue_deps`) und Build-Cards. |
| **Queue & Concurrency** | Go Standardbibliothek (`chan`, `sync`, `context`) + `golang.org/x/sync/errgroup` | Steuerung des parallelen Pools (Discuss/Improve) und der strikt sequenziellen FIFO-Queue (Build/Verify). |
| **Persistenz** | `modernc.org/sqlite` + `encoding/json` (`cli/internal/canvasstore`, `cli/internal/issuestore`, `cli/internal/memory`) | Speichern aller Drop-Items, Chat-Verläufe, Queue-Logs und Graphen in `~/.fabrik/canvas.db`, der nativen Tasks in `.fabrik/issues.db` (+ Git-Sync `.fabrik/export/issues.jsonl`) sowie der Outcomes in `~/.fabrik/memory.db`. |
| **LLM / CLI Erweiterung** | `github.com/tmc/langchaingo` + `os/exec` | Schnelle Anbindung weiterer CLI-Anbieter (Pi, Claude Code) und lokaler Modelle. |

### 7.3 Frontend (SolidJS & TypeScript – `gui/frontend`)
| Kategorie | Library / Paket | Verwendungszweck |
| --- | --- | --- |
| **UI-Framework** | `solid-js` (`v1.9+`) | Feingranulare Reaktivität (`createSignal`, `createMemo`, `createStore`, `createResource`) für flüssiges Rendering von hunderten Nodes, Live-Logs im Tracker und Echtzeit-Chat-Streams. |
| **Routing & State** | `@tanstack/solid-router` + `@tanstack/solid-query` | Typsicheres Routing zwischen `Next`, `Tasks`, `Chats`, `Graph`, `Tracker` und `Improve` sowie Verwaltung von Inspector- & Drop-Drawer-States via Search-Params (`?nodeId=...&drop=open`) und Server-State-Caching. |
| **Primitives & UX** | `@kobalte/core`, `@corvu/drawer`, `cmdk-solid`, `solid-sonner`, `@solid-primitives/keyboard`, `@solid-primitives/resize-observer` | Barrierefreie Headless-Primitives (Dialog, Select, Combobox, Tabs, Tooltip, ContextMenu, Drawer), Command Palette (`⌘K`) und Action-first-Toasts mit Undo. |
| **Forms & Tables** | `@tanstack/solid-form` + `zod`, `@tanstack/solid-table` | Schema-validierte Formulare (Task-/Spec-Editoren) und dichte Tastatur-Tabellen im `Tasks`-Tab. |
| **AI & Streaming** | `@tanstack/ai` + `@tanstack/ai-solid` | Einheitliche Abstraktion für KI-Chat-Streams, Tool-Call-Rendering und direktes Anbinden von LLM-Providern (OpenAI, Anthropic, Gemini, Ollama) für schnelle Discuss-, Triage- und Summarize-Tasks. |
| **Prelude & Hygiene** | `@ur-wesley/ts-prelude/<subpath>` (`/result`, `/option`, `/match`, `/pipe`, `/data/*`, `/log`) + `oxlint` (`eslint-plugin-solid`) | Typ-sichere `ResultAsync`-Grenzen für Wails-IPC/Streams und strikte SolidJS-Lint-Regeln (ohne direktes `neverthrow`/`ts-pattern`/`remeda`). |
| **Styling & Theme** | `tailwindcss` v4 (`@tailwindcss/vite`), `@codedgar/puppertino`, `@fontsource/*`, `cn()` (`clsx` + `tailwind-merge`), `scripts/class-guard.ts` | `@theme inline` Semantik-Tokens (`index.css`), Light/Dark via `prefers-color-scheme`, self-hosted Fonts (`IBM Plex Sans Condensed`, `IBM Plex Serif`, `JetBrains Mono Variable`) und automatischer Class-Guard. |
| **Icons (MDI)** | `@iconify/tailwind4` (`prefix: "i"`) + `@iconify-json/mdi` | Voller Zugriff auf das Material Design Icons (MDI) Set als CSS-Klassen (`i-mdi-*`) ohne Web-Component-Overhead. |
| **Drag & Drop** | `@thisbeyond/solid-dnd` (oder native HTML5 Drag-and-Drop API) | Reibungsloses Ziehen unsortierter Gedanken aus dem Drop-Scratchpad direkt auf den Graph-Canvas oder bestehende Nodes. |
| **Canvas Engine** | Custom Pan/Zoom Viewport + SVG Edges (bzw. `sigma` / `graphology` für Code-Graph-Visualisierung) | Volle Kontrolle über flache benutzerdefinierte Cards (`Discuss`, `Build`, `Task`, `Note`), Roll-up-Animationen und aktive Queue-Hervorhebungen. |
| **Auto-Layout** | `elkjs` (im WebWorker) | Automatische, kollisionsfreie Anordnung neu abgespaltener Discuss- und Task-Branches. |
| **Markdown & Diffs** | `marked` + `shiki` + `diff2html` | Rendering von Code-Blöcken in Threads (`.canvas-chat-prose`) sowie Git-Diff-Vorschauen direkt in Build- und Tracker-Ansichten. |

---

## 8. Angepasste Projektstruktur (Fabrik Monorepo)

Die Struktur folgt dem bestehenden Aufbau von `cli/` und `gui/` sowie den Konventionen aus `solidjs-ui` (`kebab-case`-Dateinamen, strikte Importgrenzen zwischen `components/ui/**`, `components/*` und `features/*`):

```text
fabrik/
├── cli/                                        # Go Core Module (github.com/ur-wesley/fabrik/cli)
│   ├── cmd/fabrik/
│   │   └── canvas.go                           # CLI-Subcommands für Canvas, Drop & Queue
│   ├── canvasapi/                              # Öffentliche Go-Fassade für gui (re-exportiert internal/*)
│   │   ├── canvasapi.go                        # Graph-, Drop-, Issue-Sync- & Queue-API
│   │   ├── acp.go                              # Provider-Discovery & Session-Steuerung
│   │   └── decide.go                           # Decision-Classifier, Trade-off-Matrix & Commit-API
│   └── internal/
│       ├── canvasstore/                        # SQLite-Store (~/.fabrik/canvas.db: Boards, Nodes, Edges, Drop, Chats, Queue)
│       ├── canvasdecide/                       # Decision Models (local, jev, gemini-decision-1), Scoring, Working Backwards & Chat-Recommendations
│       ├── canvasthink/                        # Kontext-Isolation, Outcome-Roll-up & KI-Drop-Triage
│       ├── canvaslink/                         # Verknüpfung zu .fabrik/graph.db & Issue-Dependencies
│       ├── canvaspromote/                      # Materialisierung von Task Cards in native Fabrik-Issues
│       ├── canvashandoff/                      # Execution-Packet-Builder für Build- & Verify-Queue
│       ├── canvasacp/                          # Erweiterbare Provider Registry (Cursor SDK, OpenCode SDK, Pi, CLI)
│       ├── issuestore/                         # Fabrik-native Tickets (.fabrik/issues.db + .fabrik/export/issues.jsonl)
│       ├── graph/                              # Code-Graph (.fabrik/graph.db) & Blast-Radius-Analyse
│       ├── memory/                             # Maschinen-Memory (~/.fabrik/memory.db) für Outcomes & Decisions
│       ├── mcpserver/                          # Eingebetteter MCP-Server (modelcontextprotocol/go-sdk)
│       ├── scheduler/                          # Dual Scheduler: Parallel Pool (pool.go) + Sequential FIFO Queue (queue.go)
│       └── sqlmigrate/sql/
│           ├── canvas/                         # Schema-Migrationen für ~/.fabrik/canvas.db
│           └── issues/                         # Schema-Migrationen für .fabrik/issues.db
└── gui/                                  # Wails v3 Desktop App (github.com/ur-wesley/fabrik/gui)
    ├── main.go                                 # Wails v3 Setup, Frameless Window, Global Hotkeys & Event-Bus
    ├── service.go                              # Exponierte FabrikService-Methoden (delegiert an cli/canvasapi & Fabrik-CLI)
    └── frontend/                               # SolidJS + TypeScript + Tailwind v4 (Bun + Vite + Oxlint)
        ├── scripts/
        │   └── class-guard.ts                  # Erzwingt semantische @theme-Tokens & cn()-Hygiene
        └── src/
            ├── index.css                       # @fontsource/*, @theme, @theme inline, .chrome-*, .canvas-chat-prose
            ├── App.tsx                         # App-Shell (HeaderBar, ProjectTabs, Main, FooterBar, Toaster)
            ├── core/
            │   ├── constants.ts                # Zentrale Storage-Keys & Konstanten
            │   └── storage.ts                  # FOUC-freie Storage-Wrapper
            ├── context/
            │   └── app-context.tsx             # Globaler [state, actions] Context & Deep-Link-State
            ├── lib/
            │   ├── api.ts                      # Wails-IPC-Wrapper mit ResultAsync (@ur-wesley/ts-prelude/result)
            │   ├── utils.ts                    # cn() (einziger Import von clsx + tailwind-merge)
            │   └── shortcuts.ts                # Globale Hotkeys (⌘K, ⌘D, ⌘N, ⌘P)
            ├── types/                          # Domain-DTOs (canvas.ts, issue.ts, drop.ts, queue.ts, graph.ts, workspace.ts)
            ├── ai/
            │   └── client.ts                   # @tanstack/ai Provider-Konfiguration & Wails-Event-Transport
            ├── stores/
            │   ├── drop-store.ts               # Unsortierte Gedanken & AI-Triage-Vorschläge
            │   ├── graph-store.ts              # Nodes, Edges, ELKjs-Layout & Roll-up-States
            │   └── queue-store.ts              # Live-Status der parallelen & sequenziellen Agenten
            ├── components/
            │   ├── ui/                         # Domänen-agnostische Atoms/Molecules (button.tsx, badge.tsx, card/, dialog/, command/, tabs/, drawer/)
            │   ├── layout/
            │   │   └── resizable-split-pane.tsx
            │   ├── drop-scratchpad/
            │   │   └── drop-scratchpad-drawer.tsx
            │   ├── command-palette/
            │   │   └── command-palette.tsx
            │   ├── agent-stream/
            │   │   └── agent-stream-console.tsx
            │   └── diff-inspector/
            │       └── diff-inspector.tsx
            └── features/
                ├── workspace/                  # header-bar.tsx, project-tabs.tsx, footer-bar.tsx, window-chrome.tsx, project-picker.tsx
                ├── next/                       # Triage & Fokus-Inbox (Outcomes, Verify, Ready Issues, Drop-Triage)
                ├── tasks/                      # Fabrik-native Issue-Tabelle & Status-Board + Build-Queue-Trigger
                ├── chats/                      # 3-Spalten Session- & Thread-Browser
                ├── graph/                      # Überarbeiteter Canvas (viewport, graph-card.tsx, inspector-drawer, rollup-preview-modal.tsx, elk.worker.ts)
                ├── tracker/                    # 3-Spalten Live Execution & Queue Monitor
                └── improve/                    # Async Improve Split-Review & Vorschläge
```
