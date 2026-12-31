#!/bin/bash
# Laesst den Kartenhelfer unter einem eigenen Konto laufen, das fast nichts darf: Es sieht
# keine Benutzerordner, schreibt nur in seinen Ordner und erreicht nur den KI-Server.
# Vorher muss er mit einrichten.sh laufen. Der Code bleibt derselbe.
# Aufruf:  sudo bash eigenes-konto.sh BENUTZER ADRESSE_DES_KI_SERVERS
# Rueckweg: sudo bash eigenes-konto.sh BENUTZER weg
# Startet er bisher beim Hochfahren, bleibt das so. Sonst schaltet man ihn weiter von Hand.
set -euo pipefail
[ "$(id -u)" = 0 ] || { echo "Bitte mit sudo starten."; exit 1; }
WER=${1:?Benutzername fehlt}; SERVER=${2:?Adresse des KI-Servers oder weg fehlt}
HEIM=$(getent passwd "$WER" | cut -d: -f6); [ -n "$HEIM" ] || { echo "Dieses Konto gibt es nicht: $WER"; exit 1; }
KONTO=kartenhelfer
PROGRAMM=/usr/local/lib/kartenhelfer/programm
DATEN=/var/lib/kartenhelfer
DIENST=/etc/systemd/system/kartenhelfer.service
LUEFTER=/etc/systemd/system/kartenhelfer-luefter.service
ZUSATZ=$LUEFTER.d/konto.conf
RECHT=/etc/polkit-1/rules.d/49-kartenhelfer.rules
MERKER=/usr/local/lib/kartenhelfer/vorher
ALT=$HEIM/.local/share/kartenhelfer
benutzer() { systemctl --user --machine="$WER@.host" "$@"; }

zurueck() {
  systemctl disable --now kartenhelfer 2>/dev/null || true
  rm -f "$DIENST" "$RECHT" "$ZUSATZ"; rmdir "$LUEFTER.d" 2>/dev/null || true
  systemctl daemon-reload
  if [ -e "$LUEFTER" ]; then systemctl restart kartenhelfer-luefter; fi
  if grep -q '^an$' "$MERKER" 2>/dev/null; then benutzer enable kartenhelfer; fi
  if grep -q '^laeuft$' "$MERKER" 2>/dev/null; then benutzer start kartenhelfer; fi
  rm -rf "$MERKER" "$PROGRAMM"
}

if [ "$SERVER" = weg ]; then
  # Wurde der Code inzwischen erneuert, gilt der neue auch danach.
  if [ -e "$DATEN/helfer.pem" ]; then install -m 600 -o "$WER" -g "$(id -g "$WER")" "$DATEN/helfer.pem" "$ALT/helfer.pem"; fi
  zurueck
  echo "Der Kartenhelfer laeuft wieder unter $WER. Uebrig bleiben das Konto $KONTO und $DATEN."
  echo "Loeschen mit: sudo userdel $KONTO und sudo rm -r $DATEN"; exit 0
fi
[[ $SERVER =~ ^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "Das ist keine Adresse: $SERVER"; exit 1; }
[ ! -e "$DIENST" ] || { echo "Das eigene Konto ist schon eingerichtet. Fuer eine neue Fassung zuerst: weg"; exit 1; }
for D in "$ALT/helfer.pem" "$ALT/programm/kartenhelfer" "$ALT/programm/ggml-rpc-server"; do
  [ -f "$D" ] && [ ! -L "$D" ] || { echo "Es fehlt $D. Zuerst einrichten.sh ausfuehren."; exit 1; }
done

echo "1. Konto und Programm"
getent passwd "$KONTO" >/dev/null || useradd --system --user-group --home-dir "$DATEN" --no-create-home --shell /usr/bin/nologin "$KONTO"
GRUPPEN=$(for G in render video; do getent group "$G" >/dev/null && echo -n "$G "; done || true)
install -d -m 755 /usr/local/lib/kartenhelfer
rm -rf "$PROGRAMM"; install -d -m 755 "$PROGRAMM"
# Verweise werden aufgeloest: das neue Programm haengt an nichts im Benutzerordner.
cp --dereference "$ALT"/programm/{kartenhelfer,ggml-rpc-server} "$ALT"/programm/libggml* "$PROGRAMM/"
chown -R root:root "$PROGRAMM"; chmod -R u=rwX,go=rX "$PROGRAMM"
install -d -m 700 -o "$KONTO" -g "$KONTO" "$DATEN"
install -m 600 -o "$KONTO" -g "$KONTO" "$ALT/helfer.pem" "$DATEN/helfer.pem"
if [ -f "$ALT/luefter.json" ] && [ ! -L "$ALT/luefter.json" ]; then install -m 600 -o "$KONTO" -g "$KONTO" "$ALT/luefter.json" "$DATEN/luefter.json"; fi

echo "2. Dienst"
cat > "$DIENST" <<E
# Leiht die Grafikkarte dieses Rechners dem KI-Server. Von eigenes-konto.sh angelegt.
[Unit]
Description=Kartenhelfer: leiht die Grafikkarte dieses Rechners dem KI-Server
After=network-online.target
Wants=network-online.target

[Service]
User=$KONTO
Group=$KONTO
SupplementaryGroups=$GRUPPEN
ExecStart=$PROGRAMM/kartenhelfer -data $DATEN
Environment=HOME=$DATEN XDG_CACHE_HOME=/var/cache/kartenhelfer
StateDirectory=kartenhelfer
StateDirectoryMode=0700
CacheDirectory=kartenhelfer
Restart=on-failure
RestartSec=5
UMask=0077
Nice=5
# Nur der KI-Server und dieser Rechner selbst, sonst nichts und niemand.
IPAddressDeny=any
IPAddressAllow=localhost $SERVER
RestrictAddressFamilies=AF_INET AF_INET6 AF_UNIX AF_NETLINK
NoNewPrivileges=yes
ProtectSystem=strict
ProtectHome=yes
PrivateTmp=yes
ProtectKernelTunables=yes
ProtectKernelModules=yes
ProtectControlGroups=yes
RestrictNamespaces=yes
RestrictSUIDSGID=yes
CapabilityBoundingSet=
LockPersonality=yes

[Install]
WantedBy=multi-user.target
E
[ -n "$GRUPPEN" ] || sed -i '/^SupplementaryGroups=/d' "$DIENST"
# An und aus schalten ohne Passwort, wie bisher, aber nur fuer diesen Dienst und dieses Konto.
if [ -d /etc/polkit-1/rules.d ]; then
  cat > "$RECHT" <<E
polkit.addRule(function(action, subject) {
  if (action.id == "org.freedesktop.systemd1.manage-units" && action.lookup("unit") == "kartenhelfer.service" &&
      ["start", "stop", "restart"].indexOf(action.lookup("verb")) >= 0 && subject.user == "$WER") return polkit.Result.YES;
});
E
  chmod 644 "$RECHT"
fi

echo "3. Umschalten, ein geladenes Modell auf dieser Karte wird dabei entladen"
: > "$MERKER"
if benutzer is-enabled --quiet kartenhelfer; then echo an >> "$MERKER"; fi
if benutzer is-active --quiet kartenhelfer; then echo laeuft >> "$MERKER"; fi
trap 'echo "Das hat nicht geklappt, der alte Stand kommt zurueck."; zurueck' ERR
benutzer disable kartenhelfer; benutzer stop kartenhelfer
if [ -e "$LUEFTER" ]; then
  mkdir -p "$LUEFTER.d"
  printf '[Service]\nExecStart=\nExecStart=/usr/local/lib/kartenhelfer/kartenhelfer luefter -datei %s\nExecStopPost=\nExecStopPost=/usr/local/lib/kartenhelfer/kartenhelfer luefter -auto -datei %s\n' "$DATEN/luefter.json" "$DATEN/luefter.json" > "$ZUSATZ"
fi
systemctl daemon-reload
if [ -e "$LUEFTER" ]; then systemctl restart kartenhelfer-luefter; fi
if grep -q '^an$' "$MERKER"; then systemctl enable kartenhelfer; fi
systemctl start kartenhelfer; sleep 4
systemctl is-active kartenhelfer
journalctl -u kartenhelfer -n 5 --no-pager -o cat | grep -E 'Karte: ' # ohne Karte ist er nutzlos
if ! grep -q '^laeuft$' "$MERKER"; then systemctl stop kartenhelfer; echo "Er war vorher aus und ist es jetzt wieder."; fi
trap - ERR
echo "Fertig. Code anzeigen: sudo -u $KONTO $PROGRAMM/kartenhelfer code -data $DATEN"
echo KONTO-ENDE
