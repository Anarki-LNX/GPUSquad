# Fehlerhilfe

[Zurück zur Übersicht](../../README.md) · [English](../en/troubleshooting.md)

## Zuerst nachsehen

```bash
systemctl status kiserver kiserver-motor
sudo journalctl -u kiserver -n 50
sudo journalctl -u kiserver-motor -n 50
sudo journalctl -k | grep -i amdgpu
```

Der erste Befehl zeigt, ob die Dienste laufen. Danach kommen die letzten Meldungen von Server und Motor. Der letzte zeigt, was der Linux-Kern über AMD-Karten meldet.

**Bevor du eine Ausgabe veröffentlichst:** Streich Rechnernamen, Benutzernamen, Adressen und Schlüssel heraus.

## Installation

| Problem | Was hilft |
|---|---|
| „systemd läuft hier nicht“ | GPUSquad lässt sich nur mit systemd installieren |
| „bitte die neue Programmdatei starten“ | Du hast `kiserver install` statt `./bin/kiserver install` aufgerufen |
| „dieser Motor startet nicht“ | Die Meldung darunter nennt den Grund, oft eine fehlende Bibliothek. Der alte Motor bleibt in Betrieb |
| „ist ein Verweis nach außerhalb“ | Im Ordner des Motors zeigt eine Verknüpfung woandershin. Kopiere die echte Datei hinein |
| „this switch is not allowed“ im Protokoll des Motors | In `schalter.txt` steht ein Name, den GPUSquad nicht erlaubt |
| Seite nicht erreichbar | Firewall für 8443 und 8090 prüfen, dann die Adresse des Servers |
| „unknown host name“ | Öffne die Seite mit der Adresse des Servers, seinem Namen oder seinem Namen mit `.local` |
| Browser warnt vor dem Zertifikat | Zertifikat über `http://ADRESSE:8090` einrichten |
| Einrichtungscode stimmt nicht | Er ändert sich bei jedem Start. Nimm den untersten |

## Karten

**Eine Karte fehlt.** Prüf mit `vulkaninfo --summary`, ob das System sie sieht. Wenn nicht, schalte aus, zieh den Netzstecker und prüf Riser und Stromkabel. Steck die Karte an einen anderen Platz. So findest du heraus, ob es an der Karte oder am Platz liegt.

**„Karte ausgefallen“.** Sie antwortet nicht mehr und kann die anderen blockieren. Starte den Rechner neu. Hilft das nicht, schalte ihn ganz aus und zieh den Stecker. Fällt immer dieselbe Karte aus, tausch zuerst den Riser. Im Protokoll des Kerns steht dann oft `ring gfx timeout` oder `ring sdma1 timeout`. Bei uns half eine längere Zeitgrenze im Treiber dagegen **nicht**.

**Eine Karte wird zu heiß.** Drehen beide Lüfter? Sitzt der Kühler fest? Stell eine höhere Mindestdrehzahl ein. Mehr unter [Hardware](hardware.md).

**Drehzahl ließ sich nicht setzen.** Die Karte regelt dann selbst. Bei neueren AMD-Karten muss der Linux-Kern die Steuerung erst freigeben.

## Modelle

**„Passt nicht“.** Nimm eine kleinere Fassung, entlade andere Modelle oder sieh nach, ob eine Karte für Bilder reserviert ist. Bei „Zu wenig Arbeitsspeicher“ liegt es nicht an den Karten.

**„Das Modell hat beim ersten Rechnen versagt“.** Das kann am Motor oder an einer Karte liegen.

1. Benutzt du einen umgebauten Motor zusammen mit Karten aus dem Heimnetz? Dann ist das der bekannte Fehler. Stell das Modell auf **nur dieser Rechner** oder nimm unverändertes llama.cpp.
2. Lade ein anderes, kleines Modell auf dieselbe Karte.
3. Versagt auch das, prüf Riser und Stromkabel.

**„Dieses Modell ließ sich nicht starten“.** Oft war der Platz auf einer Karte knapp. Schließ andere Programme, die die Karte benutzen. Sonst ist die Datei beschädigt oder für deinen Motor zu neu.

**Das Modell schreibt Zeichensalat.** Lade es neu, dann probier eine andere Fassung. Für manche Modelle gibt es bekannte Fehler auf alten Karten. Sieh bei llama.cpp unter Issues nach. Prüf auch, ob die Karte ein verändertes BIOS hat.

**Es schreibt sehr langsam.**

- Liegt ein Teil auf einem Rechner im WLAN? Nimm ein Kabel.
- Ist Vorausraten an? Schalt es zum Vergleich aus.
- Miss mit **Tempo messen** und vergleich nur gleiche Einstellungen.

**Laden bleibt stehen.** Geht es fünf Minuten nicht weiter, bricht GPUSquad ab. Prüf Netzwerkkabel und die beteiligten Rechner:

```bash
cat /sys/class/net/*/speed
```

**Die Antwort bricht mitten im Satz ab.** Der Platz für das Gespräch war voll. Frag in einem neuen Gespräch weiter.

## Karten aus dem Heimnetz

| Problem | Was hilft |
|---|---|
| „Dort antwortet kein Kartenhelfer“ | Läuft er? `systemctl --user status kartenhelfer` auf dem anderen Rechner. Lässt die Firewall dort Port 50052 für den Server durch? |
| „Adresse und Code passen nicht zusammen“ | Code neu anzeigen und ganz kopieren |
| „Die Karte im Netz ist weg“ | Der andere Rechner ist aus oder im Ruhezustand |
| „Der Code ist hier nicht mehr lesbar“ | Passiert nach einem Umzug auf andere Hardware. Trennen und neu verbinden |

## Suche, Bilder, Projekte

- **Das Modell sucht nicht:** Steht der Schalter auf „Internet an“? Läuft die Suche? `systemctl status kiserver-suche`. Manche Modelle können keine Werkzeuge benutzen.
- **„Zum Malen fehlt noch das Bildprogramm“:** siehe [Bilder](bilder.md).
- **Bild wartet lange:** Alle Karten sind belegt, oder es wird gerade ein Modell geladen.
- **„Dem Rechner fehlt bubblewrap“:** Installiere das Paket `bubblewrap`.
- **„Das Systemkonto ließ sich nicht anlegen“:** Vielleicht gibt es den Namen schon. Am Server: `sudo kiserver person NAME KONTO`

## Nach einem Update geht etwas nicht mehr

```bash
sudo kiserver rollback
```

Chats und Einstellungen seit dem Update gehen dabei verloren. Lies vorher [Zurück zur vorigen Version](installation.md#zurück-zur-vorigen-version).

## Noch immer ratlos?

Öffne ein Issue mit der Vorlage für Fehler. Was hineingehört, steht in [CONTRIBUTING.md](../../CONTRIBUTING.md).
