# 003 Die Ampel rechnet nur der Server (29.12.2026)

Ob ein Modell passt, steht an genau einer Stelle: `MakePlan` in [plan.go](../../internal/engines/plan.go). Die Oberfläche bekommt fertige Pläne für jede Kombination aus Modell und Startkarte. So können Browser, Terminal und fremde Programme nie verschiedene Antworten geben.

Neben dem Speicher der Karten zählt auch der Arbeitsspeicher. Fehlt ein Messwert, ist die Antwort „unbekannt“ und nicht „passt“.
