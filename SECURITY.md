# Sicherheitslücken melden

**Deutsch** · [English](SECURITY.en.md)

**Bitte öffne für eine Sicherheitslücke kein öffentliches Issue.** Nutze die private Meldefunktion von GitHub:

1. Öffne auf der Projektseite den Reiter **Security**.
2. Klick auf **Report a vulnerability**.
3. Beschreib, was möglich ist und wie man es nachstellt.

Nur du und die Betreuer des Projekts sehen die Meldung.

## Was hineingehört

- die Fassung (`kiserver version`) und das System
- was ein Angreifer dafür schon können muss, zum Beispiel ein Konto haben oder im selben Netz sein
- die Schritte zum Nachstellen, möglichst mit `-simulate` oder einer Testinstallation
- was schlimmstenfalls passiert

Teste nur an deinem eigenen Rechner. Schick keine echten Passwörter, Schlüssel oder Gespräche mit.

## Was du erwarten kannst

GPUSquad ist ein kleines Freizeitprojekt. Feste Antwortzeiten können wir nicht versprechen, und eine Belohnung gibt es nicht. Wir nehmen jede Meldung ernst und nennen dich auf Wunsch, wenn die Lücke geschlossen ist. Gib uns bitte Zeit für eine Korrektur, bevor du öffentlich darüber schreibst.

## Welche Fassungen werden gepflegt?

Nur die neueste. Zurzeit ist das 0.1.0, eine Vorabversion.

## Wofür GPUSquad gedacht ist

Für ein Heimnetz mit Leuten, denen du vertraust. Ein Betrieb im offenen Internet ist nicht vorgesehen. Eine Prüfung durch eine Sicherheitsfirma gab es nicht.

**Schon bekannt**, du musst es nicht melden:

- Ein Befehl eines Agenten, dem du Netz erlaubt hast, erreicht auch Geräte im Heimnetz.
- Wer auf dem Server root ist, kommt an alle Daten und kann das Protokoll neu berechnen.
- Ohne Installation laufen alle Teile unter einem Konto. Das ist nur zum Ausprobieren gedacht.
- Der Kartenhelfer läuft auf dem anderen Rechner normalerweise unter dem Konto der Person.

Lücken in llama.cpp, stable-diffusion.cpp, SearXNG oder anderen Programmen meldest du am besten direkt dort. Macht GPUSquad eine solche Lücke schlimmer, wollen wir es auch wissen.

Wie die Teile voneinander getrennt sind, steht unter [Benutzer und Sicherheit](docs/de/benutzer-und-sicherheit.md).
