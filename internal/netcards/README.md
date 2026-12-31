# netcards

Grafikkarten anderer Rechner im Heimnetz rechnen hier mit. Dort läuft nur der [Kartenhelfer](../../cmd/kartenhelfer/README.md), die Modelle bleiben auf diesem Rechner.

- `helper.go` ist die Seite des Helfers: Kartenwerte zeigen und Verbindungen zum Rechenprogramm durchreichen, beides verschlüsselt und nur mit Code.
- `hub.go` liest die Werte und öffnet die Verbindungen für den Motor. Nach der Installation läuft das als eigener Dienst `kiserver-karten` (`service.go`), damit Modelle beim Update des Servers weiterlaufen.
- `list.go` merkt sich im Server die verbundenen Rechner und sagt sie dem Dienst.

Der Motor hat kein Netz. Er bietet nur auf sich selbst Anschlüsse an, und der Server verbindet jeden davon mit genau einer eingetragenen Karte, siehe `internal/motor/cards.go`.
