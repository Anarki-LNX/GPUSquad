# Projektseite

Reines HTML, CSS und etwas eigenes JavaScript. Kein Bauschritt, keine fremden Server. Zum Ansehen `index.html` im Browser öffnen.

| Datei | Inhalt |
|---|---|
| `index.html`, `en/index.html` | die Seite auf Deutsch und Englisch, bitte immer beide ändern |
| `impressum.html`, `datenschutz.html`, `en/legal-notice.html`, `en/privacy.html` | Rechtstexte, **noch mit Platzhaltern** |
| `css/seite.css`, `js/seite.js` | Gestaltung, Lüfter, Rennen und Squad-Rechner |
| `bilder/teilen-*.png` | Vorschaubilder beim Teilen |

## Vor dem Veröffentlichen

1. Alle gelb markierten Platzhalter in den vier Rechtstexten ausfüllen und die Klasse `platzhalter` dort entfernen.
2. Offene Punkte in [PRUEFBERICHT.md](PRUEFBERICHT.md) ansehen.

## Auf GitHub Pages stellen

GitHub Pages kann von sich aus nur den Hauptordner oder `docs/` ausliefern, deshalb übernimmt das ein kleiner Ablauf.

1. Im Repo unter Settings, Pages, Source **GitHub Actions** wählen.
2. Diese Datei als `.github/workflows/seite.yml` anlegen. Vorher prüfen, ob es neuere Fassungen der vier Aktionen gibt.
3. Unter Actions, Seite den Ablauf von Hand starten. Er bricht ab, solange noch Platzhalter da sind.

```yaml
name: Seite
on: workflow_dispatch
permissions: { contents: read, pages: write, id-token: write }
concurrency: { group: pages }
jobs:
  seite:
    runs-on: ubuntu-latest
    environment: { name: github-pages, url: "${{ steps.pages.outputs.page_url }}" }
    steps:
      - uses: actions/checkout@v4
      - name: Rechtstexte vollständig?
        run: "! grep -rln 'class=\"platzhalter\"' website --include='*.html'"
      - run: rm website/README.md website/PRUEFBERICHT.md
      - uses: actions/configure-pages@v5
      - uses: actions/upload-pages-artifact@v3
        with: { path: website }
      - id: pages
        uses: actions/deploy-pages@v4
```

Die Adresse ist dann `https://anarki-lnx.github.io/GPUSquad/`. Heißt das Repo anders oder kommt eine eigene Domain dazu, müssen die vollen Adressen im Kopf der HTML-Dateien, in `sitemap.xml` und die Pfade in `404.html` angepasst werden.

Das Bild für die Vorschaukarte des Repos liegt in `docs/bilder/social-1280x640.png`. Hochladen unter Settings, General, Social preview.
