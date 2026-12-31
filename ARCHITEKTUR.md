# Architektur

```text
Browser ── HTTPS /api/v1 ──► kiserver (Konto kiserver)          Fremde Programme ── /v1 ──► kiserver
                              │  Anmeldung, Rechte, SQLite, Warteschlange, Anbieter-Schlüssel
        ┌─────────────────────┼──────────────────────┬───────────────────────────┐
  privater Anschluss    Anschluss je Person     TLS mit Code                HTTPS
        ▼                     ▼                      ▼                           ▼
  Motor (kiserver-motor)  Dienst je Person      Kartenhelfer auf PC         OpenAI, Anthropic,
  llama-server, Karten    Terminals, Git,       oder Laptop                 LM Studio ...
  ohne Netz               Agenten im Kasten
```

Alles ist **eine Programmdatei**, die in mehreren Rollen läuft (`cmd/kiserver`). Ohne Installation startet der Server Motor und Terminal-Dienst selbst unter dem eigenen Konto.

- **Der Server entscheidet, die Oberfläche zeigt.** Ob ein Modell passt, rechnet nur `MakePlan` in `internal/engines/plan.go`. Der Browser bekommt alle Pläne im Voraus, deshalb erscheint die Vorschau beim Ziehen ohne Wartezeit.
- **`core.Backend`** ist die Grenze zwischen Schnittstelle und Rechner: `internal/simulation` erfindet einen, `internal/host` ist der echte.
- **Ein Ereignisstrom:** Nach jeder Änderung geht der ganze Zustand an alle Browser. Wer zu langsam ist, wird getrennt und bekommt danach den aktuellen Stand.
- **Fehlende Messwerte sind leer** (`nil`, `null`), nie null. Schlafende Karten werden nicht geweckt.
- **Karten anderer Rechner** rechnen über `ggml-rpc-server` mit. Der Motor behält sein leeres Netz: Er bietet nur sich selbst Anschlüsse an (`internal/motor/cards.go`), der Server verbindet sie verschlüsselt mit den eingetragenen Karten (`internal/netcards`). Modelle liegen nur hier.
- **Zusätzliche Funktionen sind Module** (`internal/module`, `internal/api/modules.go`). Aus heißt: kein Menüpunkt, keine Adresse, kein Dienst, keine reservierte Karte. Den Dienst startet systemd mit der ersten Anfrage am Anschluss, der Server braucht dafür keine Rechte. Braucht ein Modul eine Karte, leiht der Ladeplan ihm eine freie (`core.Lender`). Modelle gehen vor.
- **Ein Programmfehler beendet nur, was gerade lief.** Hintergrundläufe fangen ihn mit `internal/crash` ab, die Stelle steht im Protokoll. In der Oberfläche fällt nur die eine Seite aus (`Boundary`).
- **Ein Update entlädt keine Modelle.** Motor und Kartenverbindungen sind eigene Dienste, die neu startet nur, wer ihren Code ändert und die Zahl in `cmd/kiserver/cards.go` erhöht. Der neue Server findet geladene Modelle über `kept_models` wieder.

## Sicherheit

- Jede Adresse nennt beim Anlegen das nötige Recht (`handle` in `internal/api/server.go`).
- **Git und Agenten laufen nur im Kasten** (`boxed` in `internal/projects/tools.go`): System nur lesbar, nur dieses Projekt, kein Netz. Netz gibt es für einen einzelnen Befehl nach einer Rückfrage, dann auch ins Heimnetz.
- Über Anschlüsse in fremden Ordnern spricht der Server nur, wenn der Linux-Kern das erwartete Konto auf der anderen Seite bestätigt.
- root arbeitet nur in Ordnern, die root gehören. Alles im Ordner des Servers macht dessen Konto (`asServer` in `cmd/kiserver/install.go`).
- Das Protokoll ist verkettet. `check-log` findet nachträgliche Änderungen. Wer root ist, kann trotzdem alles neu berechnen.
- Ohne Installation laufen Server, Motor und Terminals unter **einem** Konto. Das ist zum Ausprobieren gedacht, nicht für mehrere Personen.
