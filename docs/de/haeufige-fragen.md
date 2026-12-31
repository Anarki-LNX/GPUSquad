# Häufige Fragen

[Zurück zur Übersicht](../../README.md) · [English](../en/faq.md)

**Warum heißt alles noch kiserver?**
Das war der alte Name. Sichtbar ist schon GPUSquad, aber Befehl, Dienste und Ordner ziehen erst später um. Bestehende Installationen müssen dabei umgezogen werden, das wollen wir nicht nebenbei machen.

**Läuft das unter Windows oder macOS?**
Der Server und der Kartenhelfer nicht. Zum Bedienen genügt ein Browser auf einem beliebigen Gerät.

**Geht es mit Docker?**
Dafür gibt es nichts Fertiges. GPUSquad richtet sich über systemd ein.

**Kann ich Ollama oder LM Studio benutzen?**
Als Motor nicht, das ist llama.cpp. Ein Programm mit OpenAI-Schnittstelle lässt sich aber als externes Modell eintragen. Ausprobiert haben wir das mit diesen beiden nicht.

**Welche Karten soll ich kaufen?**
Eine Empfehlung können wir nicht geben, wir kennen nur unsere eigenen. Mehr alte Karten bringen Platz für größere Modelle, aber kaum Tempo. Rechne auch Strom, Riser und Netzteil mit.

**Brauche ich ROCm oder CUDA?**
Nein. Gerechnet wird über Vulkan, das bringt der normale Grafiktreiber mit.

**Kann ich AMD und Nvidia mischen?**
Ja, über das Heimnetz läuft das bei uns. Beide zusammen in einem Rechner haben wir nicht geprüft.

**Rechnen fünf Karten fünfmal so schnell wie eine?**
Nein. Die Karten rechnen nacheinander. Mehr Karten heißt mehr Platz. Warum, steht unter [Modelle](modelle.md#wie-ein-modell-auf-mehrere-karten-kommt).

**Wie gut sind die Antworten?**
Das hängt vom Modell ab. Wir haben nur wenige Aufgaben verglichen und daraus kein Urteil abgeleitet. Die Modelle machten dabei auch Rechen- und Sprachfehler. Prüf alles, was wichtig ist.

**Was kostet der Strom?**
Den Verbrauch des ganzen Rechners haben wir nicht gemessen. Unsere RX 570 melden unter Last je rund 149 Watt. Miss am besten selbst an der Steckdose, im Leerlauf und unter Last.

**Bleibt mein Text zu Hause?**
Mit einem lokalen Modell und „Internet aus“: ja. Die ganze Liste steht unter [Benutzer und Sicherheit](benutzer-und-sicherheit.md#was-verlässt-dein-haus).

**Kann ich von unterwegs zugreifen?**
Nicht über eine Freigabe im Router. Ein eigenes VPN, zum Beispiel WireGuard im Router, ist der bessere Weg. Ausprobiert haben wir das nicht.

**Können mehrere Leute gleichzeitig arbeiten?**
Jeder hat sein Konto und seine Gespräche. Fragen an dasselbe Modell kommen nacheinander dran. Mit vielen Personen ist es nicht erprobt.

**Funktioniert es auf dem Handy?**
Die Seite öffnet sich im Browser und passt sich kleinen Bildschirmen an. Gründlich geprüft ist das noch nicht.

**Kann das Modell aus meinen Gesprächen lernen?**
Nein. Modelle ändern sich durch Benutzung nicht. Projekte halten Wissen in Textdateien fest, die der Agent vor jedem Auftrag liest.

**Muss ich nach einem Update alles neu laden?**
Meist nicht. Ändert sich der Rechenteil, sagt es das Update vorher.

**Darf ich GPUSquad beruflich nutzen?**
Die [AGPL-3.0](../../LICENSE) verbietet das nicht. Beachte die Lizenzen der Modelle. Bei 0.1.0 raten wir davon ab, etwas Wichtiges darauf aufzubauen.
