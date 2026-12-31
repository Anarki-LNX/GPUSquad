#!/bin/bash
# Schaltet den Kartenhelfer an oder aus, je nachdem, was gerade ist.
sag() { echo "$1"; command -v notify-send >/dev/null && notify-send -a "Karte leihen" "$1" "$2"; true; }
# Mit eigenem Konto (eigenes-konto.sh) ist er ein Dienst des Systems, sonst einer des Benutzers.
if [ -e /etc/systemd/system/kartenhelfer.service ]; then ART=(); WO="journalctl -u kartenhelfer"; else ART=(--user); WO="journalctl --user -u kartenhelfer"; fi
if systemctl "${ART[@]}" is-active --quiet kartenhelfer; then
  systemctl "${ART[@]}" stop kartenhelfer
  sag "Karte gehoert wieder dir" "Ein Modell, das darauf lag, wird am KI-Server entladen."
else
  systemctl "${ART[@]}" start kartenhelfer; sleep 1
  if systemctl "${ART[@]}" is-active --quiet kartenhelfer; then sag "Karte ist verliehen" "Der KI-Server kann jetzt darauf rechnen."; else sag "Das hat nicht geklappt" "Mehr dazu: $WO"; fi
fi
