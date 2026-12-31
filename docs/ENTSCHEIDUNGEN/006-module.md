# 006 Neue Funktionen sind Module, zuerst nur eigene (31.12.2026)

Wer eine Funktion nicht braucht, soll sie ausschalten können: kein Menüpunkt, keine Adresse, kein Dienst, kein belegter Speicher. Der kleine Anschluss im Programm bleibt dabei liegen, das sind wenige Kilobyte.

- **Nur eigene Module.** Ihre Beschreibungen stecken im Programm. Fremden Code sicher einzusperren und dauernd zu prüfen, können wir nicht leisten.
- **Der Server bekommt keine Rechte über Dienste.** systemd hält den Anschluss und startet den Dienst mit der ersten Anfrage. Beim Ausschalten bittet der Server den Dienst zu enden und fragt danach nicht mehr. Deshalb bleibt er auch nach einem Neustart aus.
- **Eingerichtet wird nur mit einem Befehl am Gerät.** root nimmt nur Dateien, deren Prüfsumme im Programm steht.
- **Module selbst sind Kern:** Ohne sie ließe sich kein anderes ausschalten.
