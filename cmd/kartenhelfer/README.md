# kartenhelfer

Kleines Programm für einen PC oder Laptop mit Grafikkarte. Es zeigt dem KI-Server die Werte der Karten und lässt ihn darauf rechnen. Es hat keine Oberfläche, keine Modelle und keine Benutzer.

Daneben muss `ggml-rpc-server` aus demselben Quellstand von llama.cpp liegen wie der Motor des Servers, gebaut mit `-DGGML_RPC=ON`.

```bash
./kartenhelfer -listen :50052     # starten
./kartenhelfer code               # Code für die Oberfläche anzeigen
./kartenhelfer code neu           # neuer Code, der alte gilt nach einem Neustart des Helfers nicht mehr
```

Einrichten auf einem Rechner mit Arch oder CachyOS: Ordner hinkopieren und `bash einrichten.sh ADRESSE_DES_SERVERS` ausführen. Mit `von-hand` dahinter startet der Helfer nicht beim Hochfahren, sondern über **Karte leihen** im Programmmenü.

Damit sich die Lüfter vom Server aus stellen lassen, einmal `sudo bash luefter-einrichten.sh BENUTZER` ausführen. Neuere AMD-Karten brauchen danach einen Neustart. Bei Nvidia und in Laptops geht es nicht.

Für jede Verbindung startet ein eigenes Rechenprogramm. Endet sie, ist der Speicher der Karte wieder frei.

**Trennen:** Wer den Rechner in der Oberfläche trennt, macht damit auch seinen Code ungültig. Ist der Rechner dabei aus oder sein Helfer älter, sagt das die Oberfläche, dann hilft `code neu`.

**Eigenes Konto (noch nicht erprobt):** `sudo bash eigenes-konto.sh BENUTZER ADRESSE_DES_SERVERS` lässt den Helfer unter einem Konto laufen, das keine Benutzerordner sieht und nur den KI-Server erreicht. Der Code bleibt gleich, und wer bisher von Hand startet, macht das weiter so. Rückweg: `weg` statt der Adresse.
