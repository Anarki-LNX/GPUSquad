#!/bin/bash
# Richtet den Kartenhelfer auf einem PC oder Laptop mit Linux ein.
# Aufruf im entpackten Ordner, als normaler Benutzer: bash einrichten.sh ADRESSE_DES_KI_SERVERS
# Ohne Start beim Hochfahren: bash einrichten.sh ADRESSE von-hand. Dann schaltet man ihn mit
#   karte-leihen.sh oder dem Eintrag "Karte leihen" im Programmmenue an und aus.
# Rueckweg: bash einrichten.sh weg
set -euo pipefail
[ "$(id -u)" != 0 ] || { echo "Bitte ohne sudo starten, das Passwort wird bei Bedarf gefragt."; exit 1; }
ZIEL=$HOME/.local/share/kartenhelfer/programm
DIENST=$HOME/.config/systemd/user/kartenhelfer.service
MENUE=$HOME/.local/share/applications/kartenhelfer.desktop
if [ "${1:-}" = weg ]; then
  systemctl --user disable --now kartenhelfer || true
  rm -rf "$ZIEL" "$DIENST" "$MENUE"; systemctl --user daemon-reload
  # Die Regeln stammen von diesem Skript. Von hinten, weil sich die Nummern sonst verschieben.
  if command -v ufw >/dev/null && sudo ufw status | grep -q '^50052/tcp'; then
    for N in $(sudo ufw status numbered | sed -n 's/^\[ *\([0-9]*\)\] 50052\/tcp .*/\1/p' | sort -rn); do sudo ufw --force delete "$N"; done
  fi
  echo "Entfernt, auch die Firewall-Regeln fuer Port 50052. Der Code liegt noch in ~/.local/share/kartenhelfer."; exit 0
fi
SERVER=${1:?Adresse des KI-Servers fehlt}
[[ $SERVER =~ ^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "Das ist keine Adresse: $SERVER"; exit 1; }
HIER=$(dirname "$(readlink -f "$0")")
echo "1. Grafikkarte"
command -v vulkaninfo >/dev/null || { echo "vulkaninfo fehlt, wird installiert."; sudo pacman -S --needed vulkan-tools; }
vulkaninfo --summary 2>/dev/null | grep -E 'deviceName|driverName' || { echo "Keine Grafikkarte ueber Vulkan gefunden."; exit 1; }
if command -v nvidia-smi >/dev/null; then nvidia-smi --query-gpu=name,memory.total,memory.used,driver_version --format=csv,noheader; fi
echo "2. Programm"
systemctl --user stop kartenhelfer 2>/dev/null || true
mkdir -p "$ZIEL" "$(dirname "$DIENST")"; chmod 700 "$HOME/.local/share/kartenhelfer"
cp -a "$HIER"/{kartenhelfer,ggml-rpc-server} "$HIER"/libggml* "$HIER"/*.sh "$ZIEL/"
LD_LIBRARY_PATH=$ZIEL "$ZIEL/ggml-rpc-server" --help >/dev/null 2>&1 || { echo "Das Rechenprogramm startet hier nicht:"; LD_LIBRARY_PATH=$ZIEL "$ZIEL/ggml-rpc-server" --help 2>&1 | tail -3; exit 1; }
cat > "$DIENST" <<E
[Unit]
Description=Kartenhelfer: leiht die Grafikkarte dieses Rechners dem KI-Server

[Service]
ExecStart=%h/.local/share/kartenhelfer/programm/kartenhelfer
Restart=on-failure
RestartSec=5
UMask=0077
Nice=5

[Install]
WantedBy=default.target
E
echo "3. Firewall, nur $SERVER darf an den Kartenhelfer"
if command -v ufw >/dev/null && sudo ufw status | grep -q '^Status: active'; then
  rein() { sudo ufw insert 1 "$@" || sudo ufw "$@"; }
  sudo ufw status | grep -q '^50052/tcp .*DENY' || rein deny proto tcp from 0.0.0.0/0 to any port 50052
  sudo ufw status | grep -q "^50052/tcp .*ALLOW .*$SERVER" || rein allow proto tcp from "$SERVER" to any port 50052
else
  echo "Hier laeuft keine ufw-Firewall. Der Helfer verlangt trotzdem immer den Code."
fi
systemctl --user daemon-reload
if [ "${2:-}" = von-hand ]; then
  echo "4. Dienst, startet nur von Hand"
  systemctl --user disable kartenhelfer 2>/dev/null || true
  mkdir -p "$(dirname "$MENUE")"
  printf '[Desktop Entry]\nType=Application\nName=Karte leihen\nComment=Grafikkarte dem KI-Server leihen, an und aus\nExec=bash "%s"\nIcon=video-display\nTerminal=false\nCategories=System;\n' "$ZIEL/karte-leihen.sh" > "$MENUE"
else
  echo "4. Dienst, startet beim Hochfahren"
  sudo loginctl enable-linger "$USER"
  systemctl --user enable kartenhelfer
fi
systemctl --user restart kartenhelfer; sleep 2
echo "Beim Hochfahren: $(systemctl --user is-enabled kartenhelfer || true)"
systemctl --user is-active kartenhelfer; journalctl --user -u kartenhelfer -n 4 --no-pager -o cat
echo; echo "Adresse dieses Rechners:"; ip -4 -br addr | grep UP
for N in /sys/class/net/*; do [ -e "$N/speed" ] && [ "$(cat "$N/operstate")" = up ] && echo "$(basename "$N"): $(cat "$N/speed" 2>/dev/null || echo WLAN) Mbit/s"; done || true
echo HELFER-ENDE
