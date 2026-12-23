# Ideas: ruhig schreiben, Gedanken als Map sehen

Status: freigegeben (2026-12-23)

## Absicht

Ein eigener Bereich in Fabrik, in dem man Ideen ohne Ablenkung aufschreibt. Jeder Gedanke
wird ein Knoten in einer Mindmap. Eine KI taggt, verknüpft und vertieft im Hintergrund,
ohne dass man es beim Schreiben merkt und ohne dass sie übers Ziel hinausschießt.

**Erfolg:** Man vergisst beim Schreiben, dass eine KI mitläuft, und erkennt in der Map
seine eigenen Gedanken wieder.

**Gescheitert, auch wenn alles technisch läuft:** Beim Tippen bewegt sich etwas, die Map wird
ein Wollknäuel aus beliebigen Linien, oder eigener Text wurde verändert.

## Vom Nutzer entschieden

- Ablenkungsfreies Schreiben. Die KI arbeitet unbemerkt und zurückhaltend.
- Eine Mindmap aus eigenen Gedanken, visuell verknüpft und getaggt.
- Die KI läuft schon während des Schreibens mit, aber nicht mitten im Gedanken.
- Ideen „wissen voneinander“. Verbindungen entstehen nur, wenn sie natürlich sind.
- Eine große Map mit Filtern als Startansicht. Beim Tippen kommt das leere Blatt nach vorne.

## Ziele

1. Vom Öffnen bis zum ersten Buchstaben ist keine Entscheidung nötig.
2. Kein Textverlust, auch nicht bei Absturz oder abgeschalteter KI.
3. Die Map bleibt bis 500 Gedanken flüssig und lesbar.
4. Jedes KI-Ergebnis ist erkennbar, begründet und mit einem Klick entfernbar.

## Nicht-Ziele

- Geräte-Sync, Mobile, Spracheingabe, systemweites Kürzel
- Verschmelzen oder Umschreiben von Gedanken, von der KI erfundene Knoten
- Automatisch erzeugte Tasks, Chats oder Code, Websuche
- Zugriff für Agenten über MCP oder CLI
- Streaks, Statistiken, Erinnerungen, Live-Vorschläge beim Tippen

## Ansätze

1. **Blatt, aus dem eine Map wächst, Map als Startansicht (gewählt).** Schreiben und Ansehen
   sind getrennt. Nachteil: Die Map ist beim Schreiben nicht sichtbar.
2. **Direkt in der Map schreiben.** Klassische Mindmap, aber man ordnet beim Denken an. Verworfen.
3. **Blatt und Map nebeneinander.** Alles sichtbar, aber dauerhaft Bewegung im Augenwinkel. Verworfen.

Datenhaltung: **eigene Tabellen** statt erweiterter Drops. `canvas_drop_items` hängt an Projekten
und Boards, wird vom Sync exportiert und von der Triage verarbeitet. Nichts davon passt hier.

## Begriffe

- **Blatt:** eine Schreibsitzung, eine geordnete Liste von Gedanken.
- **Gedanke:** ein Absatz, durch eine Leerzeile getrennt. Ein einzelnes `Enter` ist nur ein
  Zeilenumbruch. Ein Gedanke ist genau ein Knoten.
- **Verbindung:** eine ungerichtete Linie zwischen zwei Gedanken.

---

## Stufe 1: Blatt und Map (ohne KI nützlich)

### Einstieg

- Neuer Screen `ideas`, Label „Ideas“ (die App-Oberfläche ist englisch), Kürzel `g d`.
- Er startet mit der Map. Ist sie leer, startet er direkt mit einem leeren Blatt.
- Jede druckbare Taste öffnet ein neues Blatt und übernimmt das Zeichen. Zusätzlich gibt es
  einen sichtbaren Knopf „Write“.
- Auf der Map pausieren deshalb die `g …`-Folgen und `/`. `Mod`-Kürzel bleiben aktiv.
  In Eingabefeldern und offenen Menüs löst Tippen kein Blatt aus. `Enter` und `Leertaste`
  gehören dem fokussierten Element.

### Blatt

```text
┌──────────────────────────────────────────────┐
│                                              │
│     Beim Joggen kommen mir die besten        │
│     Ideen.                                   │
│                                              │
│     Man müsste einfach reinsprechen_         │
│                                              │
└──────────────────────────────────────────────┘
```

- Eine zentrierte Textspalte, höchstens ca. 65 Zeichen breit. Ein normales Textfeld, kein neuer Editor.
- Kopfleiste, Tabs, Seitenleisten, Badges und Toasts sind ausgeblendet. Normale
  Benachrichtigungen landen weiter in der Benachrichtigungsliste.
- **Schmaler Rahmen bleibt sichtbar** (Wunsch des Nutzers, 2026-12-23): oben „Back to ideas“ mit `Esc`,
  Anzahl der Gedanken und Fenstertasten, unten kurze Schreibtipps. Nichts davon blinkt beim Tippen.
- Schlägt das Speichern fehl, ersetzt eine ruhige Zeile die Tipps am unteren Rand.
  Der Text bleibt im Feld, gespeichert wird weiter versucht.
- Autosave 500 ms nach der letzten Eingabe, außerdem bei `Esc`, Fokusverlust und Schließen.
- Ein leeres Blatt wird nicht gespeichert.
- `Esc` führt zur Map, zentriert auf die Gedanken dieses Blatts. „Continue writing“ oder `Mod+Enter`
  führt zurück in das letzte Blatt.

### Text und Knoten abgleichen

Quelle der Wahrheit sind die geordneten Gedanken. Der Blatttext ist deren Verkettung.
Beim Speichern gleicht das Backend Absätze mit vorhandenen Gedanken ab:

1. Exakt gleiche Absätze behalten ihre ID, auch wenn sie verschoben wurden.
2. Übrige Absätze zwischen zwei gleichen Nachbarn werden der Reihe nach zugeordnet.
3. Beim Teilen behält der erste Teil die ID, beim Zusammenfügen der erste Absatz.
4. Was übrig bleibt, wird neu angelegt oder weich gelöscht.

`Undo` im Textfeld stellt gelöschte Absätze samt ID, Tags und Linien wieder her, wenn der Text
exakt übereinstimmt.

Speicherungen tragen eine Blatt-Revision. Eine veraltete Speicherung wird abgelehnt, die
Oberfläche lädt nach, ohne den ungespeicherten Text zu verwerfen.

### Map

- Knoten zeigen eine Kurzform: zunächst die ersten Wörter, ab Stufe 2 ein Label der KI.
- Klick wählt einen Gedanken: Nachbarn bleiben kräftig, der Rest wird blasser. Darunter stehen
  der volle Text, die Tags und „Open sheet“.
- „Open sheet“ oder `Enter` auf dem ausgewählten Gedanken öffnet das Blatt an dieser Stelle. Kein
  Doppelklick: Der UI-Guide verbietet Klick und Doppelklick auf demselben Element.
  Text wird nur im Blatt bearbeitet.
- Ziehen von Knoten zu Knoten am Verbindungsgriff erzeugt eine eigene, durchgezogene Linie.
- Tags lassen sich von Hand hinzufügen und entfernen.
- Filter nach Tag, Suche über Text und Tags inklusive Umlauten.
- Löschen ist weich mit „Undo“, endgültig nach 30 Tagen.
- Gedanken desselben Blatts werden **nicht** automatisch verbunden.

**Anordnung**

- Eine Position bleibt, sobald sie vergeben ist. Neue Gedanken entstehen nahe an verbundenen
  Gedanken, sonst nahe an ihrem Tag, sonst am freien Rand.
- Nur „Rearrange“ ordnet neu. Von Hand verschobene Knoten bleiben auch dann liegen. Rückgängig ist möglich.
- **Themeninseln:** Gedanken mit gleichem ersten sichtbaren Tag bekommen eine zarte gemeinsame Fläche.
- **Zoomstufen:** weit draußen Themen mit Anzahl, nah dran die einzelnen Gedanken.

**Bedienbarkeit:** Knoten sind per Tastatur erreichbar. Eine Listenansicht zeigt dieselben Gedanken,
Tags und Verbindungen. Durchgezogen und gestrichelt unterscheiden sich nicht nur über Farbe.
`prefers-reduced-motion` schaltet Bewegung ab.

### Abnahme

- Ein Absturz direkt nach dem Autosave verliert keinen Text.
- Einen Absatz umformulieren, teilen, verschieben und zusammenfügen erhält IDs wie oben beschrieben.
- Ein neuer Gedanke verschiebt keinen vorhandenen Knoten.
- 500 Gedanken mit 800 Linien lassen sich ohne spürbares Ruckeln schwenken und zoomen.

---

## Stufe 2: Stille Tags und natürliche Verbindungen

### Ablauf

| Moment | Was passiert |
|---|---|
| Tippen | nichts |
| Absatz verlassen oder 3 s Pause | lokale Zuordnung vorhandener Tags, ohne KI |
| Absatz fertig und 5 s Ruhe im ganzen Blatt | Gedanke geht gebündelt an die KI, max. 10 pro Lauf |
| Weitertippen | ein laufender Aufruf darf enden, sichtbar wird nichts |
| Map öffnen | Ergebnisse sind da. Spätere erscheinen, sobald nichts gezogen oder getippt wird |

- „Fertig“ heißt: Der Cursor hat den Absatz verlassen, oder der Absatz ruht seit 5 s.
- Gedanken unter 3 Wörtern bleiben ohne KI.
- Ein KI-Lauf pro Textstand. Ein Ergebnis wird nur übernommen, wenn der Text noch derselbe ist.
- Standardlimit: 100 Aufrufe pro Tag, einstellbar. Danach wartet alles bis zum nächsten Tag.
- Fehler: höchstens 3 Versuche mit wachsendem Abstand, danach erst nach Textänderung oder
  Neustart. Sichtbar nur in den Einstellungen.
- Offene Arbeit überlebt einen Neustart.

### Kontext für die KI

Eine reine Wortsuche würde „Keine Meldungen“ und „Handy bleibt draußen“ nie zusammenbringen.
Deshalb bekommt die KI eine kompakte Liste: ID, Label, Begriffe und die ersten 120 Zeichen.

- Bis 80 Gedanken: alle.
- Darüber höchstens 80: 40 ähnlichste, 20 neueste, 20 am stärksten verbundene, ohne Dubletten.
- Pro Gedanke merkt sich Fabrik 3 bis 6 unsichtbare **Begriffe** der KI (etwa „Fokus, Ablenkung“).
  Damit findet die Ähnlichkeitssuche auch Gleiches in anderen Worten.
- Dazu kommen die vorhandenen Tags, höchstens 60.
- Private und gelöschte Gedanken sind nie enthalten.

### Antwort der KI

Pro Gedanke, als streng geprüftes JSON:

- `label`: höchstens 5 Wörter, in der Sprache des Gedankens
- `concepts`: 3 bis 6
- `tags`: 0 bis 3, vorhandene zuerst
- `links`: 0 bis 2, je mit `id`, `relation` und `reason`

Ungültige IDs, unbekannte Relationen, leere Begründungen und überzählige Einträge werden verworfen.
Unlesbare Antworten zählen als Fehler, es wird nichts teilweise übernommen.

### Was als natürlich gilt

| `relation` | Bedeutung |
|---|---|
| `builds_on` | ein Gedanke führt den anderen weiter |
| `same_problem` | gleiches Problem, auch in einem anderen Bereich |
| `contradicts` | die Gedanken widersprechen sich, mit sichtbarem Hinweis |

- Der Prompt nennt „keine Verbindung“ ausdrücklich als normale, häufigste Antwort.
- Gleiches Wort, gleicher Tag oder gleiches Blatt genügen nicht.
- `reason` ist ein konkreter Satz mit höchstens 160 Zeichen. Er erscheint beim Klick auf die Linie.
- Höchstens 2 **offene** Vorschläge pro Gedanke, an beiden Enden gezählt. Übernommene Linien zählen nicht mit.
- Alte Gedanken bekommen Verbindungen, wenn ein passender neuer dazukommt. Sie werden nicht
  von sich aus erneut verarbeitet.

### Zustände einer Verbindung

- `own`: vom Nutzer gezogen oder übernommen, durchgezogen. Die KI ändert sie nie.
- `suggested`: von der KI, gestrichelt. Ändert sich einer der Texte, darf der nächste Lauf sie entfernen.
- `rejected`: entfernt, unsichtbar. Die KI schlägt dieses Paar nie wieder vor.

Löscht der Nutzer eine eigene Linie, gilt das Paar ebenfalls als `rejected`. Selbst verbinden geht weiterhin.

### Tags

- Ein neuer KI-Tag wird erst sichtbar, wenn er zu zwei Gedanken passt. Eigene Tags sind sofort sichtbar.
- Entfernt der Nutzer einen Tag, vergibt die KI ihn an diesem Gedanken nicht erneut.
- Groß- und Kleinschreibung erzeugt keine Dubletten.

### Privat

- `Mod+Shift+L` schaltet den Absatz am Cursor um, neue Absätze danach erben die Einstellung.
  In der Map geht es über das Kontextmenü. Kleine Schloss-Markierung am Rand.
- Private Gedanken gehen nicht an die KI und bekommen nur eigene Tags und Linien.
- Wird ein Gedanke privat, verschwinden KI-Daten und offene Vorschläge. Bereits Gesendetes lässt
  sich nicht zurückholen, das steht am Schalter.

### Einstellungen

- KI an oder aus, Anbieter und Modell (Standard: globaler Anbieter), Tageslimit, letzter Fehler.
- Standardmäßig an. Beim allerersten Öffnen steht einmal ein Satz dort, welcher Anbieter Text
  bekommt, mit „Turn off“. Vorher wird nichts gesendet.
- Nur Anbieter mit eingeschränktem Lesemodus sind erlaubt. Sonst bleibt die KI aus, mit Erklärung.

### Abnahme

- Während des Schreibens ändert kein KI-Ereignis Text, Cursor, Scrollposition oder Layout.
- Eine Antwort zu altem Text wird verworfen.
- Ein abgelehntes Paar kommt nach neuem Lauf und Neustart nicht zurück.
- Private Texte tauchen in keinem Prompt auf.
- Ein festes Testset mit deutschen Gedanken, darunter bewusst unverbundene und solche mit nur
  gleichem Wort, bleibt an den unverbundenen Stellen ohne Linie. Automatisch mit Fake-Anbieter,
  dazu ein manueller Lauf mit echtem Modell.

---

## Stufe 3: Vertiefen und weiterverwenden

- **Offene Frage:** höchstens eine pro Gedanke, nur bei Substanz. Sichtbar erst, wenn man den
  Gedanken auswählt. Verworfene Fragen kommen nicht wieder.
- **Hilfe zum Weiterkommen** (Wunsch des Nutzers, 2026-12-23): „Help me go on“ an der ausgewählten Idee oder
  `Mod+I` beim Schreiben liefert bis zu drei Fragen und drei Richtungen. „Use“ übernimmt eine Richtung als eigenen
  Absatz hinter der Idee, „Answer“ beginnt dort einen leeren Absatz und lässt die Frage sichtbar. Ohne Klick
  wird nichts übernommen. „Show me others“ wiederholt nichts. Einstellung „Offer help on its own“ (Standard: aus)
  holt sie beim Auswählen einer Idee. Privat, Zustimmung und Tageslimit gelten wie im Hintergrund.
- **Welche AI arbeitet:** Leiste und Blatt nennen Anbieter und Modell, ein Klick zeigt Zustand, Aufrufe heute,
  wartende Ideen und letzten Fehler. Jede Idee merkt sich, welches Modell sie zuletzt bearbeitet hat.
- **Rückblick:** Ein Knopf zeigt drei lange nicht besuchte Gedanken: behalten, weiterdenken, loslassen.
  Kein Hinweis, keine Fälligkeit. Loslassen ist weiches Löschen.
- **Weiterdenken:** startet auf Klick einen Chat mit dem Gedanken und seinen direkten Nachbarn.
  Private Nachbarn bleiben draußen. Ist der Gedanke selbst privat, wird vorher gefragt.
- **Umwandeln:** auf Klick in einen Task oder Canvas-Gedanken. Das Projekt wird dabei gewählt,
  das Original bleibt und merkt sich das Ziel.
- **Optik:** stärker verbundene Gedanken etwas größer, lange nicht besuchte etwas blasser, aber immer lesbar.
- **Markdown-Export:** alle Blätter mit Tags und Verbindungen in einen gewählten Ordner. Ohne
  Geräte-Sync ist das die Sicherung gegen einen Datenverlust.

---

## Technik

### Speicher

Neue Migration in `cli/internal/sqlmigrate/sql/canvas/` (nächste freie Nummer, derzeit 041),
Zugriff über `cli/internal/canvasstore`. Alles in der globalen `canvas.db`.

| Tabelle | Inhalt |
|---|---|
| `idea_sheets` | ID, Revision, Zeitstempel |
| `ideas` | ID, Blatt, Position, Text, Revision, privat, Label, Begriffe, x/y, fixiert, KI-Status, verarbeitete Revision, Versuche, zuletzt besucht, gelöscht am, Zeitstempel |
| `idea_tags` | Gedanke, Tag, Herkunft (`user`, `ai`), entfernt |
| `idea_links` | Paar in fester Reihenfolge und eindeutig, Zustand, Relation, Begründung, Zeitstempel |
| `idea_ai_runs` | Zeitpunkt, Ergebnis, Fehler, für Tageslimit und Einstellungen |

Migration 042 ergänzt `idea_nudges` (Fragen und Richtungen je Textstand) und das zuletzt genutzte Modell je Idee.
Dazu `idea_settings` (eine Zeile: an/aus, Anbieter, Modell, Tageslimit, Hinweis bestätigt).
Alle drei Stufen entstehen in einem Branch, daher eine gemeinsame Migration.
`sync_snapshot.go` zählt seine Tabellen einzeln auf. Die neuen dürfen dort **nicht** auftauchen,
ein Test sichert das ab.

### Backend

- Neues Paket `cli/internal/ideas`: Abgleich, Ähnlichkeit, Prompt, Prüfung, Hintergrundlauf. Fassade in `cli/canvasapi`.
- Der KI-Aufruf folgt dem Muster von `GenerateTitle` (`cli/canvasapi/acp_title.go`):
  `allowsRestrictedChat` prüfen, `TurnPolicy "read"`, nur lesend, Fabrik-MCP aus, Subagenten gesperrt.
  `runReadOnlyACPPrompt` reicht nicht, es setzt diese Sperren nicht alle.
- `StartSession` verlangt eine Board-ID. Ideen haben keine, daher eine feste synthetische ID.
  Zuerst mit Claude und OpenCode prüfen, dass sie ohne echtes Board und ohne Repo-Pfad funktioniert
  und keinen Projektkontext lädt.
- Für die Ähnlichkeit eine Unicode-Zerlegung schreiben. `tokenize` in `scheduler/triage.go`
  zerschneidet Umlaute.
- Nur der Desktop-Host startet den Hintergrundlauf, höchstens einen Aufruf gleichzeitig.
- Gedankentext, Prompts und Antworten kommen nicht ins Log.

### GUI

- `IdeasService` ist wie `QuickReachService` ein rein lokaler Dienst in `gui/app.go`, nicht Teil von
  `coreServices` oder `remoteServiceMap`. Damit sind Ideen über „Share this machine“ gar nicht erreichbar.
  Das Ereignis `ideas:changed` geht über den UI-Hub (`a.ui`), nicht über den geteilten Hub, und trägt nur IDs.
- Neues Feature `gui/frontend/src/features/ideas/`. Screen eintragen in `types/workspace.ts`,
  `app-screen-outlet.tsx`, Header und Hotkey-Katalog.
- Map als DOM/SVG, nicht Sigma: Kapseln mit Text und gestrichelte Linien sind dort direkt möglich
  und zugänglich. Schwenken, Zoomen und Ziehen möglichst aus der Canvas-Ansicht wiederverwenden.
- „Rearrange“ nutzt `graph-layout.worker.ts`. Der Worker braucht dafür ein `fixed`-Feld,
  ForceAtlas2 unterstützt es bereits.
- Farben und Typografie nach `DESIGN.md`.

### Tests

Test zuerst. Schwerpunkte: Absatzabgleich, veraltete Antworten, Obergrenzen, Privat, Ablehnung,
Sync-Ausschluss, Remote-Sperre, Fokus- und Tastaturverhalten. Danach die Gates aus `CLAUDE.md`.

## Annahmen zur Prüfung

Diese Punkte sind Vorschläge, keine Vorgaben des Nutzers:

1. Leerzeile trennt Gedanken, einzelnes `Enter` nicht.
2. Text wird nur im Blatt bearbeitet, nicht direkt im Knoten.
3. Auf der Map öffnet Tippen ein Blatt, dafür pausieren dort die `g …`-Kürzel.
4. Die KI sieht bis zu 80 Gedanken als Kontext, nicht nur die ähnlichsten.
5. KI standardmäßig an, mit einmaligem Hinweis vor dem ersten Senden.
6. Markdown-Export als Sicherung, weil der Geräte-Sync entfällt.

## Dem Umsetzer überlassen

Dateischnitt, genaue Abstände und Farbtöne, Zoomschwellen, Ähnlichkeitsformel, Prompt-Wortlaut,
Darstellung der Verbindungsgriffe. Die Zeitwerte sind Startwerte und liegen als Konstanten an einer Stelle.
