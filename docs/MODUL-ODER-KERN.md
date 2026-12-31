# Modul oder Kern?

Jede neue Funktion beantwortet diese Fragen in höchstens zehn Zeilen, bevor jemand sie baut. Im Zweifel ist es ein Modul.

1. Läuft GPUSquad ohne die Funktion sinnvoll weiter? **Ja: Modul.** Nein: weiter mit 2.
2. Geht es um Anmeldung, Rechte, Karten, Motor, Text-Chat, Sicherung oder Update? Nur dann darf es **Kern** sein, mit einem Satz Begründung in den [Entscheidungen](ENTSCHEIDUNGEN/README.md).
3. Verbessert es nur etwas Vorhandenes? Dann gehört es dorthin und wird kein neues Modul.
4. Braucht es Download, Dauerlauf, Karte oder ein fremdes Programm? Ja: eigener Dienst. Nein: nur ein Schalter.
5. Steht alles in der Beschreibung: Größe, Speicher, Rechte, Lizenz, wo die Daten bleiben, beide Sprachen?
6. Ausgeschaltet geprüft: kein Dienst, kein Download, kein Menüpunkt, keine Adresse, kein belegter Speicher? Auch nach einem Neustart?
7. Ausschalten mitten in der Arbeit geprüft: Wird vorher gefragt, und ist danach nichts kaputt?
8. Entfernen und Rückweg geprüft? Läuft der Rest weiter, wenn das Modul abstürzt?

Fehlerbehebungen und Themes brauchen die Liste nicht. Wie man ein Modul baut, steht in [Modul bauen](PLUGIN-BAUEN.md).
