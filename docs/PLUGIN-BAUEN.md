# Modul bauen

Alles, was GPUSquad zusätzlich kann, ist ein **Modul**: Verwalter schalten es in den Einstellungen unter „Module“ ein und aus. Ob deine Idee ein Modul ist, sagt die Prüfliste [Modul oder Kern?](MODUL-ODER-KERN.md)

Module von außen lassen sich noch nicht nachladen. Schlag ein neues als Pull Request vor, dann gelten unsere Tests und unsere Durchsicht. Der Grund steht in [Entscheidung 006](ENTSCHEIDUNGEN/006-module.md).

## Was dazugehört

| Teil | Ort |
|---|---|
| Beschreibung | `internal/module/<id>/modul.json`, Beispiel: [bilder](../internal/module/bilder/modul.json) |
| Schalter in der Datenbank | `migrations` in [store.go](../internal/store/store.go). Ohne Zeile in der Tabelle `modules` ist ein Modul aus. Nur was es vor den Modulen schon gab, bekam dort ein Ja |
| Adressen | mit `s.within("<id>")` statt `s.handle` anmelden. Aus heißt dann von selbst `module_off` |
| Ein und Aus | `s.mods.parts["<id>"]` mit `ready`, `busy` und `turn`, Beispiel: `pictures` in [pictures.go](../internal/api/pictures.go) |
| Seite | in `web/src/pages`, eingetragen in `pages` und `pagesOf`. Der Menüpunkt kommt und geht mit `seite` aus der Beschreibung |
| Texte | `modules.busy.<id>`: was verloren geht, wenn jemand während der Arbeit ausschaltet |
| Eigene Tabellen | Name beginnt mit `modul_<id>_` und verweist mit `ON DELETE CASCADE` auf `users` |

Module binden sich nicht gegenseitig ein.

## Beschreibung

Unbekannte Felder sind ein Fehler. Was niemand gemessen hat, lässt du weg, die Seite sagt dann „nicht gemessen“.

| Feld | Bedeutung |
|---|---|
| `schema`, `id`, `version`, `lizenz` | `schema` ist 1, `id` ist auch der Ordnername |
| `name`, `kurz`, `daten` | Name, Nutzen in einem Satz und wo die Daten bleiben, je `de` und `en` |
| `seite` | Name der Seite im Menü |
| `nutzt` | `grafikkarte`, `eigene-daten`, `mikrofon`. Ein neues Wort braucht einen Eintrag in `uses` und einen Text `modules.use.<wort>`. Es informiert. Eine Sperre ist nur `mikrofon`: Ohne ein eingeschaltetes Modul damit bekommt die Seite kein Mikrofon |
| `plattenplatzMiB`, `ramMiB`, `vramMiB` | Bedarf. Mehr als `plattenplatzMiB` lässt sich nicht auspacken |
| `dienst` | `programm` im Ordner des Moduls oder `rolle`, ein Befehl von GPUSquad, der die Programme dort startet. Dazu `ramGrenzeMiB` als harte Grenze. `karte` erlaubt das Rechnen auf Grafikkarten, `innennetz` Verbindungen der eigenen Programme untereinander |
| `dateien` | je Datei `datei`, `sha256`, `bytes`, `ziel`, `auspacken` (.tar.gz oder .tar.bz2), `lizenz`, `nennung` (was es ist und von wem) und `quelle` |

## Modul mit eigenem Programm

Alles Schwere läuft als eigener Dienst. Er entsteht aus einer Vorlage für alle ([Dienst](../installation/modul-dienst.vorlage), [Anschluss](../installation/modul-anschluss.vorlage)): Wegwerf-Konto, kein Netz, keine Daten von GPUSquad und Karten nur mit `karte`. Braucht ein Modul mehr, ändern wir die Vorlage und besprechen das vorher.

```bash
kiserver modul sammeln NAME ORDNER
sudo kiserver modul einrichten NAME ORDNER
sudo kiserver modul entfernen NAME
```

Im Ordner liegen die Dateien aus der Beschreibung. root kopiert sie zuerst, prüft Größe und Prüfsumme an der Kopie und packt erst dann aus. Gerätedateien und Wege nach außen werden abgelehnt, Verweise auch, außer auf eine Datei im selben Ordner, wie Bibliotheken sie mitbringen. Startet das Programm nicht, ist alles wie vorher. Entfernen löscht Programm und Dienst, nicht was damit entstanden ist.

Das Programm bekommt seinen Anschluss von systemd und muss drei Dinge können. In Go erledigen das `module.Listen` und `module.Serve`:

1. HTTP am übergebenen Anschluss sprechen und `GET /ready` mit 200 beantworten.
2. Bei `POST /end` sofort und ohne Fehler enden. Die nächste Anfrage startet es wieder.
3. Von selbst enden, wenn lange niemand fragt.

[Sprache](../internal/module/sprache/modul.json) nutzt diesen Weg. Braucht ein Modul eine Karte, fragt es vorher mit `core.Lender` und gibt sie wieder her, sobald ein Modell geladen wird. Bilder hat seinen eigenen Befehl `image-add` behalten, arbeitet am Anschluss aber genauso. Ein Update von GPUSquad ändert eingerichtete Module nicht, dafür richtest du sie neu ein.
