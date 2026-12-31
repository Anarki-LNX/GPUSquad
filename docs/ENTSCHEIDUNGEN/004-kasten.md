# 004 Git und Agenten nur im Kasten (29.12.2026)

Die unabhängige Prüfung hat gezeigt: Ein Agent konnte ein Git-Unterprojekt mit eigener Konfiguration anlegen, deren Programme danach außerhalb des Kastens liefen. Deshalb läuft jeder Git-Aufruf in bubblewrap ohne Netz, nicht nur die Befehle des Agenten. Ohne bubblewrap gibt es keine Projekte, statt sie ungeschützt anzubieten.
