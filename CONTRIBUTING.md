# Mitmachen

**Deutsch** · [English](CONTRIBUTING.en.md)

Schön, dass du helfen willst. GPUSquad ist jung und lief bisher nur auf einem einzigen Server. Du musst nicht programmieren können, um etwas beizutragen.

## Am meisten hilft gerade

- **Berichte von anderer Hardware.** Auch „läuft“ ist eine wichtige Nachricht. Dafür gibt es eine eigene Vorlage.
- **Debian und Fedora ausprobieren.** Die Installation dort ist ungeprüft.
- **Unverständliche Texte melden**, in der Oberfläche oder in den Anleitungen.
- **Fehler melden**, die sich nachstellen lassen.

## Einen Fehler melden

Schreib in das Issue:

1. was du gemacht hast, was passiert ist und was du erwartet hast
2. Fassung (`kiserver version`), Linux und Kernel (`uname -r`)
3. Karten, Treiber und wie sie angeschlossen sind
4. Modell, Fassung und die Einstellungen beim Laden
5. welcher Motor, also welcher Stand von llama.cpp, verändert oder nicht
6. die passenden Zeilen aus dem Protokoll, siehe [Fehlerhilfe](docs/de/fehlerhilfe.md)

**Streich vorher alles Private heraus:** Rechnernamen, Benutzernamen, Adressen, Schlüssel, Codes und Gespräche.

Eine Sicherheitslücke gehört **nicht** in ein öffentliches Issue. Der Weg steht in [SECURITY.md](SECURITY.md).

## Messwerte beitragen

Eine Zahl ohne Aufbau hilft niemandem. Nenn bitte Modell und Fassung, alle Karten, Gesprächslänge, Vorausraten, den Motor, die Zahl der Läufe und das Datum. Miss mehrmals und schreib auch auf, was langsamer wurde.

## Am Code arbeiten

Du brauchst Go 1.27 und Node 26. Ein Befehl baut und prüft alles:

```bash
go run ./tools/check
./bin/kiserver -simulate five
```

Mit `-simulate` brauchst du keine Grafikkarte. Es gibt auch `none`, `one`, `six`, `eight`, `lost` (eine Karte ausgefallen) und `net` (eine Karte im Heimnetz).

Zum Einlesen: [Architektur](ARCHITEKTUR.md) und [Wo ändere ich was?](docs/WO-AENDERE-ICH-WAS.md)

### Regeln

- `go run ./tools/check` muss ohne Fehler durchlaufen.
- Sprich größere Änderungen vorher in einem Issue ab. Das erspart dir Arbeit, die am Ende nicht passt.
- Ein Pull Request ändert eine Sache.
- Neue Funktionen sind Module, die man ausschalten kann. Beantworte zuerst [Modul oder Kern?](docs/MODUL-ODER-KERN.md)
- Namen und Kommentare im Code sind englisch. Texte für Menschen stehen in `de.json` **und** `en.json`.
- Wer die Schnittstelle ändert, ändert zuerst [SCHNITTSTELLE.md](docs/SCHNITTSTELLE.md).
- Ein neues Paket braucht einen guten Grund, eine erlaubte Lizenz und einen Eintrag in [ABHAENGIGKEITEN.md](docs/ABHAENGIGKEITEN.md).
- Neues Verhalten bekommt einen Test, wo das sinnvoll geht.
- Fehlt ein Messwert, zeigt die Oberfläche das an und nie eine Null.
- Git und Agenten laufen nur im Kasten. Diese Grenze wird nicht aufgeweicht.
- Anleitungen gibt es auf Deutsch und Englisch. Kannst du nur eine Sprache, schreib es dazu.
- Schreib ehrlich dazu, was du geprüft hast und was nicht.
- Hast du mit KI gearbeitet, ist das in Ordnung. Du musst den Code verstehen und dafür einstehen.

Commit-Texte sind kurz und englisch.

## Lizenz

GPUSquad steht unter der [AGPL-3.0](LICENSE). Mit einem Pull Request bietest du deinen Beitrag unter derselben Lizenz an. Übernimm nur fremden Code, dessen Lizenz dazu passt, und nenn die Quelle.

## Umgangston

Bleib freundlich und sachlich. Anfängerfragen sind willkommen.
