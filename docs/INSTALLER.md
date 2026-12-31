# Installation mit einer Zeile

[English version below](#english)

```bash
curl -fsSL https://github.com/Anarki-LNX/GPUSquad/releases/latest/download/install.sh | bash
```

Der gleiche Befehl aktualisiert später. **Stand:** Es gibt noch keine Veröffentlichung, bis dahin meldet das Skript genau das und ändert nichts. Erprobt ist es mit nachgestellten Systemen, noch nicht auf einem frischen echten Rechner.

## Erst lesen, dann ausführen

```bash
curl -fsSLO https://github.com/Anarki-LNX/GPUSquad/releases/latest/download/install.sh
less install.sh
bash install.sh --dry-run
bash install.sh
```

`--dry-run` zeigt, was geschehen würde, und ändert nichts. Fang beim Lesen unten bei `main` an, dort stehen alle Schritte in ihrer Reihenfolge.

## Was gebraucht wird

- Arch/CachyOS, Debian ab 12, Ubuntu ab 24.04, Fedora oder openSUSE auf x86_64
- systemd ab 250. Ubuntu 22.04 hat 249 und geht deshalb nicht
- eine Grafikkarte von AMD oder Nvidia, deren Vulkan-Treiber schon läuft
- 2 GB Arbeitsspeicher, besser 16, und Platz für Modelle

## Was der Reihe nach geschieht

1. **Ansehen:** System, Platz, Arbeitsspeicher, Karten, Vulkan. Geht etwas nicht, steht der Grund da und es passiert nichts.
2. **Plan zeigen und einmal fragen.**
3. **Laden und prüfen**, alles nach `/var/tmp` oder `~/.cache`. Erst wenn jede Prüfsumme stimmt, wird etwas geändert.
4. **Fehlende Pakete** des Systems: `git`, `bubblewrap`, `vulkan-tools` und Bibliotheken für den Motor.
5. **`kiserver install`** richtet Konten, Ordner und Dienste ein. Ein Update, das nicht antwortet, nimmt es selbst zurück. Scheitert eine erste Installation, entfernt das Skript sie wieder.
6. **`kiserver engine-add`** übernimmt den Motor. Einen Motor, den du selbst eingerichtet hast, fasst das Skript nicht an.

Vor jedem Schritt mit `sudo` steht der ganze Befehl auf dem Bildschirm. Treiber, Kernel, Takt, BIOS, Firewall und Router ändert das Skript nie. Für eine laufende ufw oder firewalld zeigt es am Ende den passenden Befehl.

| Schalter | Wirkung |
|---|---|
| `--dry-run` | nur zeigen |
| `--yes` | nicht fragen, auch nicht vor dem Entladen von Modellen bei einem Update. Löscht nie Daten |
| `--version 0.1.0` | eine bestimmte Version |
| `--ohne-motor` | llama.cpp nicht einrichten |
| `--motor-bauen` | llama.cpp aus dem Quelltext bauen, falls das fertige Paket nicht passt. Braucht 3 GB Platz |
| `--mit-suche` | auch die Suche im Internet einrichten |
| `--uninstall` | entfernen |

Mit Schaltern in einer Zeile: `curl … | bash -s -- --dry-run`

## Sicherheit, ehrlich

- **Prüfsummen von GPUSquad** liegen neben den Programmen auf GitHub. Sie schützen vor beschädigten, abgerissenen oder vermischten Downloads. Sie schützen **nicht**, wenn jemand das GitHub-Konto übernimmt: Der könnte Programm, Prüfsumme und dieses Skript zugleich austauschen.
- **Die Prüfsumme des Motors** steht fest im Skript. Wird das Paket bei llama.cpp später ausgetauscht, bricht die Installation ab. Vor einem Fehler, der schon in dieser Fassung steckt, schützt sie nicht.
- **Herkunftsnachweis:** Sobald das Repo öffentlich ist, bestätigt GitHub zu jeder Datei, aus welchem Quellstand und Ablauf sie stammt. Prüfen geht mit dem Programm `gh`: `gh attestation verify kiserver-0.1.0-linux-amd64.tar.gz --repo Anarki-LNX/GPUSquad`. Das Skript prüft das nicht selbst, weil `gh` dafür installiert und angemeldet sein müsste.
- Wer schon Programme unter deinem Konto ausführen kann, könnte die geprüften Dateien vor dem Schritt mit `sudo` austauschen. Dagegen hilft kein Installationsskript.
- `--mit-suche` lädt SearXNG in einem festen Stand, seine Python-Bausteine kommen von PyPI ohne eigene Prüfsumme.
- Der Server lauscht danach auf allen Netzwerkanschlüssen des Rechners. Er ist für das Heimnetz gedacht, nicht für einen Rechner mit öffentlicher Adresse ohne Firewall.

## Der Motor

llama.cpp **b13494** (Commit `22089e2`), Paket [llama-b13494-bin-ubuntu-vulkan-x64.tar.gz](https://github.com/ggml-org/llama.cpp/releases/tag/b13494). Es ist unter Ubuntu 22.04 gebaut und braucht glibc 2.34, GLIBCXX 3.4.30, OpenSSL 3, libgomp und den Vulkan-Lader. Neue Systeme mit OpenSSL 4 (Arch, Fedora 45) bekommen OpenSSL 3 als Zusatzpaket daneben.

Das Paket enthält RPC und `ggml-rpc-server`, Protokoll 12.0.0. Wer Karten anderer Rechner mitnutzt, nimmt dort dieselbe Fassung. Beschleunigungen aus einem selbst gebauten Motor (`schalter.txt`) sind nicht darin.

**Fassung wechseln:** die vier Zeilen `ENGINE_VERSION`, `ENGINE_COMMIT`, `ENGINE_FILE` und `ENGINE_SHA256` in [install.sh](../install.sh) zusammen ändern. Die Prüfsumme zeigt GitHub bei der Datei an, zur Sicherheit selbst nachrechnen. Vorher auf echten Karten testen.

## Rückweg

- **Vorige Version:** `sudo /usr/local/bin/kiserver rollback`
- **Entfernen:** `curl … | bash -s -- --uninstall`. Modelle, Projekte, Sicherungen und Chats bleiben. Alles löscht es nur, wenn du auf die Frage hin `ALLES LÖSCHEN` tippst.
- Pakete des Systems und die Dienst-Konten bleiben. Ältere Motoren liegen weiter in `/srv/kiserver/motoren` und dürfen weg, außer dem, auf den `aktuell` zeigt.

## Veröffentlichen

1. `Version` in [brand.go](../internal/brand/brand.go) und [CHANGELOG](../CHANGELOG.md) anpassen.
2. Tag wie `v0.1.0` hochladen. [release.yml](../.github/workflows/release.yml) prüft, baut, startet das Programm ohne Quellordner und legt einen **Entwurf** an.
3. Entwurf ansehen und veröffentlichen, **nicht** als Vorabversion markieren: `latest` überspringt Vorabversionen, dann findet der Einzeiler nichts.

Lokal bauen: `go run ./tools/check`, danach `go run ./tools/release`. Mit `GPUSQUAD_QUELLE=file:///ORDNER` nimmt das Skript die Dateien aus einem eigenen Ordner, erlaubt sind nur `https://` und `file:///`. Darin muss auch das Paket des Motors liegen.

## English

```bash
curl -fsSL https://github.com/Anarki-LNX/GPUSquad/releases/latest/download/install.sh | bash
```

The same command updates later. **Status:** nothing is published yet, until then the script says so and changes nothing. It is tested with invented systems, not yet on a fresh real computer.

**Read it first:** download it with `curl -fsSLO`, open it, then `bash install.sh --dry-run`. Start reading at `main` near the end.

**Needs:** Arch/CachyOS, Debian 12, Ubuntu 24.04, Fedora or openSUSE on x86_64, systemd 250, an AMD or Nvidia card whose Vulkan driver already works.

**What it does:** looks at the system, shows a plan, asks once, loads and checks everything, installs missing system packages, then runs `kiserver install` and `kiserver engine-add`. Every command with `sudo` is shown first. It never changes drivers, kernel, clocks, BIOS, firewall or router. Messages of the program itself are in German.

**Options:** `--dry-run`, `--yes`, `--version X`, `--without-engine`, `--build-engine`, `--with-search`, `--uninstall`.

**Security:** The checksums of GPUSquad lie beside the programs on GitHub. They protect against damaged or mixed downloads, **not** against somebody who takes over the GitHub account. The checksum of the engine (llama.cpp b13494, official Vulkan package) is fixed in the script. Once the repository is public, `gh attestation verify FILE --repo Anarki-LNX/GPUSquad` shows which source a file was built from. The server is meant for a home network, not for a computer with a public address and no firewall.

**Going back:** `sudo /usr/local/bin/kiserver rollback` returns to the previous version. `--uninstall` keeps models, projects and chats unless you type `DELETE EVERYTHING`.
