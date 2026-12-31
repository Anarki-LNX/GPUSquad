# Ideen

Gesammelt, nicht beschlossen.

- Bilder auf dem Haupt-PC (Bildmacher), Texte auf dem Rig, beides aus einer Oberfläche
- Ehrlichkeitstest für Modelle: Fangfragen zu Dingen, die es nicht gibt
- Anzeige, ob ein bekannter Fehler ein Modell auf dieser Kartenart betrifft, mit Verweis auf die Meldung
- Name eines Rechners in der Oberfläche ändern
- Plugins, Themes ohne neues Bauen, CUDA als zweiter Motor, Pakete für Arch, Debian und Fedora
- Ruhezustand nach Leerlauf und Aufwecken über das Netz
- **Befehle von Agenten ohne Heimnetz:** Ein erlaubter Befehl mit Netz erreicht heute auch Geräte zu Hause, das steht in der Frage. Der Kasten (bubblewrap) kennt nur „Netz ganz“ oder „kein Netz“. Sauber ginge es ohne neue Abhängigkeit mit einem zweiten Dienst je Person, `kiserver-netz@.service`: gleiches Konto, aber `IPAddressDeny=` für alle Heimnetze und mit `IPAddressAllow=` nur der Namensserver, so wie schon bei der Suche. Der Dienst der Terminals gäbe erlaubte Befehle über einen Socket dorthin ab. Die Terminals selbst blieben unberührt. Aufwand: neuer Dienst, Rechte am Socket, Einrichtung je Person, Prüfung mit echtem Heimnetz
