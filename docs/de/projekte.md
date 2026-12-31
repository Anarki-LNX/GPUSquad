# Projekte und Agenten

[Zurück zur Übersicht](../../README.md) · [English](../en/projects.md)

Unter **Projekte** arbeiten Sprachmodelle an einer Aufgabe, statt nur zu antworten. Sie lesen und schreiben Dateien und führen Befehle aus. Solche Modelle mit Werkzeugen heißen **Agenten**.

Erwarte keine Wunder. Bei uns hat Qwen4 so eine kleine Webseite gebaut. Größere Aufgaben haben wir noch nicht ernsthaft verglichen.

## Voraussetzungen

- Das Recht **Darf Terminals öffnen**, siehe [Benutzer und Sicherheit](benutzer-und-sicherheit.md)
- `bubblewrap` und `git` auf dem Server
- ein geladenes Modell, das mit Werkzeugen umgehen kann

Beim ersten Mal legt GPUSquad ein eigenes Linux-Konto für dich an. Das dauert ein paar Sekunden.

## Drei Rollen

| Rolle | Aufgabe |
|---|---|
| **Projektmanager** | spricht mit dir, plant, gibt Aufträge und prüft das Ergebnis. Er baut nicht selbst |
| **Arbeiter** | erledigt genau einen Auftrag |
| **Prüfer** | sieht unabhängig nach und urteilt „bestanden“ oder „nicht bestanden“. Er kann nichts ändern |

Alle drei können dasselbe Modell sein. Du kannst sie auch auf verschiedene verteilen, für alle Projekte oder für eines. Den Prüfer kannst du weglassen, dann prüft der Projektmanager. Kleine Aufgaben gibst du auch **direkt an den Arbeiter**.

## So läuft ein Auftrag

1. Leg ein Projekt mit Namen und Ziel an. Ein oder zwei Sätze genügen.
2. Schreib dem Projektmanager, was du brauchst. Nenne Dinge, an denen man erkennt, dass es fertig ist.
3. Er gibt Aufträge weiter. Du siehst jeden Schritt.
4. Will ein Befehl ins Netz, wirst du gefragt. **Der Befehl erreicht dann auch Geräte in deinem Heimnetz.**
5. Am Ende steht, ob jemand das Ergebnis geprüft hat: **Abgeschlossen**, **Bearbeitet, ungeprüft** oder **Prüfung nicht bestanden**.

Dein Fenster kannst du dabei schließen, die Arbeit läuft weiter. Startet der Server neu, wird sie unterbrochen.

## Die Projektakte

Agenten vergessen nach jedem Gespräch alles. Deshalb hat jedes Projekt vier Textdateien, die jeder Agent zuerst liest:

| Datei | Inhalt | Wer schreibt |
|---|---|---|
| `START.md` | worum es geht | nur du |
| `STAND.md` | was heute gilt, höchstens eine Seite | du und die Agenten |
| `ENTSCHEIDUNGEN.md` | was beschlossen wurde und warum | du und die Agenten. Agenten dürfen nichts löschen |
| `VERLAUF.md` | was wann passiert ist | der Server |

Das Ergebnis selbst liegt im Ordner `Arbeit`. Ein Auftrag gilt erst als fertig, wenn der Stand die letzte Änderung beschreibt.

Mit der **Austauschprobe** testest du, ob ein neuer Projektmanager allein aus diesen Dateien weiterarbeiten könnte. Was ihm fehlt, solltest du ergänzen.

Unter **Über mich und Regeln** stehen Texte, die für alle deine Projekte gelten. Du kannst sie ändern. Die mitgelieferten Vorlagen sind deutsch.

## Verlauf und Rückgängig

Jede Änderung landet mit Git in der Geschichte des Projekts. Unter **Verlauf** siehst du, wer sie wollte und wer sie gemacht hat, und kannst sie zurücknehmen. Bauen spätere Änderungen darauf auf, nimm erst diese zurück.

## Vorschau

Hat ein Agent eine Webseite gebaut, zeigt sie der Reiter **Vorschau**. Sie läuft dort abgeschottet, ohne Internet, ohne deine Anmeldung und ohne Speicher im Browser. Seiten, die Dateien aus dem Netz nachladen, sehen darin kaputt aus.

## Externe Modelle

Ein neues Projekt dürfen nur Modelle auf deinen Karten lesen. Du kannst externe Modelle je Projekt erlauben. Dann gehen die Projektakte und alle Dateien, die der Agent liest, an diesen Anbieter.

## Grenzen

| Was | Grenze |
|---|---|
| Schritte je Rolle und Auftrag | 60 |
| Aufträge für eine Nachricht | 6 |
| Zeit für eine Nachricht | 3 Stunden |
| Ein einzelner Befehl | 2 Minuten |
| Wartezeit auf deine Antwort | 30 Minuten, danach gilt nein |
| Arbeiten gleichzeitig auf dem Server | 4, je Projekt eine |

Menschen im Chat kommen in der Warteschlange vor den Agenten. Wartet ein Agent länger als eine Minute, ist er als Nächster dran.

Dein Arbeitsbereich liegt auf dem Server unter `/srv/kiserver/projekte/ki-NAME`. Er ist Teil der nächtlichen Sicherung.
