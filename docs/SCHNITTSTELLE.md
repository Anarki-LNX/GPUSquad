# Schnittstelle /api/v1

Verbindlicher Vertrag zwischen Kern und Oberfläche. Wer etwas ändert, ändert zuerst diese Datei. Zeitpunkte sind immer Unix-Sekunden. Fehler kommen immer als `{"error": "schluessel"}`, die Oberfläche übersetzt `error.<schluessel>`. **Status** sagt, ab welcher Etappe es die Adresse gibt.

## Anmeldung (Etappe 1)

| Adresse | Anfrage | Antwort |
|---|---|---|
| `GET /info` | | `{name, version, simulated, setupNeeded, secure, power, user, hidden}`; `hidden` sind die Seiten ausgeschalteter Module, nur mit Anmeldung; `power` heißt, dass sich der Rechner über die Seite neu starten und ausschalten lässt; `user` ist `null` oder `{id, name, role: "admin"\|"user", terminal: bool}` |
| `POST /setup` | `{code, name, password}` | legt den ersten Admin an und meldet ihn an |
| `POST /login` | `{name, password}` | setzt das Anmelde-Cookie |
| `POST /logout` | | beendet die Anmeldung in diesem Browser |
| `POST /users/{id}/account` | | nur Admin, legt das Linux-Konto `ki-NAME` an, Fehler `account_failed`. Geschieht beim Recht für Terminals von selbst |
| `GET /backup` | | nur Admin, `null` oder `{at, ok, size, second, error}` der letzten Nacht |
| `POST /power/{was}` | | nur Admin, `was` ist `reboot` oder `poweroff`, Fehler `power_refused` |
| `GET /users`, `POST /users`, `PATCH /users/{id}`, `DELETE /users/{id}` | `{name, password, role, terminal}` | nur Admin |

Eine Anmeldung bleibt bestehen, auch über Neustarts und Updates. Jeder Besuch verlängert sie, erst nach 400 Tagen ohne Besuch endet sie (länger behalten Browser kein Cookie). Abmelden, geänderte Rechte oder ein neues Passwort beenden sie sofort.

Fehler: `unauthorized` (401), `forbidden` (403), `wrong_login`, `wrong_code`, `too_many_attempts`, `weak_password` (unter 12 Zeichen), `name_taken`, `last_admin`. Mit simuliertem Rechner ist die Anmeldung aus, außer beim Start mit `-login`.

## Zustand (Etappe 1)

`GET /state` und das Ereignis `state` in `GET /events` liefern:

```text
{ source: "simulation" | "real",
  scenario, scenarios,                       nur bei Simulation gefüllt
  machine: { id, name, cpuName, cpuPct, ramTotalMiB, ramUsedMiB, cards: [Card] },
  models:  [Model], loaded: [Loaded], plans: [Plan],
  jobs:    [ { id, kind: "load"|"download"|"benchmark", modelId, title, done, total, unit: "MiB"|"%", shares, error } ] }
```

- `Card`: `{id, name, lost, asleep, link, vramTotalMiB, vramUsedMiB, tempC, powerW, loadPct, voltageV, fanRpm}`. Jeder Wert kann `null` sein. `asleep` heißt: Karte schläft, Werte fehlen deshalb.
- `Model`: `{id, name, quant, license, weightsMiB, tableMiB, contextMiB, ramMiB, layers, installed, ahead, canAhead}`
- `painter`: `{name, needMiB, cards, reserved, blockers}` oder `null`: das Bildmodell, die Karten, die es jetzt nähme, seine feste Karte und die Modelle, von denen eines weichen müsste
- `paint`: `{name, step, steps, shares}` oder `null`: das Bild, das gerade gemalt wird
- `loaded[].working`: das Modell hat zu tun, auch wenn es noch liest und `tokensPerSecond` noch `null` ist
- `Loaded`: `{modelId, shares, tokensPerSecond}`, `Plan`: `{modelId, startCard, verdict, reason, shares, displaces}`

| Adresse | Anfrage |
|---|---|
| `POST /scenario/{id}` | nur bei Simulation |
| `POST /models/{id}/load` | `{startCard, confirm}`, Fehler `needs_confirm`, `does_not_fit`, `busy`, `already_loaded` |
| `POST /models/{id}/unload`, `POST /models/{id}/ask` | Entladen nur durch den, der geladen hat, oder einen Admin, sonst `not_yours` |
| `DELETE /jobs/{id}` | Auftrag abbrechen, ebenso. Einen gescheiterten darf jeder wegklicken |
| `PUT /models/{id}/cards` | `{here}` nur Karten dieses Rechners (Admin), gilt ab dem nächsten Laden |
| `PUT /models/{id}/ahead` | `{tokens}` 0, 1 oder 2 (Admin), nur bei `canAhead`, gilt ab dem nächsten Laden |

## Modelle und Chat (Etappe 2)

| Adresse | Anfrage | Antwort |
|---|---|---|
| `GET /search?q=` | fragt Hugging Face, die Oberfläche sagt das vorher | `[{repo, downloads, license}]` |
| `GET /search/files?repo=` | | `[{file, sizeMiB, tableMiB, verdict, reason}]`, `tableMiB` ist der Teil von `sizeMiB`, der auf der SSD bleiben darf |
| `POST /downloads` | `{repo, file}` | `{jobId}` |
| `DELETE /models/{id}` | löscht die Datei, Oberfläche fragt vorher nach | |
| `POST /models/{id}/benchmark` | | `{jobId}`; Ergebnisse: `GET /benchmarks` → `[{modelId, at, readPerSecond, writePerSecond, cards}]` |
| `GET /chats`, `POST /chats` | `{title}` | `[{id, title, modelId, updatedAt}]` |
| `GET /chats/{id}`, `DELETE /chats/{id}` | | `{id, title, messages: [{role: "user"\|"assistant", text, at, tokensPerSecond}], answering}`; `answering`: es wird gerade eine Antwort geschrieben |
| `POST /chats/{id}/messages` | `{modelId, text, web}`, `web` erlaubt das Internet, für einen Anbieter ist `modelId` `source:<id>`, für ein Team `team:` und eine JSON-Liste: zuerst wer zusammenfasst, dann 2 bis 6 Mitglieder | Strom mit Ereignissen `queue {place}`, `member {index, modelId, name, text, done, error}` bei einem Team, `step {kind: "search"\|"read"\|"calculate", text, links: [{title, url}], bad}` für alles, was nachgeschlagen wurde, `thinking {text}`, `text {text}`, `done {tokensPerSecond}`, `error {error}`. Der Server schreibt weiter, auch wenn der Browser geht. Läuft hier schon eine Antwort: `answering` (409) |
| `GET /chats/{id}/answer` | | derselbe Strom von Anfang an, 404 wenn keine Antwort läuft |
| `POST /chats/{id}/stop` | | hält die Antwort an, der Text bis dahin bleibt |
| `POST /sources/models` | `{kind, url, key}` | `[{id, name}]`: was der Schlüssel nutzen darf, nichts wird gespeichert. Nur Admin |
| `GET /externals` | | je externem Zugang Zustand und Verbrauch: `[{id, kind, name, model, host, running, tokensPerSecond, waitMs, at, error, left, limit, today, month}]`, `today` und `month` (30 Tage) sind `{requests, input, output}` |
| `PUT /pictures/card` | `{card}`, leer: wo gerade frei ist | nur Admin. Sprachmodelle lassen diese Karte frei |
| `GET /pictures` | | `{ready, average, list: [{id, createdAt, state: "queued"\|"working"\|"done"\|"failed", wish, prompt, writer, safety, width, height, error, seconds, place, step, steps, waiting}]}`, nur eigene Bilder |
| `POST /pictures` | `{wish, writer, format: "wide"\|"tall"\|"square"\|"banner", safety, count: 1 bis 4}`; `writer` ist ein Modell wie im Chat oder leer | Fehler `no_painter`, `many_pictures` |
| `DELETE /pictures/{id}`, `GET /pictures/{id}/file` | | löscht oder bricht ab; das Bild als PNG |
| `GET /chatgpt`, `DELETE /chatgpt/{id}` | | eigene ChatGPT-Konten `[{id, email, active}]`; Löschen meldet ab: `{revoked}` |
| `POST /chatgpt/login` | `{id}`, `id` nur zum erneuten Anmelden | `{url}` zum Öffnen im Browser |
| `POST /chatgpt/finish` | `{address}`: die Adresse, bei der der Browser endet | Fehler `chatgpt_address`, `chatgpt_declined` |
| `POST /chatgpt/{id}/test` | | `{ok, error}`, prüft die Anmeldung ohne etwas zu verbrauchen |
| `GET /chatgpt/models` | | `[{id, name}]`, `id` ist als `modelId` im Chat verwendbar |

## Terminals (Etappe 3)

| Adresse | Anfrage | Antwort |
|---|---|---|
| `GET /terminals` | | `[{id, name, color, machine, user, createdAt, viewers, writer, alive, system}]`, `system` heißt mit dem echten Konto, die `id` beginnt dann mit `system-` |
| `POST /terminals` | `{name, color, cols, rows, system?}`, `system` nur für Admins, die am Rechner mit `person-system` freigeschaltet sind | `{id}` |
| `PATCH /terminals/{id}`, `DELETE /terminals/{id}` | `{name, color}` | Löschen beendet das Programm darin |
| `GET /terminals/{id}/ws` | WebSocket | siehe unten |

WebSocket: Binär vom Server ist Ausgabe (zuerst die gespeicherte), binär vom Browser ist Eingabe. Text ist JSON. Vom Browser: `{type: "resize", cols, rows}`, `{type: "take"}`. Vom Server: `{type: "status", writer: bool, viewers, cols, rows}`, `{type: "exit", code}`. Nur wer schreibt, bestimmt die Größe.

## Rechner im Heimnetz (Etappe 7)

PC oder Laptop leihen nur ihre Grafikkarten her, dort läuft der [Kartenhelfer](../cmd/kartenhelfer/README.md). Der Zustand enthält unter `net` die Rechner: `[{id, name, address, online, cards: [Name]}]`. Ihre Karten stehen in `machine.cards` hinter den eigenen, mit `net: true`, `place` (Name des Rechners) und `away` (antwortet nicht).

| Adresse | Anfrage | Wer |
|---|---|---|
| `POST /machines` | `{name, address, code}` | Admin |
| `DELETE /machines/{id}` | Antwort `{revoked}`: Der Code gilt dort nicht mehr. `card_in_use`, solange dort ein Modell liegt | Admin |

`PUT /fans` mit `{card, percent}` (Admin) stellt die Mindestdrehzahl einer Karte, hier oder im Netz: 0 (Automatik), 25, 50, 75 oder 100. Jede Karte nennt `fanSet` (einstellbar), `fanMin` und `fanFailed` (ließ sich nicht setzen, die Karte regelt selbst).

Der Code besteht aus einem Schlüssel und der Prüfsumme des Zertifikats. So erkennt der Server einen untergeschobenen Rechner, bevor er den Schlüssel zeigt. Fällt eine Karte im Netz weg, wird das Modell darauf entladen (`net_card_gone`).

## Module

| Adresse | Anfrage | Antwort |
|---|---|---|
| `GET /modules` | | `[{id, version, license, name, short, data, page, uses, diskMiB, ramMiB, vramMiB, on, ready, parts}]`; `name`, `short` und `data` sind `{de, en}`. Speicher ist `null`, wenn ihn niemand gemessen hat. `ready` heißt eingerichtet und ist `null`, solange das Modul aus ist. Wer kein Admin ist, sieht nur eingeschaltete |
| `PUT /modules/{id}` | `{on, confirm}` | nur Admin. Ist beim Ausschalten noch etwas in Arbeit: `needs_confirm`, erst mit `confirm: true` wird es beendet |

Adressen eines ausgeschalteten Moduls antworten mit `module_off` (404). Das nötige Recht zählt zuerst. `GET /events` schickt am Anfang und nach jeder Änderung das Ereignis `modules` mit derselben Liste wie `hidden`.

## Sprechen (Modul Sprache)

| Adresse | Anfrage | Antwort |
|---|---|---|
| `GET /voice` | | `{ready, state: "asleep"\|"starting"\|"ready", longest}`, startet nichts Schweres |
| `POST /voice/wake` | | startet Zuhören und Stimme im Hintergrund. Fehler `no_speech`, `no_free_card`, `no_memory`, `busy` |
| `POST /voice/hear` | Ton als 16-Bit-Zahlen, 16 kHz, ein Kanal, höchstens 61 Sekunden | `{text}`, leer bei Stille |
| `POST /voice/chats/{id}/sound` | `{lang: "de"\|"en"}` | die laufende, sonst die letzte Antwort als Ton, 16-Bit-Zahlen, 44,1 kHz, während sie entsteht. Bricht die Stimme ab, bricht auch die Verbindung ab |

Gefragt wird wie im Chat mit `POST /chats/{id}/messages`, dazu `spoken: "de"` oder `"en"`: kurze Antwort zum Vorlesen, ohne Werkzeuge und ohne Nachdenken, wo das Modell das kann. Ton wird nie gespeichert. Solange kein eingeschaltetes Modul `mikrofon` nutzt, verbietet die Kopfzeile `Permissions-Policy` das Mikrofon.

## Protokoll (Etappe 1)

`GET /log?before=<id>` → `[{id, at, user, action, target, detail}]`, neueste zuerst, 100 Stück. `action` ist ein Schlüssel, die Oberfläche übersetzt `log.<action>`.

## Projekte (Etappe 5)

Jede Person hat einen Arbeitsbereich mit festen Ordnern (`01_Person` bis `08_Sicherung`). Ein Projekt liegt in `05_Projekte/<id>/` und besteht aus der Akte (`START.md`, `STAND.md`, `ENTSCHEIDUNGEN.md`, `VERLAUF.md`) und dem Ordner `Arbeit` mit eigenem Git. `VERLAUF.md` schreibt nur der Server.

| Adresse | Anfrage | Antwort |
|---|---|---|
| `GET /projects` | | `[{id, name, goal, status: "aktiv"\|"läuft"\|"ruht", short, long, updatedAt, external, runId}]`; `short` ist die Zeile „Kurz“ aus STAND, `long` heißt länger als eine Seite, `external` erlaubt externen Modellen das Mitlesen, `runId` ist der Agent, der gerade arbeitet |
| `POST /projects` | `{name, goal}` | das neue Projekt |
| `PATCH /projects/{id}` | `{status?, external?}` | |
| `GET /projects/{id}/files?path=` | | `[{name, dir, size}]` |
| `GET /projects/{id}/text?path=` | | `{path, text}`, nur Textdateien bis 1 MiB |
| `PUT /projects/{id}/text` | `{path, text, before}` | `before` ist der gelesene Text. Hat sich die Datei inzwischen geändert: `text_changed` |
| `POST /projects/{id}/preview` | | `{address}`, eine geheime Adresse `/preview/…/` für den Ordner `Arbeit`. Gilt eine Stunde und nur, solange die Person angemeldet ist. Seiten laufen dort in einer Sandbox ohne Anmeldung und ohne Netz |
| `GET /projects/{id}/download?path=` | | die Datei, immer als Download, höchstens 50 MiB |
| `GET /projects/{id}/timeline` | | `[{commit, at, who, by, summary, files, akte}]`; `who` (wer wollte es) und `by` (wer hat es gemacht) können `null` sein, das heißt unbekannt. `akte` heißt Änderung an den vier Dateien |
| `GET /projects/{id}/diff/{commit}` | | `{text}` |
| `POST /projects/{id}/undo/{commit}` | | neuer Stand, die Geschichte bleibt |
| `GET /workspace`, `PUT /workspace` | `{path, text, before}` | `[{path, text}]`, die Texte, die zu keinem Projekt gehören |

Ein Auftrag mit `sourceId` an ein Projekt ohne `external` wird mit `local_only` abgelehnt.

## Quellen und Agent (Etappe 6)

| Adresse | Anfrage | Antwort |
|---|---|---|
| `GET /sources`, `POST /sources`, `DELETE /sources/{id}` | `{kind: "openai"\|"anthropic"\|"compatible", name, url, key, model}` | der Schlüssel kommt nie zurück, nur `keyHint` (letzte vier Zeichen) |
| `POST /sources/{id}/test` | | `{ok, error}` |
| `GET /keys`, `POST /keys`, `DELETE /keys/{id}` | `{name}` | Zugang für andere Programme; der ganze Schlüssel kommt genau einmal |
| `GET /projects/{id}/talk?after=` | | Strom mit `entry {id, at, kind, data}` und `state {runId}`. Bleibt offen, `after` ist die letzte bekannte `id` |
| `POST /projects/{id}/talk` | `{text, to: "manager"\|"worker"}` | `{runId}` |
| `POST /projects/{id}/answer` | `{ask, allow}` | gilt für genau eine Aktion |
| `POST /projects/{id}/stop` | | hält die Arbeit an |
| `POST /projects/{id}/probe` | | Austauschprobe: ein Projektmanager antwortet nur aus der Akte |
| `POST /projects/{id}/fresh` | | neues Gespräch, das alte bleibt lesbar |
| `GET /roles` | | `{projekt: {manager, worker, reviewer}}`, `""` gilt für alle Projekte |
| `PUT /roles` | `{project, role, brain}` | `brain`: `model:ID`, `source:ID`, `none` (nur Prüfer) oder leer für die Voreinstellung |

Unter `/v1/chat/completions` und `/v1/models` gibt es zusätzlich die übliche OpenAI-Form, nur mit einem Schlüssel aus `/keys`.
