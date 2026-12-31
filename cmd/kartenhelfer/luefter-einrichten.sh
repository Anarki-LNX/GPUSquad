#!/bin/bash
# Richtet auf einem PC oder Laptop den Dienst fuer die Luefter ein.
# Aufruf: sudo bash luefter-einrichten.sh BENUTZER
# Rueckweg: sudo bash luefter-einrichten.sh BENUTZER weg
set -euo pipefail
[ "$(id -u)" = 0 ] || { echo "Bitte mit sudo starten."; exit 1; }
HEIM=$(getent passwd "${1:?Benutzername fehlt}" | cut -d: -f6)
DIENST=/etc/systemd/system/kartenhelfer-luefter.service
KERNEL=/etc/modprobe.d/kartenhelfer-amdgpu.conf
ABBILD() { if command -v limine-mkinitcpio >/dev/null; then limine-mkinitcpio; else mkinitcpio -P; fi; }
if [ "${2:-}" = weg ]; then
  systemctl disable --now kartenhelfer-luefter || true
  rm -f "$DIENST" /usr/local/lib/kartenhelfer/kartenhelfer
  if [ -e "$KERNEL" ]; then rm "$KERNEL"; ABBILD; fi
  systemctl daemon-reload; echo "Entfernt. Der Kernel ist nach einem Neustart wieder wie vorher."; exit 0
fi
# Eigene Kopie, die nur root aendern kann: root darf nichts aus einem Benutzerordner starten.
install -D -m 755 -o root -g root "$(dirname "$(readlink -f "$0")")/kartenhelfer" /usr/local/lib/kartenhelfer/kartenhelfer
cat > "$DIENST" <<E
[Unit]
Description=Kartenhelfer, Luefter

[Service]
ExecStart=/usr/local/lib/kartenhelfer/kartenhelfer luefter -datei $HEIM/.local/share/kartenhelfer/luefter.json
ExecStopPost=/usr/local/lib/kartenhelfer/kartenhelfer luefter -auto -datei $HEIM/.local/share/kartenhelfer/luefter.json
Restart=always
RestartSec=2
RuntimeDirectory=kartenhelfer-luefter
PrivateNetwork=yes
NoNewPrivileges=yes
ProtectSystem=strict
ProtectHome=read-only
PrivateTmp=yes
CapabilityBoundingSet=CAP_DAC_READ_SEARCH CAP_DAC_OVERRIDE

[Install]
WantedBy=multi-user.target
E
systemctl daemon-reload
systemctl enable kartenhelfer-luefter
systemctl reset-failed kartenhelfer-luefter 2>/dev/null || true # auch nach vielen Fehlstarts
systemctl restart kartenhelfer-luefter
# Neuere AMD-Karten (ab RDNA3) geben ihre Luefter erst mit dieser Kernel-Einstellung frei.
NEU=0
for D in /sys/bus/pci/drivers/amdgpu/0000:*; do
  G=$(cat "$D/ip_discovery/die/0/GC/0/major" 2>/dev/null || echo 0)
  if [ "$G" -ge 11 ] && [ ! -e "$D/gpu_od/fan_ctrl/fan_minimum_pwm" ]; then NEU=1; fi
done
if [ $NEU = 1 ]; then
  ALT=$(cat /sys/module/amdgpu/parameters/ppfeaturemask)
  ZEILE=$(printf 'options amdgpu ppfeaturemask=0x%x' $(( ALT | 0x4000 )))
  if [ "$(cat "$KERNEL" 2>/dev/null)" != "$ZEILE" ]; then echo "$ZEILE" > "$KERNEL"; echo "$ZEILE"; ABBILD; fi
  echo "Bitte den Rechner einmal neu starten, danach lassen sich die Luefter stellen."
fi
sleep 2; echo "Dienst: $(systemctl is-active kartenhelfer-luefter)"
echo LUEFTER-ENDE
