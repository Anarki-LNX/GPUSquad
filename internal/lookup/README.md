# lookup

Was ein Modell im Gespräch nachschlagen darf: im Internet suchen (`search.go`), eine Seite als Text lesen (`page.go`) und genau rechnen (`calc.go`).

- Die Suche ist ein eigenes SearXNG auf diesem Rechner, siehe [suche-einrichten.sh](../../installation/suche-einrichten.sh).
- `Read` erreicht nur öffentliche Adressen, nie den eigenen Rechner oder das Heimnetz, auch nicht über eine Weiterleitung.
- Welche Adressen ein Modell überhaupt öffnen darf, entscheidet `internal/api/skills.go`.
