# Installation Schritt für Schritt

[Zurück zur Übersicht](../../README.md) · [English](../en/installation.md)

Du baust zwei Dinge: **GPUSquad** selbst und den **Motor**. Der Motor ist llama.cpp, das Programm, das die Sprachmodelle ausführt. Danach richtet ein Befehl alles als Dienste ein.

Befehl, Dienste und Ordner heißen vorerst noch `kiserver`.

## Was ist geprüft?

| System | Stand |
|---|---|
| CachyOS (Arch) | läuft so auf unserem Server |
| Debian 13 | das Programm startet, der Rest dieser Anleitung ist dort **ungeprüft** |
| Fedora 45 | das Programm startet, der Rest dieser Anleitung ist dort **ungeprüft** |

Die Paketlisten unten haben wir zusammengestellt, aber auf keinem frisch installierten System von Anfang bis Ende nachgeprüft. Fehlt etwas, melde es bitte.

Pflicht ist systemd. Ohne systemd bricht die Installation ab.

## 1. Pakete installieren

**CachyOS und Arch:**

```bash
sudo pacman -S --needed base-devel git go nodejs npm cmake ninja shaderc \
  vulkan-headers spirv-headers vulkan-icd-loader vulkan-tools vulkan-radeon \
  bubblewrap polkit python
```

**Debian 13 (ungeprüft):**

```bash
sudo apt install build-essential git cmake ninja-build libvulkan-dev glslc spirv-headers \
  mesa-vulkan-drivers vulkan-tools bubblewrap polkitd python3 python3-venv curl openssl
```

**Fedora 45 (ungeprüft):**

```bash
sudo dnf install gcc-c++ git cmake ninja-build vulkan-loader-devel vulkan-headers glslc \
  spirv-headers-devel mesa-vulkan-drivers vulkan-tools bubblewrap polkit python3 curl openssl
```

GPUSquad verlangt **Go 1.27** und wird mit **Node 26** gebaut. Prüfe das mit `go version` und `node --version`. Ist die Fassung deiner Distribution älter, hol dir beides von [go.dev](https://go.dev/dl/) und [nodejs.org](https://nodejs.org). Für eine Nvidia-Karte brauchst du außerdem den Treiber von Nvidia.

Wofür die wichtigsten Pakete da sind:

- `vulkan-tools` enthält `vulkaninfo`. Damit findet der Motor die richtige Reihenfolge der Karten.
- `bubblewrap` baut den Kasten für Projekte und Agenten. Ohne ihn gibt es keine Projekte.
- `polkit` erlaubt der Oberfläche genau zwei Dinge: den Rechner neu starten oder ausschalten und Linux-Konten für neue Personen anlegen.

## 2. Karten prüfen

```bash
vulkaninfo --summary
```

Jede Karte muss als `deviceName` auftauchen. Fehlt eine, hilft dir auch GPUSquad nicht weiter. Lies dann zuerst [Hardware](hardware.md).

## 3. GPUSquad bauen

Mit deinem normalen Konto, nicht als root:

```bash
git clone https://github.com/Anarki-LNX/GPUSquad.git gpusquad
cd gpusquad
go run ./tools/check
```

Der letzte Befehl lädt die Bausteine der Oberfläche, führt alle Tests aus und baut die Programme nach `bin/`. Am Ende steht „Alles in Ordnung“.

Zum Ansehen mit erfundenen Karten:

```bash
./bin/kiserver -simulate five
```

Zum Ausprobieren mit deinen echten Karten, ohne etwas zu installieren:

```bash
./bin/kiserver -engine PFAD_ZU/llama-server
```

Beides öffnest du unter <http://localhost:8090>. Ohne Installation laufen alle Teile unter deinem eigenen Konto. Das ist zum Testen gedacht, nicht für mehrere Personen.

## 4. Den Motor bauen

Auf unserem Server lief llama.cpp mit Quellstand `0376b39` in allen Betriebsarten, auch mit Karten aus dem Heimnetz. Neuere Fassungen können gehen, sind aber ungeprüft. Sehr alte Fassungen gehen nicht, weil GPUSquad mehrere Modelle über einen einzigen `llama-server` verwaltet.

```bash
git clone https://github.com/ggml-org/llama.cpp
cd llama.cpp
git checkout 0376b39
cmake -B build -G Ninja -DCMAKE_BUILD_TYPE=Release -DGGML_VULKAN=ON -DGGML_RPC=ON
cmake --build build
```

`GGML_VULKAN` schaltet das Rechnen auf den Karten ein. `GGML_RPC` brauchst du nur, wenn [PC oder Laptop mitrechnen](kartenhelfer.md) sollen. Es schadet sonst nicht.

Mit alten AMD-Karten lohnt sich später vielleicht ein [schnellerer Motor](modelle.md#schnellerer-motor-für-alte-karten). Fang trotzdem mit diesem hier an. So weißt du, dass der Rest stimmt.

## 5. Einrichten

Im Ordner von GPUSquad:

```bash
sudo ./bin/kiserver install
sudo kiserver engine-add PFAD_ZU/llama.cpp/build/bin
```

`install` legt Konten, Ordner und Dienste an und prüft, ob der Server antwortet. `engine-add` kopiert den Motor und probiert ihn aus. Startet er nicht, bleibt der alte in Betrieb.

| Ort | Inhalt |
|---|---|
| `/usr/local/bin/kiserver` | das Programm |
| `/var/lib/kiserver` | Benutzer, Chats, Einstellungen, Bilder, Zertifikat |
| `/srv/kiserver/modelle` | Modelldateien |
| `/srv/kiserver/motoren` | Fassungen von llama.cpp |
| `/srv/kiserver/projekte` | Projekte, je Person ein Ordner |
| `/srv/kiserver/sicherungen` | Sicherungen |

Modelle sind groß. Eine zweite Platte kannst du vor der Installation nach `/srv/kiserver/modelle` einhängen.

## 6. Firewall

Läuft auf dem Server eine Firewall, gib zwei Anschlüsse **nur für dein Heimnetz** frei. Mit ufw zum Beispiel für ein einzelnes Gerät:

```bash
sudo ufw allow proto tcp from ADRESSE_DEINES_GERÄTS to any port 8443
sudo ufw allow proto tcp from ADRESSE_DEINES_GERÄTS to any port 8090
```

Port 8443 ist die Oberfläche. Port 8090 zeigt nur die Seite, auf der man das Zertifikat bekommt. Richte im Router **keine** Weiterleitung aus dem Internet ein.

## 7. Zertifikat und erstes Konto

1. Öffne im Browser `http://192.168.1.50:8090`, mit der Adresse deines Servers.
2. Lade das Zertifikat herunter und vergleiche den Fingerabdruck. Am Server zeigt ihn dieser Befehl:

   ```bash
   sudo journalctl -u kiserver | grep -i fingerabdruck
   ```

3. Trag das Zertifikat auf deinem Gerät ein. Die Seite erklärt das für Android, iPhone und Linux.
4. Geh weiter zu `https://192.168.1.50:8443`.
5. Hol dir den Einrichtungscode und leg das erste Konto an. Es bekommt alle Rechte.

   ```bash
   sudo journalctl -u kiserver | grep -i code
   ```

Der Code ändert sich bei jedem Start des Servers. Nimm also den untersten. Das Passwort braucht mindestens 12 Zeichen.

## 8. Das erste Modell

Unter **Modelle** suchst du nach einem Modell, lädst es herunter und drückst **Laden**. Beim Suchen und Herunterladen wird huggingface.co gefragt. Fang klein an, zum Beispiel mit einem Modell mit 3 bis 8 Milliarden Parametern in der Fassung `Q4_K_M`. Was die Namen bedeuten, steht unter [Modelle](modelle.md).

## Suche im Internet für den Chat (freiwillig)

```bash
sudo bash installation/suche-einrichten.sh
```

Das Skript lädt SearXNG in einem festen Stand und richtet es als eigenen Dienst ein. Er antwortet nur auf dem Server selbst. Du brauchst dafür Python mit `venv` sowie `git`, `curl` und `openssl`. Ohne die Suche können Modelle rechnen, aber nichts nachschlagen.

Wieder entfernen: `sudo bash installation/suche-einrichten.sh weg`

Zum Malen von Bildern gibt es eine [eigene Anleitung](bilder.md).

## Update

```bash
cd gpusquad
git pull
go run ./tools/check
sudo ./bin/kiserver install
```

Das passiert dabei:

1. Die Datenbank und die alten Dienste werden gesichert.
2. Das Programm sagt, ob das Update ein Modell entlädt, und fragt dann nach. Nur ein eingetipptes „ja“ macht weiter.
3. Die neue Version startet und wird geprüft.
4. Scheitert ein Schritt, kommen Programm, Dienste und Datenbank von vorher zurück.

Einen neuen Motor spielst du genauso ein wie den ersten, mit `engine-add`. Dabei werden geladene Modelle entladen.

## Zurück zur vorigen Version

```bash
sudo kiserver rollback
```

Alles, was seit dem Update in Chats und Einstellungen dazukam, geht dabei verloren. Es gibt nur die eine Version davor.

## Sicherung

Jede Nacht um halb vier entsteht eine Sicherung, die das Programm zur Probe wieder ausliest. War der Rechner aus, wird sie nach dem Start nachgeholt. 14 Stück bleiben liegen. Liegen die Modelle auf einer anderen Platte, kommt dort eine zweite Kopie in den Ordner `.sicherungen`.

```bash
sudo kiserver backup             # jetzt sichern
sudo kiserver restore DATEI      # zurückspielen
```

Enthalten sind Benutzer, Chats, Bilder, Zertifikat und Projekte. **Nicht** enthalten sind Modelldateien. Gespeicherte API-Schlüssel und die Codes verbundener Rechner lassen sich nur auf demselben Rechner wieder lesen.

**Kopiere die Sicherungen auf ein anderes Gerät.** Geht der Server kaputt, helfen sie sonst nicht.

> **Ehrlich gesagt:** `rollback` und `restore` haben automatische Prüfungen eingebaut. Auf unserem Server haben wir beide in der heutigen Fassung noch nie ausgeführt. Probier sie aus, bevor du dich darauf verlässt.

## Entfernen

```bash
sudo kiserver uninstall          # Programm und Dienste weg, Daten bleiben
sudo kiserver uninstall -alles   # auch Projekte, Modelle, Chats und Sicherungen
```

Beide fragen vorher nach, nur ein eingetipptes „ja“ macht weiter. Die zweite Fassung lässt sich nicht rückgängig machen. Linux-Konten von Personen bleiben in beiden Fällen. Die Suche entfernst du vorher mit ihrem eigenen Skript.

## Alle Befehle

`kiserver help` zeigt alle Befehle. Diese brauchst du am ehesten:

| Befehl | Wofür |
|---|---|
| `sudo kiserver engine-add ORDNER` | neuen Motor benutzen |
| `sudo kiserver image-add ORDNER` | Programm und Modelle zum Malen einrichten |
| `sudo kiserver reset-password NAME` | neues Passwort, wenn sich jemand ausgesperrt hat |
| `sudo kiserver person NAME` | Linux-Konto für Terminals und Projekte anlegen |
| `sudo kiserver person-system NAME KONTO` | einem Admin Terminals mit seinem echten Konto erlauben |
| `kiserver terminal NAME` | Terminal öffnen oder fortsetzen, auch über SSH |
| `sudo kiserver check-log` | prüfen, ob das Protokoll verändert wurde |
