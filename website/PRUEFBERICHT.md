# Prüfbericht Projektseite

Datum: 31.12.2026. Geprüft als lokale Datei in Chromium ohne Fenster. **Noch nicht freigegeben**, siehe offene Punkte.

## Geprüft

| Punkt | Ergebnis |
|---|---|
| Breiten 1440, 768, 390 in beiden Sprachen | angesehen und nachgebessert, bei 320 zusätzlich kein seitliches Überlaufen |
| axe-core (Start- und Rechtsseiten, vier Breiten) | keine Verstöße. Den Kontrast auf Verläufen kann axe nicht berechnen (22 bis 32 Stellen je Startseite), nur nach Augenschein geprüft |
| Tastatur | alle Bedienelemente der Startseite in sinnvoller Reihenfolge erreichbar, Sprunglink vorhanden |
| Reduzierte Bewegung | keine laufende Bewegung, Endzustand sichtbar. Nur das Rennen läuft, wenn man es startet |
| Bewegung anhalten | Schalter „Lüfter: Aus“ hält Rotoren und Lichtlauf an |
| Ohne JavaScript | Inhalte lesbar, Karten als festes Bild |
| Squad-Rechner | elf Zustände durchgeschaltet, Messwerte nur bei gemessenen Kombinationen |
| Größe Startseite, gepackt | HTML 7 kB, CSS 6 kB, JavaScript 3 kB, dazu Schriften und Logo 123 kB |
| Fremde Server, Cookies, Speicher im Browser | keine |
| Content-Security-Policy | als Angabe im HTML, ohne `unsafe-inline`. In `404.html` nicht gesetzt |
| Zahlen | mit den Messprotokollen vom 29. und 30.12.2026 verglichen |

## Offen vor dem Veröffentlichen

1. **Impressum und Datenschutz** enthalten Platzhalter. Angaben und Prüfung durch den Betreiber.
2. **Lighthouse** (Leistung, SEO) ist nicht gemessen, dafür braucht es eine Adresse mit HTTP. Auf der veröffentlichten Seite nachholen.
3. **Firefox, Safari und ein echtes Handy** sind nicht getestet, ein Screenreader auch nicht. Wichtig ist dort die räumliche Darstellung der sechs Karten.
4. **404-Seite, Vorschaubilder beim Teilen, hreflang** wirken erst unter der echten Adresse. Der Ablauf für GitHub Pages in der README ist nicht ausprobiert.
5. **Kopfzeilen** wie `frame-ancestors` oder HSTS lassen sich auf GitHub Pages nicht selbst setzen.
6. Die Seite ist nur dunkel. Das ist gewollt.
