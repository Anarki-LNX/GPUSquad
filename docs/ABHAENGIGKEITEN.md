# Abhängigkeiten

Jedes Paket wird vor der Aufnahme geprüft. `go run ./tools/check` vergleicht diese Liste mit den installierten Paketen und kontrolliert auch die Lizenzen aller mitgezogenen Pakete.

## Im Kern (Go)

| Paket | Version | Lizenz | Zweck |
|---|---|---|---|
| `modernc.org/sqlite` | v1.64.0 | BSD-3-Clause | Datenbank ohne C-Übersetzer |
| `golang.org/x/crypto` | v0.62.0 | BSD-3-Clause | Argon2id für Passwörter |
| `golang.org/x/sys` | v0.51.0 | BSD-3-Clause | Linux-Aufrufe für Terminals |
| `golang.org/x/net` | v0.65.0 | BSD-3-Clause | Webseiten als Text lesen |
| `github.com/creack/pty` | v1.1.24 | MIT | echte Terminals |
| `github.com/coder/websocket` | v1.8.17 | ISC | Verbindung für Terminals |

Mitgezogen von SQLite: `modernc.org/libc`, `mathutil`, `memory` (BSD-3-Clause), `github.com/dustin/go-humanize`, `github.com/mattn/go-isatty`, `github.com/ncruces/go-strftime` (MIT), `github.com/google/uuid`, `github.com/remyoudompheng/bigfft` (BSD-3-Clause).

Außerhalb des Programms werden benutzt: `llama-server` (MIT), `git` (GPL-2.0), `bubblewrap` (LGPL-2.0-or-later), auf Wunsch SearXNG als eigener Dienst für die Suche (AGPL-3.0), `vulkaninfo` (Apache-2.0). Zum Modul Sprache gehören sherpa-onnx 2.0.4 (Apache-2.0), Parakeet TDT 0.6B v3 von NVIDIA (CC-BY-4.0) und ZONOS3-Mini von Zyphra (Apache-2.0), siehe [modul.json](../internal/module/sprache/modul.json).

## In der Oberfläche enthalten

| Paket | Version | Lizenz | Zweck |
|---|---|---|---|
| `react` | 19.3.1 | MIT | Oberfläche |
| `react-dom` | 19.3.1 | MIT | Oberfläche |
| `dockview-react` | 8.11.1 | MIT | andockbare Fenster |
| `@xterm/xterm` | 6.0.0 | MIT | Terminal-Anzeige |
| `@xterm/addon-fit` | 0.11.0 | MIT | Terminal passt sich der Größe an |
| `@xterm/addon-webgl` | 0.19.0 | MIT | schnelles Zeichnen im Terminal |
| `uplot` | 1.6.32 | MIT | Verlaufskurven |
| `cmdk` | 1.1.1 | MIT | Befehlssuche, auch Grundlage in shadcn/ui |
| `@fontsource-variable/mona-sans` | 6.0.1 | OFL-1.1 | Schrift, eine Datei für alle Breiten und Stärken |
| `@fontsource/jetbrains-mono` | 6.0.1 | OFL-1.1 | Schrift im Terminal |

## Nur zum Bauen und Testen

| Paket | Version | Lizenz | Zweck |
|---|---|---|---|
| `typescript` | 7.1.2 | Apache-2.0 | Prüfung der Typen |
| `vite` | 8.4.6 | MIT | Bauen |
| `@vitejs/plugin-react` | 6.4.0 | MIT | React in Vite |
| `vitest` | 5.1.2 | MIT | Tests |
| `@types/react` | 19.3.4 | MIT | Typen |
| `@types/react-dom` | 19.3.0 | MIT | Typen |
| `@types/node` | 26.6.12 | MIT | Typen für Tests |
