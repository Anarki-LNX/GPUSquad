# Sprechen

Mit dem Modul **Sprache** redest du mit deinen Modellen, statt zu tippen: klicken, einen Satz sagen, die Antwort hören. Was verstanden wurde und was geantwortet wird, steht auch als Text da.

**Stand:** erste Etappe, noch nicht als Ganzes auf echter Hardware erprobt. Die Stimme kann antworten, aber nichts auslösen und nicht im Internet nachsehen.

## Was du brauchst

| | |
|---|---|
| Platz | rund 3,5 GB, zum Laden 2,6 GB |
| Arbeitsspeicher | rund 1 GB, solange gesprochen wird |
| Grafikspeicher | rund 3,5 GB auf **einer** Karte im Server |
| Browser | aktuell, über **https** mit vertrautem Zertifikat. Ohne das gibt kein Browser das Mikrofon frei, siehe [Installation](installation.md) |

Ist keine Karte frei, sagt die Seite das. GPUSquad entlädt nie von selbst ein Modell für die Stimme. Umgekehrt macht die Stimme Platz, wenn jemand ein Modell lädt und gerade niemand spricht.

## Einrichten

Am Server, zuerst mit deinem normalen Konto:

```bash
kiserver modul sammeln sprache ~/sprache-dateien
sudo kiserver modul einrichten sprache ~/sprache-dateien
```

Der erste Befehl lädt fünf Dateien und vergleicht ihre Prüfsummen. Hast du manche schon, häng deren Ordner an, dann werden sie von dort übernommen. Der zweite prüft alles noch einmal, richtet den Dienst ein. Danach kann der Ordner weg.

Schalte das Modul dann in den Einstellungen unter **Module** ein. War die Seite schon offen, lade sie einmal neu.

Wieder weg geht es mit `sudo kiserver modul entfernen sprache`. Die Gespräche bleiben als Chats.

## Benutzen

1. Wähle oben Modell und Sprache. Deutsch spricht Wolfgang, Englisch spricht Rupert. Beide Stimmen sind künstlich.
2. Klick auf **Sprechen** und sag deinen Satz. Eine Sekunde Stille beendet ihn, oder du klickst auf **Fertig**. Nach 60 Sekunden ist Schluss.
3. **Anhalten** oder die Taste Escape beendet alles sofort.

Der erste Satz dauert länger, weil die Programme erst starten. Nach fünf Minuten Ruhe geben sie Karte und Arbeitsspeicher wieder frei. Nur die Seite zu öffnen startet nichts.

## Was mit deinen Worten geschieht

- Das Mikrofon ist nur zwischen Klick und Satzende an. Wer sonst im Raum ist, kann zu hören sein.
- Der Ton bleibt im Arbeitsspeicher und wird nie gespeichert. Im Protokoll des Servers stehen nur Dauer, Lautstärke und Länge des Textes.
- Das Gespräch wird als normaler Chat gespeichert. Du kannst es dort weiterführen und löschen.
- Wählst du ein externes Modell, geht der **Text** an diesen Anbieter. Zugehört und gesprochen wird trotzdem nur hier.

## Wenn etwas nicht geht

- **„Dein Browser gibt das Mikrofon nicht frei“:** Erlaube es über das Symbol neben der Adresse.
- **„Ich habe keine Wörter verstanden“:** Sprich näher am Mikrofon. Laute Lüfter stören.
- **„Das Zuhören oder Sprechen ist ausgefallen“:** Der Grund steht in `sudo journalctl -u kiserver-modul-sprache`.

## Woraus es besteht

[sherpa-onnx](https://github.com/k2-fsa/sherpa-onnx) (Apache-2.0) erkennt die Sprache mit [Parakeet TDT 0.6B v3](https://huggingface.co/nvidia/parakeet-tdt-0.6b-v3) von **NVIDIA**, Lizenz [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/deed.de), umgewandelt und verkleinert. [llama.cpp](https://github.com/ggml-org/llama.cpp) (MIT) spricht mit [ZONOS3-Mini](https://huggingface.co/Zyphra/ZONOS3-Mini) von Zyphra (Apache-2.0).
