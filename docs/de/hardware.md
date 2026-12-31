# Hardware für alte Mining-Karten

[Zurück zur Übersicht](../../README.md) · [English](../en/hardware.md)

Alte Mining-Karten sind für KI interessant, weil sie viel Grafikspeicher für wenig Geld bringen. Diese Seite sammelt, was wir an unserem eigenen Aufbau gelernt haben. Es ist **ein** Rechner. Dein Aufbau kann sich anders verhalten.

> **Sicherheit zuerst.** Zieh den Netzstecker, bevor du Karten, Riser oder Kabel anfasst. Mehrere Karten ziehen unter Last mehrere hundert Watt. Schlechte Kabel und Adapter können schmelzen oder brennen. Lass einen neuen Aufbau in den ersten Stunden nicht unbeaufsichtigt. Bist du dir bei der Elektrik unsicher, frag jemanden, der sich auskennt.

## Unser Aufbau

| Teil | Bei uns |
|---|---|
| Karten | vier Radeon RX 570 mit je 8 GB |
| Prozessor | Intel Core i5-7600K, vier Kerne |
| Arbeitsspeicher | 16 GB |
| Anbindung | jede Karte über einen Riser mit einer PCIe-Leitung |
| System | CachyOS ohne grafische Oberfläche |
| Modelle | auf einer eigenen SSD |

## Wie viel Speicher bleibt übrig?

Entscheidend ist der Grafikspeicher aller Karten zusammen. GPUSquad lässt auf jeder Karte 1 GB frei. Von einer Karte mit 8 GB bleiben also rund 7 GB. Vier davon ergeben etwa 28 GB für Modell und Gespräch.

Mehr alte Karten bringen **mehr Platz, aber kaum mehr Tempo**. Sie rechnen nacheinander und nicht gleichzeitig. Warum das so ist, steht unter [Modelle](modelle.md).

## Riser

Ein Riser ist eine kleine Steckkarte mit Kabel, die eine Grafikkarte vom Mainboard weg verlegt.

- **Versorge Riser nie über SATA-Adapter.** SATA-Stecker sind für so viel Strom nicht gebaut. Es besteht Brandgefahr.
- Jeder Riser bekommt **einen eigenen Stecker**. Hat er mehrere Anschlüsse, ist trotzdem nur einer gedacht. Sieh in seiner Anleitung nach.
- Höchstens **zwei Riser an einem Molex-Kabel**.
- Eine einzelne PCIe-Leitung genügt zum Rechnen. Nur das Laden dauert länger. Rechne bei großen Modellen mit ein paar Minuten.

An einem unserer Steckplätze fielen nacheinander zwei verschiedene Karten aus, bei nur 37 °C. Verdächtig ist dort der Riser, bewiesen ist es nicht. Fällt eine Karte wiederholt aus, tausch deshalb Riser und Kabel, bevor du die Karte wegwirfst.

## Netzteil und Strom

- Unsere RX 570 sind auf 150 Watt eingestellt und meldeten unter Last auch rund 149 Watt. Das ist der Wert der Karte. Was der ganze Rechner aus der Steckdose zieht, haben wir nicht gemessen.
- Rechne grob: Zahl der Karten mal 150 Watt, dazu Prozessor und Mainboard, dazu reichlich Reserve. Bei anderen Karten nimmst du deren Wert.
- Mach vor dem Aufbau einen **Steckplan**: Welcher Stecker versorgt welche Karte und welchen Riser? Oft ist nicht die Wattzahl knapp, sondern die Zahl der Stecker.
- Manche Mainboards brauchen ab zwei Karten einen **zusätzlichen Stromstecker**. Das steht im Handbuch.
- Nimm bei Netzteilen mit steckbaren Kabeln nur die Kabel, die dazugehören. Gleiche Stecker können anders belegt sein.

## Kühlung und Lüfter

Karten aus dem Mining sind oft jahrelang gelaufen. Prüf jede einzeln.

- **Drehen beide Räder?** Schau hin. Die gemeldete Drehzahl hilft nicht immer: Eine unserer Karten meldete Stillstand, obwohl ein Lüfter lief und nur der andere defekt war.
- **Wird die Karte schnell heiß?** Eine unserer Karten hatte nach 20 Sekunden schon 81 °C. Der Kühler hatte keinen Kontakt zum Chip. Dann helfen neue Wärmeleitpaste und ein sauber sitzender Kühler.
- Zum Vergleich: Unsere gesunden Karten lagen nach einer Minute Volllast zwischen 57 und 68 °C, beim Malen von Bildern bei bis zu 79 °C.
- Lass Luft zwischen den Karten.

In den **Einstellungen** unter **Lüfter** wählst du je Karte Auto oder eine Mindestdrehzahl von 25, 50, 75 oder 100 Prozent. Nur Admins dürfen das.

- Bei älteren AMD-Karten steigt die Drehzahl mit der Temperatur weiter an. Ab 75 °C laufen die Lüfter voll. Diese Regel gilt **nur, wenn du eine Mindestdrehzahl gewählt hast**. Bei Auto regelt die Karte allein.
- Neuere AMD-Karten (ab der Reihe RX 7000) halten den Mindestwert selbst. Der Linux-Kern muss das freigeben.
- Bei Nvidia-Karten und in Laptops lassen sich die Lüfter nicht einstellen.
- Beendet sich der Dienst, regeln die Karten wieder selbst.

Die Übersicht warnt, wenn der Lüfter einer heißen Karte stillsteht. Eine automatische Abschaltung bei Hitze hat GPUSquad **nicht**. Darum kümmert sich nur der Schutz der Karte selbst.

## Karten einzeln in Betrieb nehmen

1. Bau **eine** Karte ein und starte den Rechner.
2. Sieh nach, ob sie erkannt wird: `vulkaninfo --summary`
3. Lade ein kleines Modell nur auf diese Karte und lass es einige Minuten schreiben. Beobachte Temperatur und Lüfter.
4. Such im Protokoll des Kerns nach Fehlern: `sudo journalctl -k | grep -i amdgpu`
5. Schalte aus, zieh den Stecker und bau die nächste ein.

Schreib auf jede Karte eine Nummer. Fällt eine aus, rücken die Nummern in der Oberfläche auf. Dann hilft dir die Aufschrift.

## Takt, Spannung und BIOS

GPUSquad ändert **nichts** an Takt, Spannung, Leistungsgrenze oder BIOS deiner Karten. Manche Mining-Karten haben noch ein verändertes BIOS mit hohem Speichertakt. Beim Rechnen von KI kann das zu Fehlern führen. Der Entwickler von [Rosetta-Valight](https://github.com/yuyoi/Rosetta-Valight) beschreibt so einen Fall. Schreibt eine Karte Unsinn oder stürzt ab, stell sie auf die Werte des Herstellers zurück.

## Arbeitsspeicher

16 GB reichen für den Anfang. Manche Modelle bringen eine große Nachschlagetabelle mit, die GPUSquad im Arbeitsspeicher hält. Bei Qwen4 35B-A3B in der Fassung UD-Q4_K_M sind das rund 11 GB. Daneben bleibt bei 16 GB kaum Platz für anderes. Willst du gleichzeitig Bilder malen, plane lieber 32 GB ein.

## Netzwerk

Ein Kabel mit 1 Gbit/s genügt, auch für Karten von PC und Laptop. Lädt ein Modell ungewöhnlich langsam, prüfe die Geschwindigkeit der Leitung. Bei uns lief eine Verbindung wegen eines schlechten Kabels nur mit 10 statt 1000 Mbit/s:

```bash
cat /sys/class/net/*/speed
```
