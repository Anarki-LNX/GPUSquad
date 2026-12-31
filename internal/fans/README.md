# fans

Mindestdrehzahl der Lüfter je Karte. Läuft als eigener Dienst mit root-Rechten, weil nur root die Lüfter stellen darf. Der Server und der Kartenhelfer schreiben nur ihren Wunsch in eine Datei, der Dienst liest daraus nichts als Kartennummern und Prozente.

- Neuere AMD-Karten halten den Mindestwert selbst (`gpu_od/fan_ctrl`), ihre eigene Regelung läuft darüber weiter. Der Kernel muss das freigeben (`amdgpu.ppfeaturemask` mit Bit 0x4000).
- Ältere bekommen alle zwei Sekunden den größeren Wert aus Wunsch und Hitzekurve (`curve`). Ab 75 °C laufen sie immer voll.
- Ohne Wunsch, ohne Temperatur und beim Beenden regelt die Karte wieder allein.
- Auf dem Server hält derselbe Dienst den Prozessor auf vollem Takt (`Awake`), beim Beenden spart er wieder Strom.
