# Kartenhelfer für PC und Laptop

[Zurück zur Übersicht](../../README.md) · [English](../en/card-helper.md)

Der Kartenhelfer ist ein kleines Programm für einen zweiten Rechner. Er leiht dessen Grafikkarte dem Server. Dort läuft keine Oberfläche, und es liegen keine Modelldateien dort. Der Server schickt die Teile des Modells beim Laden über das Netz in den Speicher der Karte.

## Lohnt sich das?

Ja, wenn die Karte im PC deutlich neuer ist als die im Server. Bei uns schrieb Qwen4 mit vier RX 570 und unverändertem Motor 20,7 Token pro Sekunde. Mit einer RX 7800 XT und einer RTX 5070 Ti aus dem Heimnetz waren es bis zu 45.

Das brauchst du:

- Linux auf dem anderen Rechner. Windows geht nicht.
- eine Karte mit mindestens 4 GB, die Vulkan kann
- ein **Netzwerkkabel**. Bei uns lag die Verzögerung über WLAN hundertmal höher als über Kabel. Damit ist es unbrauchbar.
- auf beiden Rechnern **denselben Quellstand** von llama.cpp, gebaut mit `-DGGML_RPC=ON`

> **Am besten erprobt ist unverändertes llama.cpp.** Beim umgebauten Motor für alte Karten muss der Schalter `LLAMA_SCHED2` wegbleiben, sobald Netzkarten mithelfen. Siehe [Schnellerer Motor](modelle.md#schnellerer-motor-für-alte-karten).

## 1. Ordner zusammenstellen

Bau GPUSquad und llama.cpp wie in der [Installation](installation.md). Sammle dann im Ordner von GPUSquad alles ein:

```bash
mkdir helfer
cp bin/kartenhelfer cmd/kartenhelfer/*.sh helfer/
cp -a PFAD_ZU/llama.cpp/build/bin/ggml-rpc-server PFAD_ZU/llama.cpp/build/bin/libggml* helfer/
```

Kopiere den Ordner `helfer` auf den anderen Rechner.

## 2. Einrichten

Geprüft sind CachyOS auf einem PC und einem Laptop. Auf dem **anderen Rechner**, mit deinem normalen Konto und ohne sudo davor:

```bash
cd helfer
bash einrichten.sh ADRESSE_DES_SERVERS
```

Das Skript prüft die Karte, richtet einen Dienst ein und lässt in einer laufenden ufw-Firewall nur den Server an Port 50052. Für einzelne Schritte fragt es nach deinem Passwort. Fehlt `vulkaninfo`, will es das mit `pacman` nachladen. Auf Debian oder Fedora installierst du deshalb vorher `vulkan-tools`. Dort ist das Skript ungeprüft.

**Ohne ufw-Firewall schützt nur der Code.** Sperr Port 50052 dann selbst für alle außer dem Server.

Soll der Helfer nicht beim Hochfahren starten:

```bash
bash einrichten.sh ADRESSE_DES_SERVERS von-hand
```

Dann schaltest du ihn im Programmmenü mit **Karte leihen** an und aus. Nach dem Einrichten läuft er einmal sofort.

## 3. Verbinden

Code anzeigen:

```bash
~/.local/share/kartenhelfer/programm/kartenhelfer code
```

In der Oberfläche gehst du als Admin zu **Modelle, Extern, Rechner im Heimnetz** und trägst Name, Adresse und Code ein. Die Karte erscheint danach in der Übersicht neben denen des Servers.

Der Code besteht aus einem Schlüssel und einer Prüfsumme. So erkennt der Server einen untergeschobenen Rechner, bevor er ihm den Schlüssel zeigt.

## Im Alltag

- Auf einer Karte mit angeschlossenem Bildschirm bleibt nach Möglichkeit 1 GB zusätzlich frei. Spielst du oder nutzt du andere Grafikprogramme, reicht das nicht. Entlade das Modell vorher.
- Schaltest du den PC aus, wird das Modell entladen, und die Oberfläche sagt es. Bei uns dauerte das 12 Sekunden.
- Sind die Karten verbunden, lässt sich je Modell wählen, ob **alle** Karten rechnen oder **nur dieser Rechner**.
- Ein Update von GPUSquad entlädt Modelle auf Netzkarten nicht, solange sich dieser Teil nicht ändert.

## Lüfter vom Server aus stellen

Geht nur bei AMD-Karten in einem PC, nicht bei Nvidia und nicht in Laptops. Einmal auf dem anderen Rechner, im Ordner `helfer`:

```bash
sudo bash luefter-einrichten.sh DEIN_BENUTZERNAME
```

Bei neueren AMD-Karten (ab RX 7000) ändert das Skript eine Einstellung des Linux-Kerns und bittet um einen Neustart. Dieser Teil ist für Arch und CachyOS geschrieben. Zurück geht es mit `weg` am Ende des Befehls.

## Strenger abgeschottet (ungeprüft)

Normalerweise läuft der Helfer unter deinem eigenen Konto. Das Rechenprogramm dahinter nennen seine Entwickler selbst anfällig und unsicher. Ein vorbereitetes Skript lässt es unter einem eigenen Konto laufen, das deine Dateien nicht sieht und nur den Server erreicht:

```bash
sudo bash eigenes-konto.sh DEIN_BENUTZERNAME ADRESSE_DES_SERVERS
```

**Dieses Skript haben wir noch nicht erprobt.** Zurück geht es mit `weg` statt der Adresse.

## Trennen und entfernen

**Trennen** in der Oberfläche macht auch den Code ungültig. Dafür muss der andere Rechner an sein. War er aus, erneuerst du den Code dort selbst und startest den Helfer neu:

```bash
~/.local/share/kartenhelfer/programm/kartenhelfer code neu
systemctl --user restart kartenhelfer
```

Ganz entfernen: `bash einrichten.sh weg`

Für Entwickler: [Beschreibung des Kartenhelfers](../../cmd/kartenhelfer/README.md)
