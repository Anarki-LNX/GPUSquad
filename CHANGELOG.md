# Änderungen

## 0.1.0 (29.12.2026, noch nicht veröffentlicht)

- Echte Karten: Temperatur, Leistung, Spannung, Lüfter, Speicher aus dem Linux-Kern, Nvidia über `nvidia-smi` (noch ohne echte Nvidia-Karte getestet)
- Anmeldung, Rechte, eigenes Zertifikat, Protokoll
- Modelle laden, entladen, suchen, herunterladen, messen, Chat mit Warteschlange
- Dauerhafte Terminals im Browser und über SSH
- Installation, Update mit Rückweg, Sicherung, Entfernen
- Projekte mit Zeitleiste, Agent im abgeschotteten Kasten
- Verbundene Modelle (OpenAI, Anthropic, eigener Server) und Schlüssel für andere Programme
- Grafikkarten von PC oder Laptop rechnen übers Heimnetz mit (Kartenhelfer)
- ChatGPT-Abo statt API-Schlüssel (noch nicht mit einem echten Konto getestet), Verbrauch externer Modelle in der Übersicht
- Antworten laufen weiter, wenn man die Seite verlässt
- Jedes Modell kann im Chat im Internet suchen, Seiten lesen und genau rechnen. Die Suche läuft als eigener Dienst (SearXNG)
- Geladene Modelle laufen bei einem Update weiter, solange sich der Rechenteil nicht ändert
- Liegt ein Modell ganz auf Karten anderer Rechner, macht eine eigene Karte den letzten Rechenschritt. Das spart rund 1 MB Netzverkehr je Token
- Lüfter je Karte einstellbar, der Prozessor bleibt auf vollem Takt
- Schichten werden nach ihrer wirklichen Größe verteilt, und nur Schichten, die sich jedes Token merken, zählen beim Gesprächsspeicher. Qwen4 bekommt so doppelt so lange Gespräche
- Der Chat wählt nie von selbst ein externes Modell
- Setzt jemand anderes ein neues Passwort, endet der Zugang zum echten Konto des Rechners. Der Rettungsweg löscht auch Programmschlüssel
- Laufende Antworten enden, bevor ein Gespräch oder eine Person gelöscht wird
- Sicherungen enthalten die Bilder. Zurücksichern prüft zuerst alles und stellt bei einem Fehler den alten Stand wieder her. Bilder ohne Eintrag werden beiseitegelegt statt gelöscht
- Agenten kommen nicht mehr über Verweise an geschützte Dateien. Befehle mit Netz sieht man immer ganz. Ihr Gespräch richtet sich nach dem Platz des Modells
- Der Rechner im Chat nimmt mehrere Formeln auf einmal
- Was auf eine Karte passt, bekommt nur eine. Freier Arbeitsspeicher und ein laufendes Bild zählen beim Verteilen
- Der Ausfall einer Netzkarte wird für jedes Modell einzeln erkannt. Laden endet, wenn es fünf Minuten lang nicht weitergeht
- Entladen und Abbrechen darf nur, wer es gestartet hat, und Admins
- Vorausraten (MTP) als Schalter bei Modellen, die es können, zuerst aus. Die Token pro Sekunde zählt der Motor
- Lüfter: Lässt sich eine Drehzahl nicht setzen, regelt die Karte wieder selbst, und die Seite sagt es
- Rechner im Heimnetz trennen macht ihren Code ungültig. Nicht mehr lesbare Einträge bleiben sichtbar
- Aufträge zeigen, ob jemand sie geprüft hat. Ändert ein Befehl nach dem Stand noch Dateien, muss der Stand neu geschrieben werden
- Der Seitenleser öffnet keine öffentlichen Adressen des eigenen Heimnetzes
- Ein Update sagt vorher, ob es Modelle entlädt, und fragt dann. Scheitert ein Schritt, kommt alles zurück: Programm, Dienste, Datenbank
- Kartenhelfer: Skript für ein eigenes, eingeschränktes Konto (noch nicht erprobt)
- Installation mit einer Zeile (`install.sh`), Bau der Veröffentlichung mit Prüfsummen. Beides noch ohne echte Veröffentlichung erprobt
- Das Programm heißt GPUSquad. Befehl, Dienste und Ordner heißen vorerst noch kiserver
- Je Modell wählbar: alle Karten oder nur die dieses Rechners
- Ein Motor kann eigene Schalter mitbringen (`schalter.txt` neben `llama-server`), zum Beispiel für Beschleunigungen alter Karten
- Große Tabellen eines Modells liegen im Arbeitsspeicher statt auf der SSD
- Team: mehrere Modelle beantworten dieselbe Frage, eines fasst zusammen und nennt Widersprüche
- Bilder malen mit Z-Image Turbo über stable-diffusion.cpp, eigener Dienst ohne Netz, Warteschlange, jeder sieht nur seine Bilder
- Übersicht mit Grafikkarten auf dem Mainboard und Token pro Sekunde
- Eigene Ansicht fürs Handy: Leiste unten, Karten als Liste mit dem Kabel am Rand, Laden ohne Ziehen, Zusatztasten im Terminal (noch auf keinem echten Gerät getestet)
- Module: Bilder lässt sich in den Einstellungen ausschalten. Dann gibt es keinen Menüpunkt, keinen Dienst und keine reservierte Karte. Nach einem Update bleibt es eingeschaltet (noch nicht auf echter Hardware getestet)
- Modul Sprache, erste Etappe: klicken, einen Satz sprechen, die Antwort hören (noch nicht als Ganzes auf echter Hardware getestet)
- Module können Karten nutzen, wenn ihre Beschreibung das verlangt. `modul sammeln` holt ihre Dateien und vergleicht die Prüfsummen
- Ein Programmfehler im Hintergrund oder auf einer Seite beendet nicht mehr alles
- Entfernen hält auch den Suchdienst an und bricht nicht ab, wenn ein Dienst fehlt. Der Rückweg erfasst auch Anschluss-Dateien von systemd

## 0.0.1 (29.12.2026, Etappe 0)

- Gerüst, Simulation und Prototyp der Werkbank
