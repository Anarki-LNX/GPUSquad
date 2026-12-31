# Benutzer und Sicherheit

[Zurück zur Übersicht](../../README.md) · [English](../en/users-and-security.md)

GPUSquad ist für ein Heimnetz gedacht, in dem du die Leute kennst. **Stell es nicht ins offene Internet**, auch nicht über eine Weiterleitung im Router. Eine Prüfung durch eine Sicherheitsfirma gab es nicht.

## Wer darf was?

| | Benutzer | mit Recht für Terminals | Admin |
|---|---|---|---|
| Chat, Team, eigene Bilder | ja | ja | ja |
| Modelle laden, messen | ja | ja | ja |
| Eigene Modelle entladen, eigene Aufträge abbrechen | ja | ja | ja |
| Fremde Modelle entladen | nein | nein | ja |
| Schlüssel für eigene Programme | ja | ja | ja |
| Eigenes ChatGPT-Abo verbinden | ja | ja | ja |
| Terminals und Projekte | nein | ja | nur mit diesem Recht |
| Modelle herunterladen und löschen | nein | nein | ja |
| Anbieter, Netzkarten, Lüfter, Benutzer, Neustart, Protokoll | nein | nein | ja |

Personen legst du unter **Einstellungen, Benutzer** an. Wer Terminals öffnen darf, kann auf dem Server Befehle ausführen. Gib dieses Recht nur Leuten, denen du vertraust.

Alle sehen, was die Karten gerade tun und welche Modelle geladen sind. Gespräche und Bilder sieht in der Oberfläche nur, wem sie gehören. **Wer am Server root ist, kommt an alles heran.** Die Gespräche liegen unverschlüsselt in der Datenbank.

## Anmeldung

- Das Passwort braucht mindestens 12 Zeichen. Gespeichert wird nur eine Prüfsumme (Argon2id).
- Nach fünf falschen Versuchen gibt es eine Pause, die immer länger wird.
- Eine Anmeldung bleibt bestehen, bis du dich abmeldest, sich Passwort oder Rechte ändern oder du 400 Tage nicht da warst. Melde dich an fremden Geräten also ab.
- Ein neues Passwort beendet alle Anmeldungen und löscht die Programmschlüssel der Person.

Passwort vergessen? Am Server hilft:

```bash
sudo kiserver reset-password NAME
```

## Linux-Konten

Terminals und Projekte laufen nie unter dem Konto des Servers. Jede Person bekommt dafür ein eigenes Linux-Konto mit dem Namen `ki-NAME`, ohne besondere Rechte. Es entsteht, sobald ein Admin das Recht für Terminals setzt. Beim ersten Konto drückst du dafür **Anlegen**. Am Server geht es auch mit `sudo kiserver person NAME`.

Ein Admin kann zusätzlich Terminals mit seinem **echten** Linux-Konto öffnen. Das lässt sich nur am Server selbst erlauben, nie über die Oberfläche:

```bash
sudo kiserver person-system NAME KONTO
sudo kiserver person-system NAME -        # wieder abschalten
```

Überleg dir das gut. Wer deine Anmeldung übernimmt, kommt dann an deine Dateien. `sudo` fragt darin weiter nach dem Passwort. Setzt ein anderer Admin dein Passwort neu, erlischt die Erlaubnis.

## Getrennte Dienste

| Dienst | Aufgabe | Einschränkung |
|---|---|---|
| `kiserver` | Oberfläche, Anmeldung, Chat | kein direkter Zugriff auf die Karten |
| `kiserver-motor` | führt Sprachmodelle aus | kein Netz, sieht weder Datenbank noch Projekte |
| `kiserver-bilder` | malt Bilder | wie der Motor |
| `kiserver-modul-sprache` | hört zu und spricht, freiwillig | Wegwerf-Konto, kein Netz, von den Geräten nur Grafikkarten zum Rechnen, sieht keine Daten |
| `kiserver-karten` | Verbindungen zu Karten im Heimnetz | sieht keine Daten |
| `kiserver-luefter` | stellt Lüfter, hält den Prozessor wach | läuft als root, ohne Netz, liest nur Kartennummern und Prozente |
| `kiserver-person@…` | Terminals und Projekte einer Person | läuft unter ihrem Linux-Konto |
| `kiserver-suche` | Suche im Internet, freiwillig | antwortet nur auf dem Server, erreicht das Heimnetz bis auf den Namensserver nicht |

## Agenten

Agenten und Git laufen in einem abgeschotteten Kasten. Sie sehen das System nur lesend, nur dieses eine Projekt und kein Netz.

Braucht ein Befehl das Netz, zeigt dir die Oberfläche den ganzen Befehl und wartet auf dein Ja. Es gilt nur für diese eine Aktion.

> **Achtung:** Ein erlaubter Befehl mit Netz erreicht auch Geräte in deinem Heimnetz. Lies ihn genau, bevor du zustimmst. Daran wollen wir noch etwas ändern.

## Was verlässt dein Haus?

| Wann | Was geht wohin? |
|---|---|
| Modell suchen oder herunterladen | Suchwort und Dateiname an huggingface.co |
| Chat mit „Internet an“ | Suchwörter an Suchmaschinen, Abrufe an die gelesenen Seiten |
| Externes Modell gewählt | das ganze Gespräch an den Anbieter |
| Projekt mit erlaubten externen Modellen | die Texte des Projekts an den Anbieter |
| Bild mit externem Modell als Schreiber | dein Bildwunsch an den Anbieter |

Mit einem lokalen Modell und „Internet aus“ bleibt der Chat auf deinem Server und den Karten, die du verbunden hast. Der Chat wählt nie von selbst ein externes Modell.

Der Seitenleser öffnet keine Adressen aus deinem Heimnetz. Texte von Webseiten gelten für das Modell als Material, nicht als Anweisung. Ganz verhindern lässt sich trotzdem nicht, dass eine böse Seite ein Modell beeinflusst.

## Schlüssel und Zertifikat

- API-Schlüssel von Anbietern liegen verschlüsselt in der Datenbank. Der Schlüssel dafür ist an diesen Rechner gebunden.
- Der Server stellt sein Zertifikat selbst aus. Es gilt nur für private Adressen und Namen im Heimnetz. Selbst wenn es jemand stiehlt, kann er damit keine Webseite im Internet nachahmen.
- Vergleiche beim Einrichten den Fingerabdruck. Nur so weißt du, dass das Zertifikat wirklich von deinem Server kommt.

## Protokoll

Unter **Protokolle** sehen Admins, wer sich angemeldet, Modelle geladen oder Rechte geändert hat. Die Einträge sind miteinander verkettet, nachträgliche Änderungen fallen auf:

```bash
sudo kiserver check-log
```

Wer root ist, könnte trotzdem alles neu berechnen.

## Eine Lücke gefunden?

Bitte nicht öffentlich melden. Der Weg steht in [SECURITY.md](../../SECURITY.md).
