<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/bilder/kopf-dunkel.svg">
    <source media="(prefers-color-scheme: light)" srcset="docs/bilder/kopf-hell.svg">
    <img alt="GPUSquad" src="docs/bilder/kopf-hell.svg" width="820">
  </picture>
</p>

# GPUSquad

**Deutsch** · [English](README.en.md)

**Mach aus einem Linux-Rechner mit mehreren Grafikkarten deinen eigenen KI-Server.** Auch alte Karten aus dem Mining rechnen mit, und auf Wunsch die Karte in deinem PC oder Laptop.

GPUSquad ist eine Weboberfläche mit einem kleinen Server dahinter. Du siehst deine Karten, ziehst ein Sprachmodell darauf und fängst an zu schreiben. Entstanden ist das Ganze auf einem ausgemusterten Mining-Rig mit Radeon-Karten vom Typ RX 570 (je 8 GB Speicher).

> **Stand: 0.1.0, in Erprobung.** Das Programm läuft bisher auf einem einzigen Server. Rechne mit Fehlern, mach Sicherungen und stell es nicht ins Internet. Befehl, Dienste und Ordner heißen vorerst noch `kiserver`, das war der alte Name.

| Orbit Dunkel, die Karten als Chips | Sprechen | Am Handy |
|---|---|---|
| ![Übersicht im Theme Orbit Dunkel](docs/bilder/uebersicht.webp) | ![Seite zum Sprechen](docs/bilder/sprechen.webp) | ![Übersicht am Handy](docs/bilder/handy.webp) |

Die Bilder zeigen Beispieldaten. Fünf weitere Themes sind dabei, hell und dunkel.

## Für wen ist das?

- Du hast alte Grafikkarten übrig und willst wissen, was sie mit KI noch können.
- Du möchtest, dass deine Gespräche zu Hause bleiben.
- Mehrere Leute im Haushalt sollen denselben Server nutzen, jeder mit eigenem Konto.
- Du bastelst gern und kommst mit einem Linux-Terminal zurecht.

Weniger gut passt es, wenn du eine fertige Lösung ohne Basteln suchst, nur Windows oder macOS benutzt oder viele Menschen gleichzeitig bedienen willst.

## Was es kann

| Bereich | Was du bekommst |
|---|---|
| **Übersicht** | Alle Karten mit Temperatur, Leistung, Lüfter, Speicher und Token pro Sekunde. Ein Token ist ein Wortstück, meist etwas kürzer als ein Wort |
| **Modelle** | Suchen und herunterladen von Hugging Face, auf die Karten verteilen, Tempo messen. Vor dem Laden steht da, ob das Modell passt |
| **Karten aus dem Heimnetz** | PC oder Laptop leihen ihre Karte her. Die Modelldateien bleiben auf dem Server |
| **Chat** | Gespräche je Person. Das Modell kann im Internet suchen, Seiten lesen und genau rechnen, wenn du es erlaubst |
| **Team** | Zwei bis sechs Modelle beantworten dieselbe Frage, eines fasst zusammen |
| **Bilder** | Bilder malen mit Z-Image Turbo, mit Warteschlange. Jeder sieht nur seine eigenen |
| **Sprechen** | Klicken, einen Satz sagen, die Antwort hören. Als Modul zum Nachinstallieren, noch in Erprobung |
| **Projekte** | Ein Projektmanager, ein Arbeiter und ein Prüfer, alle drei Sprachmodelle, arbeiten in einem abgeschotteten Bereich an deinem Projekt |
| **Terminals** | Linux-Terminals im Browser, die weiterlaufen, wenn du den Browser schließt |
| **Lüfter** | Mindestdrehzahl je Karte, soweit Karte und Treiber es zulassen |
| **Andere Programme** | Schnittstelle in der üblichen OpenAI-Form, mit eigenem Schlüssel je Programm |
| **Externe Modelle** | OpenAI, Anthropic und Anbieter mit OpenAI-Schnittstelle, wenn du sie selbst einträgst |

Die Oberfläche gibt es auf Deutsch und Englisch. Die Befehle im Terminal und die Regeln der Agenten sind zurzeit nur deutsch.

## Welche Hardware?

Du brauchst einen Rechner mit Linux und systemd sowie Karten, die über Vulkan ansprechbar sind. Vulkan ist eine Schnittstelle, über die Programme auf Grafikkarten rechnen.

| Karte | Stand |
|---|---|
| AMD RX 570 mit 8 GB, vier Stück im Server | läuft, darauf ist das Projekt entstanden |
| AMD RX 7800 XT, über das Heimnetz | läuft |
| Nvidia RTX 5070 Ti im Laptop mit 12 GB, über das Heimnetz | läuft |
| Andere AMD-Karten mit Vulkan | sollte gehen, ungeprüft |
| Nvidia-Karten direkt im Server | vorgesehen, ungeprüft |
| Intel-Karten | ungeprüft, die Oberfläche zeigt sie nicht an |
| Keine Grafikkarte | kleine Modelle auf dem Prozessor, langsam |

Unser Server hat einen älteren Prozessor mit vier Kernen und 16 GB Arbeitsspeicher. Jede Karte hängt nur an einer einzelnen PCIe-Leitung. Bei Modellen mit einer großen Nachschlagetabelle ist der Arbeitsspeicher schnell knapp. Mehr steht unter [Hardware](docs/de/hardware.md).

## Schnellstart ohne Grafikkarte

So siehst du dir die Oberfläche an, ohne etwas einzurichten. Alle Karten und Werte sind dabei erfunden. Du brauchst Go 1.27 und Node 26.

```bash
git clone https://github.com/Anarki-LNX/GPUSquad.git gpusquad
cd gpusquad
go run ./tools/check
./bin/kiserver -simulate five
```

Der dritte Befehl lädt die Bausteine der Oberfläche, führt alle Tests aus und baut die Programme. Öffne danach <http://localhost:8090>.

## Installation mit einer Zeile

Geht, sobald es die erste Veröffentlichung gibt. **Bisher nur mit nachgestellten Systemen geprüft, noch nicht auf einem frischen Rechner.**

```bash
curl -fsSL https://github.com/Anarki-LNX/GPUSquad/releases/latest/download/install.sh | bash
```

Für Arch/CachyOS, Debian, Ubuntu, Fedora und openSUSE mit einer AMD- oder Nvidia-Karte und laufendem Vulkan-Treiber. Das Skript zeigt erst, was es tun wird, und fragt einmal. Derselbe Befehl aktualisiert. Vorher lesen, Schalter und Rückweg: [Installer](docs/INSTALLER.md).

## Installation von Hand

Ausführlich, mit Paketnamen und Firewall: [Installation Schritt für Schritt](docs/de/installation.md).

1. GPUSquad bauen, wie im Schnellstart.
2. Den Motor bauen. Das ist [llama.cpp](https://github.com/ggml-org/llama.cpp), das Programm, das die Modelle ausführt. Es liegt hier nicht bei.
3. Beides einrichten:

```bash
sudo ./bin/kiserver install
sudo kiserver engine-add ORDNER_MIT_LLAMA_SERVER
```

4. Im Browser `http://192.168.1.50:8090` öffnen, mit der Adresse deines Servers. Dort steht, wie dein Gerät dem Zertifikat vertraut. Danach geht es verschlüsselt auf Port 8443 weiter.
5. Mit dem Einrichtungscode das erste Konto anlegen:

```bash
sudo journalctl -u kiserver | grep -i code
```

| System | Stand |
|---|---|
| CachyOS (Arch) | läuft auf unserem Server |
| Debian 13 | Programm startet, Installation ungeprüft |
| Fedora 45 | Programm startet, Installation ungeprüft |
| Andere | ungeprüft |

## Update und Rückweg

```bash
sudo ./bin/kiserver install      # aus dem neu gebauten Ordner
sudo kiserver rollback           # zurück zur Version davor
```

Ein Update sichert vorher die Datenbank und die alten Dienste. Geladene Modelle laufen weiter, solange sich der Rechenteil nicht ändert. Müsste eines entladen werden, fragt das Programm vorher. Antwortet die neue Version nicht, kommt die alte von selbst zurück.

Bei `rollback` gehen Chats und Einstellungen seit dem Update verloren. **Updates sind auf dem Server oft gelaufen. Den Rückweg und das Zurückspielen einer Sicherung haben wir in der heutigen Fassung dort noch nie gebraucht und nicht im Ernstfall geprüft.** Kopiere deine Sicherungen deshalb auch auf ein anderes Gerät.

## Karten von PC und Laptop mitnutzen

Auf dem anderen Rechner läuft nur der kleine **Kartenhelfer**. Er zeigt dem Server die Karte und lässt ihn darauf rechnen. Die Verbindung ist verschlüsselt und braucht einen Code. Nimm ein Netzwerkkabel, WLAN ist zu langsam.

In der Oberfläche trägst du Adresse und Code unter **Modelle, Extern, Rechner im Heimnetz** ein. Die Schritte stehen unter [Kartenhelfer](docs/de/kartenhelfer.md).

## Sicherheit in Kürze

- Gedacht für das Heimnetz, **nicht für das offene Internet**. Eine Prüfung durch eine Sicherheitsfirma gab es nicht.
- Die Verbindung zum Browser ist verschlüsselt, mit einem Zertifikat vom eigenen Server.
- Server, Motor, Bildprogramm, Netzkarten und Lüfter sind getrennte Dienste mit wenig Rechten. Motor und Bildprogramm haben kein Netz.
- Agenten arbeiten in einem abgeschotteten Kasten. Netz bekommt ein Befehl nur nach deinem Ja. **Er erreicht dann auch Geräte in deinem Heimnetz.**
- Der Chat wechselt nie von selbst zu einem externen Modell.

Mehr unter [Benutzer und Sicherheit](docs/de/benutzer-und-sicherheit.md). Eine Lücke gefunden? Bitte nicht öffentlich melden, sondern so wie in [SECURITY.md](SECURITY.md) beschrieben.

## Messwerte

Alles am 29. und 30.12.2026 auf **einem einzigen Server** gemessen, meist mit nur einem bis vier Läufen. Das zeigt eine Richtung und ist kein sauberer Vergleich. Der Server hat vier RX 570 mit 8 GB an je einer PCIe-Leitung. „Netz“ heißt: über ein Kabel mit 1 Gbit/s. Gemessen ist das Schreiben im Chat, wenn nichts anderes dasteht.

**Mit unverändertem llama.cpp (Quellstand 0376b39):**

| Modell und Fassung | Karten | Gespräch (Token) | Schreiben (Token/s) |
|---|---|---|---|
| Llama 3.2 3B, Q4_K_M | eine RX 570, direkt in llama.cpp, fünf Läufe | | 60 |
| Qwen4 35B-A3B, UD-Q4_K_M | vier RX 570 | nicht notiert | 20,7 |
| Qwen4 35B-A3B, UD-Q4_K_M | RX 7800 XT (Netz), zwei RX 570 | 32.768 | 26,9 und 27,0 |
| Qwen4 35B-A3B, UD-Q4_K_M | RX 7800 XT und RTX 5070 Ti (Netz), letzter Schritt auf einer RX 570 | 65.536 | 44,7 |
| NemoChonk 95B-A7B, UD-Q2_K_XL | RX 7800 XT und RTX 5070 Ti (Netz), drei RX 570 | 65.536 | 24,6 |
| Inkling 2 Mini, UD-Q4_K_XL | RX 7800 XT und RTX 5070 Ti (Netz), letzter Schritt auf einer RX 570 | 16.384 | 27,5 und 27,9 |

**Mit einem veränderten Motor, nur die vier RX 570:** Qwen4 35B-A3B, UD-Q4_K_M, Gespräch 16.384 Token, llama.cpp b13494 mit dem Umbau Rosetta-Valight. Drei kurze Aufgaben ohne Zufall (Temperatur 0), Wert in der Mitte.

| Einstellung | Schreiben (Token/s) |
|---|---|
| Umgebautes Programm, alle Schalter aus | 26,1 |
| dazu Vorausraten (1 Token) und Wortauswahl auf der Karte | 35,3 |
| dazu die Beschleunigungen von Valight | 41,7 und 42,7 |

Im Chat von GPUSquad waren es mit Vorausraten und einer kleinen eigenen Änderung am Motor meist 38 bis 47 Token/s.

**Die Beschleunigung ist nicht unsere Arbeit.** Sie stammt aus [Rosetta-Valight](https://github.com/yuyoi/Rosetta-Valight) von yuyoi (MIT-Lizenz). Unser fertiger Motor-Ordner und unsere kleine Änderung daran liegen nicht in diesem Repo. Wie du dir selbst einen baust, steht unter [Modelle](docs/de/modelle.md#schnellerer-motor-für-alte-karten).

**Bilder:** Z-Image Turbo (Q6_K) auf zwei RX 570, acht Schritte, je ein Bild: 1024 × 1024 in 226 Sekunden, 1280 × 720 in 194 Sekunden, höchstens 79 °C.

Das Tempo sagt nichts über die Güte der Antworten. Messwerte der Oberfläche stehen unter [docs/MESSWERTE.md](docs/MESSWERTE.md).

## Grenzen und bekannte Fehler

- **Umgebauter Motor mit Netzkarten:** Der Schalter `LLAMA_SCHED2` brachte Qwen4 zum Absturz, sobald Karten aus dem Heimnetz ohne Vorausraten mitrechneten. Lass ihn dann weg. Ohne ihn lief ein langer Lauf mit einer RX 7800 XT im Netz sauber, mehr ist nicht erprobt.
- **Vorausraten geht nicht über das Netz.** Im Versuch waren es nur 2,1 Token/s. GPUSquad sperrt es, solange Netzkarten mithelfen dürfen.
- **Agenten und Heimnetz:** Ein erlaubter Befehl mit Netz ist nicht auf das Internet beschränkt.
- **Höchstens acht Karten** anderer Rechner gleichzeitig.
- **Keine Dateien im Chat.** Fotos, PDF und Word-Dateien kannst du nicht anhängen.
- **Kaum erprobt:** Dauerbetrieb, mehrere Personen gleichzeitig, externe Anbieter, die Anmeldung mit einem ChatGPT-Abo, das eigene Konto für den Kartenhelfer.
- **Keine Pakete für Paketverwaltungen.** Es gibt das Installationsskript oder den Bau von Hand.

Hilfe bei Problemen: [Fehlerhilfe](docs/de/fehlerhilfe.md) und [Häufige Fragen](docs/de/haeufige-fragen.md).

## Fahrplan

Ohne Termine und ohne Versprechen:

- Befehl, Dienste und Ordner auf den neuen Namen umstellen
- Agenten vom Heimnetz trennen
- Skills: Modelle schreiben sich Anleitungen, prüfen sie und nutzen sie wieder
- Dateien im Chat anhängen
- Plugins, Themes ohne neues Bauen, Pakete für Arch, Debian und Fedora

Weitere Einfälle sammeln wir in [docs/IDEEN.md](docs/IDEEN.md).

## Anleitungen

- [Installation](docs/de/installation.md)
- [Hardware für alte Mining-Karten](docs/de/hardware.md)
- [Modelle und Verteilung](docs/de/modelle.md)
- [Kartenhelfer für PC und Laptop](docs/de/kartenhelfer.md)
- [Benutzer und Sicherheit](docs/de/benutzer-und-sicherheit.md)
- [Projekte und Agenten](docs/de/projekte.md)
- [Bilder](docs/de/bilder.md)
- [Sprechen](docs/de/sprache.md)
- [Fehlerhilfe](docs/de/fehlerhilfe.md)
- [Häufige Fragen](docs/de/haeufige-fragen.md)

**Für Entwickler:** [Architektur](ARCHITEKTUR.md), [Wo ändere ich was?](docs/WO-AENDERE-ICH-WAS.md), [Schnittstelle](docs/SCHNITTSTELLE.md), [Entscheidungen](docs/ENTSCHEIDUNGEN/README.md), [Abhängigkeiten](docs/ABHAENGIGKEITEN.md), [Theme bauen](docs/THEME-BAUEN.md), [Plugin bauen](docs/PLUGIN-BAUEN.md), [Änderungen](CHANGELOG.md)

## Mitmachen

Am meisten helfen Berichte von anderer Hardware: Was läuft, was nicht, mit welcher Karte und welchem System? Wie das geht, steht in [CONTRIBUTING.md](CONTRIBUTING.md).

## Lizenz

**Offen für alle, auch zum Geldverdienen.** Du darfst GPUSquad nutzen, ändern, weitergeben und verkaufen. Dafür gilt:

- **Nenne die Herkunft.** Gibst du es weiter oder bietest eine geänderte Fassung über ein Netz an, muss „Based on GPUSquad by Anarki-LNX“ mit dem Link sichtbar bleiben.
- **Bleib offen.** Deine Änderungen müssen dann unter derselben Lizenz im Quelltext verfügbar sein.

Genau steht es in der Lizenz [AGPL-3.0](LICENSE) und in [NOTICE.md](NOTICE.md). Modelle haben eigene Lizenzen, sie stehen in der Oberfläche neben dem Modell, soweit bekannt.

## Dank

GPUSquad steht auf der Arbeit anderer:

- [llama.cpp](https://github.com/ggml-org/llama.cpp) führt die Sprachmodelle aus und kann Karten anderer Rechner einbinden
- [stable-diffusion.cpp](https://github.com/leejet/stable-diffusion.cpp) malt die Bilder
- [sherpa-onnx](https://github.com/k2-fsa/sherpa-onnx) und Parakeet von NVIDIA hören zu, ZONOS3-Mini von Zyphra spricht
- [Rosetta-Valight](https://github.com/yuyoi/Rosetta-Valight) von yuyoi macht alte Radeon-Karten deutlich schneller
- [SearXNG](https://github.com/searxng/searxng) sucht im Internet
- [bubblewrap](https://github.com/containers/bubblewrap) sperrt die Agenten in ihren Kasten
- [Mesa](https://www.mesa3d.org) mit seinem Vulkan-Treiber für AMD-Karten
- Go, [SQLite in Go](https://gitlab.com/cznic/sqlite), [React](https://react.dev), [xterm.js](https://xtermjs.org), [Dockview](https://dockview.dev), [uPlot](https://github.com/leeoniya/uPlot), [cmdk](https://github.com/pacocoursey/cmdk) sowie die Schriften Mona Sans und JetBrains Mono

Alle eingebauten Pakete mit Version und Lizenz stehen unter [Abhängigkeiten](docs/ABHAENGIGKEITEN.md).
