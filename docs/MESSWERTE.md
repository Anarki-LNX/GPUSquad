# Messwerte

Gemessen am 29.12.2026 auf dem Entwicklungsrechner (Ryzen 9 5950X), gebautes Programm, Chromium ohne sichtbares Fenster, 1440 × 900, Server auf demselben Rechner. **Auf einem Handy und über das Heimnetz ist noch nichts gemessen.**

| Was | Ziel | Gemessen |
|---|---|---|
| Startpaket, komprimiert | höchstens 200 kB | 96 kB |
| Schrift | | 100 kB, einmalig, danach im Zwischenspeicher |
| Erste Anzeige | unter 1 s | 0,07 s |
| Wechsel zwischen allen Seiten | unter 100 ms | Mitte 11 ms, 95 % unter 16 ms |
| Bildabstand beim Ziehen eines Kabels | 17 ms (60 Bilder/s) | Mitte 17 ms, 95 % unter 19 ms, davon Rechnen unter 1 ms |
| Seite im Leerlauf | unter 2 % eines Kerns | 0,13 % (nur Hauptprozess der Seite, ohne Grafikprozess) |
| Seite, während ein Modell arbeitet | | 0,9 % (wie oben) |
| Kern im Leerlauf | unter 1 % und 100 MB | rund 0,05 % und 24 MB (Etappe 0, danach nicht neu gemessen) |

Nur die Größe des Startpakets wird bei jedem Bau automatisch geprüft. Die übrigen Werte sind von Hand gemessen.
