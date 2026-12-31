# Theme bauen

1. Den Ordner [themes/dark-glass](../themes/dark-glass/theme.json) kopieren und umbenennen.
2. Name, Autor, Lizenz und die Werte unter `vars` ändern. Alle Werte müssen bleiben, ein Test prüft das.
3. `go run ./tools/check` ausführen.

Blau (`idle`) heißt Leerlauf, Orange (`work`) heißt Arbeit. Diese Bedeutung soll in jedem Theme erkennbar bleiben. Ein Theme enthält keinen Programmcode.

| Wert | Wofür |
|---|---|
| `bg`, `bg-glow` | Hintergrund und der ruhige Lichtfleck hinter der Maschine |
| `glass`, `glass-solid`, `glass-2`, `glass-3` | Fensterflächen, von hinten nach vorn. `glass` darf durchscheinen |
| `well` | Vertiefungen: Speicher der Karten, Eingabefelder |
| `edge`, `line` | Lichtkante oben, feine Trennlinien |
| `idle`, `work` und `-deep` | Kabel und Schichten, je eine helle und eine dunkle Ader |
| `brand` | das Orange im Logo: Symbol und Punkt. Der Schriftzug nimmt `text`. Hat nichts mit Arbeit zu tun |
| `contact` | Steckkontakte |

Ein Test verlangt für alle Textfarben einen Kontrast von mindestens 4,5 zu 1, für `brand` 3 zu 1. Farben deshalb als `#rrggbb` schreiben.

Themes ohne neues Bauen hinzuzufügen kommt in Etappe 8.

## Kartenansicht wählen

Das optionale Feld `layout` auf der obersten Ebene von [GPU.Squad](../themes/gpu-squad/theme.json) wählt mit dem Wert `"squad"` die Frontansicht. Ohne dieses Feld bleibt die bisherige Ansicht mit Flachbandkabeln aktiv. Jede Ansicht speichert ihre Fensteraufteilung getrennt im Browser.

[SquadCard](../web/src/machine/SquadCard.tsx) zeigt die Last am Ring und die gemeldete Speicherbelegung am Balken. Beim Zeigen auf ein freies Modell oder beim Ziehen erscheinen die geplanten Schichten und der Platzbedarf. Die Drehung ist verlangsamt und steht bei reduzierter Bewegung still. Das [Stylesheet](../web/src/styles/squad.css) verwendet die Farben aus dem Theme. Weitere Ansichten erfordern Änderungen im Webprojekt.

[Orbit](../themes/orbit/theme.json) und [Orbit Dunkel](../themes/orbit-dark/theme.json) verwenden beide `"layout": "orbit"`. Die Palette und `scheme` bestimmen die helle oder dunkle Darstellung. Beim Wechsel bleiben die Fenster und die Menüseite erhalten.

Der [Chip](../web/src/machine/OrbitChip.tsx) zeigt den belegten Grafikspeicher in fünf Stufen zu je 20 Prozent. Eine teilweise gefüllte Stufe hat eine entsprechend kurze Leuchtkante. Beim Ziehen eines Modells zeigt „Vorschau“ die geplante Belegung. Ein Klick auf den Chip öffnet die [Messwerte und Modellanteile](../web/src/machine/OrbitCard.tsx). Geschätzte Schichtzahlen sind mit ≈ gekennzeichnet.

Im [Orbit-Stylesheet](../web/src/styles/orbit.css) wechselt die seitliche Navigation auf schmalen Bildschirmen an den unteren Rand. Die Einstellung links/rechts bleibt unabhängig von oben/unten in den anderen Ansichten erhalten. Die Fensterpositionen liegen unter `dock-orbit-1`.

Nach dem Bau unter Einstellungen → Darstellung → Theme auswählen.
