#!/bin/bash
# Richtet die eigene Suche fuer den Chat ein: SearXNG, nur auf diesem Rechner erreichbar.
# Aufruf: sudo bash suche-einrichten.sh        Rueckweg: sudo bash suche-einrichten.sh weg
set -euo pipefail
[ "$(id -u)" = 0 ] || { echo "Bitte mit sudo starten."; exit 1; }
STAND=66aa12c6f5fa1a76d4be1918c6c1cd296f18a749
ZIEL=/srv/kiserver/suche
DIENST=/etc/systemd/system/kiserver-suche.service
if [ "${1:-}" = weg ]; then
  systemctl disable --now kiserver-suche 2>/dev/null || true
  rm -f "$DIENST"; rm -rf "$ZIEL"; systemctl daemon-reload; echo "Suche entfernt."; exit 0
fi
# Laden und Bauen macht ein Konto ohne Rechte, root legt nur das Ergebnis ab.
# Es arbeitet nur in BAU. Alles andere gehoert von Anfang an root.
NEU="$ZIEL.neu"; BAU="$NEU/bau"; rm -rf "$NEU"; install -d -m 755 "$NEU"; install -d -m 755 -o nobody "$BAU"
als() { runuser --user nobody -- env HOME="$BAU" PIP_NO_CACHE_DIR=1 "$@"; }
echo "1. Programm laden"
als git -c init.defaultBranch=main init -q "$BAU/programm"
als git -C "$BAU/programm" fetch -q --depth 1 https://github.com/searxng/searxng "$STAND"
als git -C "$BAU/programm" checkout -q FETCH_HEAD
echo "2. Bausteine laden"
als python3 -m venv --copies "$BAU/python"
als "$BAU/python/bin/pip" install -q --disable-pip-version-check --only-binary :all: --target "$BAU/bausteine" -r "$BAU/programm/requirements.txt" -r "$BAU/programm/requirements-server.txt"
rm -rf "$BAU/programm/.git" "$BAU/python"
# Erst gehoert alles root, dann kommt es an seinen Platz.
chown -Rh root:root "$BAU"; chmod -R u=rwX,go=rX "$BAU"
mv "$BAU/programm" "$BAU/bausteine" "$NEU/"; rm -rf "$BAU"
# Das Geheimnis liest nur root, systemd reicht die Datei an den Dienst weiter.
install -m 600 /dev/null "$NEU/settings.yml"
cat > "$NEU/settings.yml" <<'S'
use_default_settings: true
general: {instance_name: "Suche", debug: false, enable_metrics: false}
search: {formats: [json], default_lang: "de", safe_search: 0}
server: {bind_address: "127.0.0.1", port: 8888, limiter: false, image_proxy: false, public_instance: false, secret_key: "GEHEIM"}
S
sed -i "s/GEHEIM/$(openssl rand -hex 32)/" "$NEU/settings.yml"
echo "3. Dienst"
systemctl stop kiserver-suche 2>/dev/null || true
rm -rf "$ZIEL.alt"; if [ -e "$ZIEL" ]; then mv "$ZIEL" "$ZIEL.alt"; fi
mv "$NEU" "$ZIEL"
cat > "$DIENST" <<E
# Die Suche fuer den Chat. Eigenes Wegwerf-Konto, sieht weder Benutzerordner noch
# Projekte und erreicht das Heimnetz nicht, nur das Internet.
[Unit]
Description=KI-Server, Suche im Internet
After=network-online.target
Wants=network-online.target

[Service]
DynamicUser=yes
ExecStart=/usr/bin/python3 -m granian --interface wsgi --host 127.0.0.1 --port 8888 --workers 1 --blocking-threads 4 searx.webapp:app
LoadCredential=settings.yml:$ZIEL/settings.yml
Environment=PYTHONPATH=$ZIEL/bausteine:$ZIEL/programm SEARXNG_SETTINGS_PATH=%d/settings.yml PYTHONDONTWRITEBYTECODE=1 HOME=/tmp
WorkingDirectory=$ZIEL/programm
Restart=always
RestartSec=5
MemoryMax=600M
PrivateTmp=yes
ProtectSystem=strict
ProtectHome=yes
InaccessiblePaths=-/srv/kiserver/projekte -/srv/kiserver/sicherungen -/srv/kiserver/modelle
PrivateDevices=yes
ProtectKernelTunables=yes
ProtectControlGroups=yes
RestrictNamespaces=yes
RestrictAddressFamilies=AF_INET AF_INET6 AF_UNIX AF_NETLINK
IPAddressDeny=10.0.0.0/8 172.16.0.0/12 192.168.0.0/16 169.254.0.0/16 fc00::/7 fe80::/10
CapabilityBoundingSet=
LockPersonality=yes

[Install]
WantedBy=multi-user.target
E
# Fragt dieser Rechner Namen direkt beim Router ab, muss die Suche ihn erreichen.
for N in $(awk '$1=="nameserver"{print $2}' /etc/resolv.conf); do sed -i "/^IPAddressDeny=/i IPAddressAllow=$N" "$DIENST"; done
systemctl daemon-reload
systemctl enable -q kiserver-suche
systemctl restart kiserver-suche
echo "4. Probe"
for _ in $(seq 30); do
  if curl -sf -m 20 'http://127.0.0.1:8888/search?q=wetter&format=json' | grep -q '"url"'; then rm -rf "$ZIEL.alt"; echo "Die Suche laeuft."; echo SUCHE-ENDE 0; exit 0; fi
  sleep 1
done
echo "Die Suche antwortet nicht:"; journalctl -u kiserver-suche -n 15 --no-pager -o cat
echo SUCHE-ENDE 1; exit 1
