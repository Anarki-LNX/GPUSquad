#!/usr/bin/env bash
# Installs or updates GPUSquad on Linux. How to read it before running it, what it
# checks and how to go back: docs/INSTALLER.md
#
#   curl -fsSL https://github.com/Anarki-LNX/GPUSquad/releases/latest/download/install.sh | bash
#
# Nothing happens while this file is read: it only defines functions, and the
# last line starts them. A download that breaks off therefore does nothing.
set -euo pipefail

# The technical name: command, services, accounts and folders. Only here.
NAME=kiserver
TITLE=GPUSquad
REPO=Anarki-LNX/GPUSquad

# The engine: the official Vulkan package of llama.cpp. Version, commit and
# checksum belong together. Computers that lend their cards need the same version.
ENGINE_VERSION=b13494
ENGINE_COMMIT=22089e2be17c78565b3a63f3d3a2285ff008f83e
ENGINE_FILE=llama-b13494-bin-ubuntu-vulkan-x64.tar.gz
ENGINE_SHA256=02f80114263ec5af6f4f63a2d981d592a878aba49e28a331ba198afcb650f2a2
ENGINE_REPO=https://github.com/ggml-org/llama.cpp

# ---------------------------------------------------------------- talking

t() { if [ "$GERMAN" = 1 ]; then printf '%s' "$1"; else printf '%s' "$2"; fi; }
say() { t "$1" "$2"; printf '\n'; }
title() { printf '\n'; say "== $1" "== $2"; }
stop() { say "$1" "$2" >&2; exit 1; }
problem() { PROBLEMS+=("$(t "$1" "$2")"); }
note() { NOTES+=("$(t "$1" "$2")"); }

choose_language() {
  case "${LC_ALL:-${LC_MESSAGES:-${LANG:-}}}" in de*) GERMAN=1 ;; *) GERMAN=0 ;; esac
}

usage() {
  say "Richtet $TITLE auf diesem Rechner ein oder aktualisiert es.

  --dry-run       nur zeigen, was geschehen würde
  --yes           nicht fragen. Löscht nie Daten
  --version X     diese Version statt der neuesten, zum Beispiel 0.1.0
  --ohne-motor    llama.cpp nicht einrichten
  --motor-bauen   llama.cpp aus dem Quelltext bauen statt das fertige Paket zu laden
  --mit-suche     auch die Suche im Internet für den Chat einrichten (SearXNG)
  --uninstall     Programm und Dienste entfernen, Modelle und Projekte bleiben
  --help          diese Hilfe" \
"Installs $TITLE on this computer or updates it.

  --dry-run         only show what would happen
  --yes             do not ask. Never deletes data
  --version X       this version instead of the newest one, for example 0.1.0
  --without-engine  do not set up llama.cpp
  --build-engine    build llama.cpp from source instead of loading the package
  --with-search     also set up the internet search for the chat (SearXNG)
  --uninstall       remove program and services, models and projects stay
  --help            this help"
}

has_terminal() { { : </dev/tty; } 2>/dev/null; }

# The script itself may come through the standard input, so answers are read
# from the terminal.
answer() {
  local line=""
  printf '%s ' "$1" >/dev/tty
  IFS= read -r line </dev/tty || true
  printf '%s' "$line"
}

confirm() {
  [ "$YES" = 0 ] || return 0
  has_terminal || stop "Hier kann ich nicht fragen, es gibt kein Terminal. Mit --yes läuft es ohne Frage." \
    "I cannot ask here, there is no terminal. With --yes it runs without a question."
  case "$(answer "$(t "$1 [j/N]" "$2 [y/N]")")" in
    j | J | ja | Ja | JA | y | Y | yes | Yes | YES) ;;
    *) stop "Abgebrochen, es wurde nichts geändert." "Cancelled, nothing was changed." ;;
  esac
}

# as_root shows every command that runs with full rights, and why.
as_root() {
  say "$1" "$2"
  shift 2
  if [ "$(id -u)" = 0 ]; then
    printf '   # %s\n' "$*"
    "$@"
  else
    printf '   $ sudo %s\n' "$*"
    sudo -- "$@"
  fi
}

# ---------------------------------------------------------------- looking around, changes nothing

have() { command -v "$1" >/dev/null 2>&1; }
# Without grep -q: it would end the pipe early, which pipefail takes for an error.
have_library() { [ -n "$(ldconfig -p 2>/dev/null | awk -v n="$1" '$1 == n && /x86-64/')" ]; }
os_field() { sed -n "s/^$1=//p" "$ROOT/etc/os-release" 2>/dev/null | tr -d "\"'" || true; }

free_mb() {
  local path=$1
  while [ ! -d "$path" ]; do path=$(dirname "$path"); done
  df -Pk "$path" | awk 'NR == 2 { print int($4 / 1024) }'
}

# work_folders lists where downloads may go. Never /tmp, it often lies in the
# memory of the computer.
work_folders() {
  local dir
  for dir in /var/tmp "${HOME:-/nonexistent}/.cache"; do
    [ -d "$dir" ] && [ -w "$dir" ] || continue
    case "$(stat -f -c %T "$dir")" in tmpfs | ramfs) continue ;; esac
    [ "$(free_mb "$dir")" -ge "$WORK_MB" ] || continue
    printf '%s\n' "$dir"
  done
}

find_system() {
  [ "$(uname -s)" = Linux ] || stop "$TITLE läuft nur auf Linux." "$TITLE only runs on Linux."
  [ "$(uname -m)" = x86_64 ] || problem "Dieser Rechner hat die Architektur $(uname -m). Fertige Programme gibt es nur für x86_64." \
    "This computer has the architecture $(uname -m). There are only programs for x86_64."

  local tool
  for tool in curl tar gzip sha256sum awk sed df stat mktemp timeout ldconfig; do
    have "$tool" || problem "Das Programm $tool fehlt. Bitte zuerst installieren." "The program $tool is missing. Please install it first."
  done
  [ ${#PROBLEMS[@]} = 0 ] || return 0 # the next checks use them
  [ "$(id -u)" = 0 ] || have sudo || problem "sudo fehlt. Ohne sudo bitte als root starten." "sudo is missing. Without sudo please start this as root."

  SYSTEM=$(os_field PRETTY_NAME)
  FAMILY=unknown
  local id
  for id in $(os_field ID) $(os_field ID_LIKE); do
    case "$id" in
      arch | cachyos) FAMILY=arch ;;
      debian | ubuntu) FAMILY=debian ;;
      fedora) FAMILY=fedora ;;
      suse | opensuse*) FAMILY=suse ;;
      *) continue ;;
    esac
    break
  done
  local manager=""
  case "$FAMILY" in arch) manager=pacman ;; debian) manager=apt-get ;; fedora) manager=dnf ;; suse) manager=zypper ;; esac
  if [ -n "$manager" ] && ! have "$manager"; then FAMILY=unknown; fi

  local systemd=""
  if [ ! -d "$ROOT/run/systemd/system" ] || ! have systemctl; then
    problem "Hier läuft kein systemd. $TITLE besteht aus Diensten, die systemd startet." "systemd does not run here. $TITLE consists of services that systemd starts."
  else
    systemd=$(LC_ALL=C systemctl --version | awk 'NR == 1 { print int($2) }')
    if [ "${systemd:-0}" -lt 250 ] || ! have systemd-creds; then
      problem "systemd ist zu alt (${systemd:-unbekannt}). Nötig ist 250 oder neuer, damit gespeicherte Schlüssel verschlüsselt bleiben. Ubuntu ab 24.04 und Debian ab 12 haben es." \
        "systemd is too old (${systemd:-unknown}). Version 250 or newer is needed to keep stored keys encrypted. Ubuntu 24.04 and Debian 12 have it."
    fi
  fi

  MEMORY_MB=$(awk '/^MemTotal:/ { print int($2 / 1024) }' "$ROOT/proc/meminfo")
  if [ "$MEMORY_MB" -lt 1900 ]; then
    problem "Nur $MEMORY_MB MB Arbeitsspeicher. Unter 2 GB hat es keinen Sinn." "Only $MEMORY_MB MB of memory. It makes no sense below 2 GB."
  elif [ "$MEMORY_MB" -lt 7000 ]; then
    note "Nur $MEMORY_MB MB Arbeitsspeicher. Kleine Modelle gehen, für größere sind 16 GB besser." "Only $MEMORY_MB MB of memory. Small models work, 16 GB are better for larger ones."
  fi
}

find_space() {
  WORK_MB=500
  [ "$ENGINE" != build ] || WORK_MB=3000
  [ -n "$(work_folders)" ] || problem "Kein Platz zum Herunterladen: $WORK_MB MB müssen in /var/tmp oder ~/.cache frei sein, und zwar auf einer Platte." \
    "No room for the download: $WORK_MB MB must be free in /var/tmp or ~/.cache, on a disk."
  local dir free
  for dir in /usr/local /var/lib /srv; do
    free=$(free_mb "$ROOT$dir")
    [ "$free" -ge 1000 ] || problem "In $dir sind nur $free MB frei, nötig sind 1000." "Only $free MB are free in $dir, 1000 are needed."
  done
  free=$(free_mb "$ROOT/srv/$NAME/modelle")
  SPACE_GB=$((free / 1024))
  [ "$SPACE_GB" -ge 20 ] || note "Für Modelle sind nur $SPACE_GB GB frei. Ein Modell braucht oft 5 bis 30 GB." "Only $SPACE_GB GB are free for models. One model often needs 5 to 30 GB."
}

driver_for() { # vendor in hex: is there a Vulkan driver file for it?
  local file
  for file in "$ROOT"/usr/share/vulkan/icd.d/*.json "$ROOT"/etc/vulkan/icd.d/*.json; do
    [ -e "$file" ] || continue
    case "$1:${file##*/}" in
      1002:radeon* | 1002:amd* | 10de:nvidia* | 10de:nouveau*) return 0 ;;
    esac
  done
  return 1
}

driver_hint() {
  case "$FAMILY:$1" in
    arch:1002) echo "sudo pacman -S vulkan-radeon" ;;
    arch:10de) echo "sudo pacman -S nvidia-utils" ;;
    debian:1002) echo "sudo apt install mesa-vulkan-drivers" ;;
    fedora:1002) echo "sudo dnf install mesa-vulkan-drivers" ;;
    suse:1002) echo "sudo zypper install libvulkan_radeon" ;;
    *) t "siehe Anleitung deines Systems" "see the manual of your system" ;;
  esac
}

find_cards() {
  local dir vendor other=0 without=0
  for dir in "$ROOT"/sys/bus/pci/devices/*; do
    [ -r "$dir/class" ] || continue
    case "$(cat "$dir/class")" in 0x03*) ;; *) continue ;; esac
    vendor=$(cat "$dir/vendor")
    vendor=${vendor#0x}
    case "$vendor" in
      1002) CARDS+=("AMD ${dir##*/}") ;;
      10de) CARDS+=("Nvidia ${dir##*/}") ;;
      *) other=$((other + 1)); continue ;;
    esac
    if ! driver_for "$vendor"; then
      without=$((without + 1))
      note "Für ${CARDS[-1]} fehlt der Vulkan-Treiber: $(driver_hint "$vendor")" "The Vulkan driver for ${CARDS[-1]} is missing: $(driver_hint "$vendor")"
    fi
  done
  [ "$ENGINE" != none ] || return 0
  if [ ${#CARDS[@]} = 0 ]; then
    problem "Keine Grafikkarte von AMD oder Nvidia gefunden (andere: $other). Andere kennt $TITLE noch nicht. Nur die Oberfläche geht mit --ohne-motor." \
      "No graphics card by AMD or Nvidia found (others: $other). $TITLE does not know others yet. The web interface alone works with --without-engine."
  elif [ "$without" = ${#CARDS[@]} ]; then
    problem "Keine Karte hat einen Vulkan-Treiber. Treiber ändert dieses Skript nie. Bitte selbst installieren und danach noch einmal starten." \
      "No card has a Vulkan driver. This script never changes drivers. Please install it yourself and start again."
  elif have vulkaninfo; then
    count_vulkan vulkaninfo
    if [ "$VULKAN" = 0 ] && can_use_cards; then no_vulkan problem; fi
  fi
}

# On some systems only certain accounts may use the cards. Then the check waits
# until sudo is allowed.
can_use_cards() {
  local file
  for file in "$ROOT"/dev/dri/renderD*; do
    [ ! -e "$file" ] || { [ -r "$file" ] && [ -w "$file" ]; } || return 1
  done
}

count_vulkan() { # command that starts vulkaninfo; software drivers do not count
  local out
  out=$(LC_ALL=C timeout -k 3 30 "$@" --summary 2>/dev/null </dev/null || true)
  VULKAN=$(awk '/deviceType/ && !/_CPU/ { n++ } END { print n + 0 }' <<<"$out")
}

no_vulkan() {
  "$1" "Vulkan sieht keine Grafikkarte. Prüfe es mit: vulkaninfo --summary. Oft fehlt der Treiber oder nach seinem Einbau ein Neustart." \
    "Vulkan sees no graphics card. Check it with: vulkaninfo --summary. Often the driver is missing, or a restart after installing it."
}

# find_missing lists what the system lacks, find_packages how it is called there.
find_missing() {
  MISSING=()
  local x
  for x in git bwrap vulkaninfo; do have "$x" || MISSING+=("$x"); done
  if [ "$ENGINE" != none ]; then
    for x in libvulkan.so.1 libssl.so.3 libgomp.so.1 libstdc++.so.6; do
      # A build uses the version of OpenSSL that is here.
      if [ "$ENGINE:$x" != build:libssl.so.3 ] && ! have_library "$x"; then MISSING+=("$x"); fi
    done
  fi
  if [ "$ENGINE" = build ]; then
    { have c++ && have make; } || MISSING+=(compiler)
    { have cmake && have python3; } || MISSING+=(cmake)
    [ -e "$ROOT/usr/include/vulkan/vulkan.h" ] || MISSING+=(vulkan-headers)
    [ -e "$ROOT/usr/include/openssl/ssl.h" ] || MISSING+=(openssl-headers)
  fi
  if [ "$SEARCH" = 1 ]; then
    { have openssl && have python3 && python3 -c 'import ensurepip' 2>/dev/null; } || MISSING+=(search)
  fi
}

find_packages() {
  local x names
  for x in ${MISSING[@]+"${MISSING[@]}"}; do
    case "$FAMILY:$x" in
      suse:git) names="git-core" ;;
      *:git) names="git" ;;
      *:bwrap) names="bubblewrap" ;;
      *:vulkaninfo) names="vulkan-tools" ;;
      arch:libvulkan.so.1) names="vulkan-icd-loader" ;;
      arch:libssl.so.3) names="openssl-3" ;;
      arch:libgomp.so.1 | arch:libstdc++.so.6) names="gcc-libs" ;;
      fedora:lib*) names="$x()(64bit)" ;; # the name of the library, packages differ between versions
      *:libvulkan.so.1) names="libvulkan1" ;;
      debian:libssl.so.3) names="libssl3" ;;
      *:libssl.so.3) names="libopenssl3" ;;
      *:libgomp.so.1) names="libgomp1" ;;
      *:libstdc++.so.6) names="libstdc++6" ;;
      arch:compiler) names="base-devel" ;;
      debian:compiler) names="build-essential" ;;
      *:compiler) names="gcc-c++ make" ;;
      arch:cmake) names="cmake python" ;;
      *:cmake) names="cmake python3" ;;
      debian:vulkan-headers) names="libvulkan-dev" ;;
      fedora:vulkan-headers) names="vulkan-headers vulkan-loader-devel" ;;
      suse:vulkan-headers) names="vulkan-headers vulkan-devel" ;;
      *:vulkan-headers) names="vulkan-headers" ;;
      arch:openssl-headers) names="openssl" ;;
      debian:openssl-headers) names="libssl-dev" ;;
      fedora:openssl-headers) names="openssl-devel" ;;
      *:openssl-headers) names="libopenssl-devel" ;;
      arch:search) names="python openssl" ;;
      debian:search) names="python3 python3-venv openssl" ;;
      *:search) names="python3 openssl" ;;
    esac
    # shellcheck disable=SC2206 # several names are meant to become several words
    PACKAGES+=($names)
  done
  [ ${#MISSING[@]} != 0 ] || return 0
  if [ "$FAMILY" = unknown ]; then
    problem "Dein System (${SYSTEM:-unbekannt}) kenne ich nicht. Bitte zuerst selbst installieren: ${MISSING[*]}" "I do not know your system (${SYSTEM:-unknown}). Please install these yourself first: ${MISSING[*]}"
  elif [ -e "$ROOT/run/ostree-booted" ] || { [ -z "$ROOT" ] && [ "$(findmnt -no OPTIONS --target /usr 2>/dev/null | cut -d, -f1)" = ro ]; }; then
    problem "Dein System ist schreibgeschützt aufgebaut. Bitte zuerst auf seinem eigenen Weg installieren: ${PACKAGES[*]}" "Your system is read-only by design. Please install these in its own way first: ${PACKAGES[*]}"
  fi
}

# find_installed looks at what is there from an earlier run.
find_installed() {
  if [ -x "$PROGRAM" ]; then
    INSTALLED=$(timeout 10 "$PROGRAM" version 2>/dev/null </dev/null | awk '{ print $NF }' || true)
    INSTALLED=${INSTALLED:-?}
  fi
  local mark
  if [ -e "$ENGINE_NOW/llama-server" ]; then
    mark=$(cat "$ENGINE_NOW/$ENGINE_MARK" 2>/dev/null || true)
    ENGINE_STATE=old
    if [ -z "$mark" ]; then
      ENGINE_STATE=own
    elif [ "$mark" = "$ENGINE_VERSION $ENGINE_COMMIT" ] && systemctl is-active --quiet "$NAME-motor"; then
      ENGINE_STATE=current
    fi
  fi
  case "$ENGINE_STATE" in own | current) ENGINE=none ;; esac
}

# ---------------------------------------------------------------- loading and checking

# fetch loads one address into a file. Only https, or file for tests. -q leaves
# out settings of the user that could weaken this.
fetch() {
  local kind quiet=(-sS)
  case "$1" in https://*) kind="=https" ;; file:///*) kind="=file" ;; *) return 3 ;; esac
  if [ -t 2 ] && [ "$2" != - ]; then quiet=(--progress-bar); fi
  curl -q -fL --globoff "${quiet[@]}" --proto "$kind" --proto-redir "=https" --tlsv1.2 --connect-timeout 20 --retry 3 \
    --speed-limit 1024 --speed-time 60 --max-filesize 1000000000 -o "$2" -- "$1" </dev/null
}

# expected prints the checksum of a file from the list of the release.
expected() {
  local sum
  sum=$(awk -v n="$1" '$2 == n { print $1 }' <<<"$SUMS")
  [[ "$sum" =~ ^[0-9a-f]{64}$ ]] || stop "In der Prüfsummendatei fehlt $1 oder es steht mehrfach darin. Ich breche ab." "The checksum file lacks $1 or lists it more than once. I stop here."
  printf '%s' "$sum"
}

check_sum() { # file, checksum
  local is
  is=$(sha256sum <"$1" | cut -d' ' -f1)
  if [ "$is" = "$2" ]; then return 0; fi
  rm -f -- "$1"
  stop "Die Prüfsumme von ${1##*/} stimmt nicht. Die Datei ist beschädigt oder verändert und wurde gelöscht. Installiert wurde nichts.
  erwartet: $2
  bekommen: $is" "The checksum of ${1##*/} is wrong. The file is damaged or changed and was deleted. Nothing was installed.
  expected: $2
  received: $is"
}

load() { # address, file, checksum
  say "Lade ${2##*/}" "Loading ${2##*/}"
  fetch "$1" "$2" || stop "Das Herunterladen ist gescheitert oder abgerissen: $1. Installiert wurde nichts. Bitte später noch einmal starten." \
    "The download failed or broke off: $1. Nothing was installed. Please start again later."
  check_sum "$2" "$3"
}

# find_release reads the list of checksums. It also names the newest version.
find_release() {
  local base="https://github.com/$REPO/releases" code=0 found
  if [ -n "$SOURCE" ]; then
    [[ "$SOURCE" =~ ^(https://|file:///)[^[:space:]]+$ ]] || stop "GPUSQUAD_QUELLE erlaubt nur https:// oder file:///." "GPUSQUAD_QUELLE only allows https:// or file:///."
    say "Achtung: Die Programme kommen nicht von GitHub, sondern aus $SOURCE" "Attention: the programs do not come from GitHub but from $SOURCE"
    BASE=${SOURCE%/}
  elif [ -n "$VERSION" ]; then
    BASE="$base/download/v$VERSION"
  else
    BASE="$base/latest/download"
  fi
  SUMS=$(fetch "$BASE/SHA256SUMS" - 2>/dev/null) || code=$?
  case "$code" in
    0) ;;
    22 | 37) # not found
      if [ -n "$VERSION" ]; then
        problem "Version $VERSION von $TITLE wurde nicht gefunden: $BASE" "Version $VERSION of $TITLE was not found: $BASE"
      else
        problem "Von $TITLE gibt es noch keine veröffentlichte Version: $BASE" "There is no published version of $TITLE yet: $BASE"
      fi
      return 0 ;;
    *)
      problem "Die Liste der Versionen ist nicht erreichbar (curl meldet $code): $BASE. Besteht eine Verbindung zum Internet?" "The list of versions cannot be reached (curl says $code): $BASE. Is there a connection to the internet?"
      return 0 ;;
  esac
  found=$(sed -nE "s/^[0-9a-f]{64}  $NAME-([0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?)-linux-amd64\.tar\.gz$/\1/p" <<<"$SUMS")
  if [ -z "$found" ] || [ "$(wc -l <<<"$found")" != 1 ]; then
    stop "Die Prüfsummendatei ist unvollständig. Ich breche ab." "The checksum file is incomplete. I stop here."
  fi
  if [ -n "$VERSION" ] && [ "$VERSION" != "$found" ]; then stop "Dort liegt Version $found, nicht $VERSION." "Version $found is there, not $VERSION."; fi
  VERSION=$found
  # From here on this one version, even when a newer one appears meanwhile.
  [ -n "$SOURCE" ] || BASE="$base/download/v$VERSION"
  if [ -n "$INSTALLED" ] && [ "$INSTALLED" != "?" ] && [ "$INSTALLED" != "$VERSION" ] &&
    [ "$(printf '%s\n' "$INSTALLED" "$VERSION" | tr - '~' | sort -V | tail -n 1)" = "${INSTALLED/-/\~}" ]; then # ~ sorts previews first
    problem "Installiert ist die neuere Version $INSTALLED. Eine ältere kann die Datenbank vielleicht nicht lesen. Zurück geht es mit: sudo $PROGRAM rollback" \
      "The newer version $INSTALLED is installed. An older one may not be able to read the database. The way back is: sudo $PROGRAM rollback"
  fi
}

make_work() {
  local dir
  while IFS= read -r dir; do
    WORK=$(mktemp -d "$dir/gpusquad.XXXXXXXX")
    printf '#!/bin/sh\nexit 0\n' >"$WORK/probe"
    chmod 700 "$WORK/probe"
    if "$WORK/probe" 2>/dev/null; then return 0; fi # some folders forbid programs
    rm -rf -- "$WORK"
    WORK=""
  done < <(work_folders)
  stop "In /var/tmp und ~/.cache lassen sich keine Programme starten." "Programs cannot be started in /var/tmp and ~/.cache."
}

load_all() {
  title "Herunterladen und prüfen" "Loading and checking"
  local file="$NAME-$VERSION-linux-amd64.tar.gz" sum from
  sum=$(expected "$file")
  load "$BASE/$file" "$WORK/$file" "$sum"
  mkdir "$WORK/programm"
  tar -xzf "$WORK/$file" -C "$WORK/programm" --no-same-owner --no-same-permissions
  if [ ! -f "$WORK/programm/$NAME" ] || [ -L "$WORK/programm/$NAME" ]; then stop "Im Paket fehlt das Programm." "The program is missing in the package."; fi
  chmod 755 "$WORK/programm/$NAME"
  if [ "$SEARCH" = 1 ]; then
    sum=$(expected suche-einrichten.sh)
    load "$BASE/suche-einrichten.sh" "$WORK/suche-einrichten.sh" "$sum"
  fi
  if [ "$ENGINE" = package ]; then
    from="$ENGINE_REPO/releases/download/$ENGINE_VERSION"
    [ -z "$SOURCE" ] || from=$BASE
    load "$from/$ENGINE_FILE" "$WORK/$ENGINE_FILE" "$ENGINE_SHA256"
    mkdir "$WORK/motor"
    tar -xzf "$WORK/$ENGINE_FILE" -C "$WORK/motor" --strip-components=1 --no-same-owner --no-same-permissions
  fi
  say "Alle Prüfsummen stimmen." "All checksums are right."
}

# ---------------------------------------------------------------- the plan

show_plan() {
  local x
  if [ -n "$SPACE_GB" ]; then # otherwise the look around ended early
    title "Dieser Rechner" "This computer"
    say "System:         ${SYSTEM:-unbekannt}" "System:         ${SYSTEM:-unknown}"
    say "Speicher:       $((MEMORY_MB / 1024)) GB RAM, $SPACE_GB GB frei für Modelle" "Memory:         $((MEMORY_MB / 1024)) GB RAM, $SPACE_GB GB free for models"
    say "Grafikkarten:   ${#CARDS[@]}" "Graphics cards: ${#CARDS[@]}"
    for x in ${CARDS[@]+"${CARDS[@]}"}; do printf '                %s\n' "$x"; done
    [ -z "$VULKAN" ] || say "Vulkan sieht:   $VULKAN" "Vulkan sees:    $VULKAN"
  fi
  for x in ${NOTES[@]+"${NOTES[@]}"}; do say "Hinweis: $x" "Note: $x"; done
  if [ ${#PROBLEMS[@]} != 0 ]; then
    title "So geht es nicht" "This does not work"
    for x in "${PROBLEMS[@]}"; do printf -- '- %s\n' "$x"; done
    say "Es wurde nichts geändert." "Nothing was changed."
    exit 1
  fi

  title "Das werde ich tun" "This is what I will do"
  if [ -n "$INSTALLED" ]; then
    say "- $TITLE $INSTALLED auf $VERSION aktualisieren. Antwortet die neue Version nicht, kommt die alte von selbst zurück" "- Update $TITLE $INSTALLED to $VERSION. If the new version does not answer, the old one comes back by itself"
  else
    say "- $TITLE $VERSION als $PROGRAM einrichten, mit eigenen Dienst-Konten und Diensten, die beim Hochfahren starten" "- Set up $TITLE $VERSION as $PROGRAM, with its own service accounts and services that start with the computer"
    say "- Ordner anlegen: /srv/$NAME für Modelle und Projekte, /var/lib/$NAME für Benutzer und Chats" "- Create folders: /srv/$NAME for models and projects, /var/lib/$NAME for users and chats"
  fi
  if [ ${#PACKAGES[@]} != 0 ]; then say "- Fehlende Pakete deines Systems installieren: ${PACKAGES[*]}" "- Install missing packages of your system: ${PACKAGES[*]}"; fi
  case "$ENGINE:$ENGINE_STATE" in
    package:*) say "- Den Motor laden: llama.cpp $ENGINE_VERSION mit Vulkan, das offizielle Paket" "- Load the engine: llama.cpp $ENGINE_VERSION with Vulkan, the official package" ;;
    build:*) say "- Den Motor bauen: llama.cpp $ENGINE_VERSION mit Vulkan aus dem Quelltext. Das dauert je nach Rechner einige Minuten bis über eine Stunde" "- Build the engine: llama.cpp $ENGINE_VERSION with Vulkan from source. This takes a few minutes to more than an hour" ;;
    none:own) say "- Deinen eigenen Motor lasse ich, wie er ist" "- Your own engine stays as it is" ;;
    none:current) say "- Der Motor ist aktuell und bleibt" "- The engine is up to date and stays" ;;
    none:old) say "- Der vorhandene Motor bleibt, wie er ist" "- The present engine stays as it is" ;;
    *) say "- Kein Motor. Ohne ihn rechnen die Grafikkarten nicht" "- No engine. Without it the graphics cards do not compute" ;;
  esac
  if [ "$ENGINE_STATE" = old ] && [ "$ENGINE" != none ]; then say "  Der Motor startet dabei neu. Geladene Modelle werden entladen, nicht gelöscht" "  The engine restarts for this. Loaded models are unloaded, not deleted"; fi
  if [ "$SEARCH" = 1 ]; then say "- Die Suche im Internet einrichten (SearXNG), erreichbar nur auf diesem Rechner" "- Set up the internet search (SearXNG), reachable only on this computer"; fi
  printf '\n'
  say "Der Server ist danach im Heimnetz über die Anschlüsse 8443 und 8090 erreichbar. Eine laufende Firewall ändere ich nicht." "Afterwards the server can be reached in your home network on the ports 8443 and 8090. I do not change a running firewall."
  say "Nicht geändert werden: Treiber, Kernel, Takt, BIOS, Router." "These are not changed: drivers, kernel, clocks, BIOS, router."
  say "Ich rufe sudo nur für einzelne Schritte auf und zeige jeden Befehl vorher." "I use sudo only for single steps and show every command first."
}

# ---------------------------------------------------------------- changing the system

install_packages() {
  [ ${#PACKAGES[@]} != 0 ] || return 0
  title "Pakete" "Packages"
  local done=0
  PHASE=packages
  case "$FAMILY" in
    arch) as_root "Pakete installieren" "Install packages" pacman -S --needed --noconfirm "${PACKAGES[@]}" </dev/null || done=$? ;;
    debian)
      as_root "Paketlisten auffrischen" "Refresh the package lists" apt-get update </dev/null || done=$?
      [ "$done" != 0 ] || as_root "Pakete installieren" "Install packages" env DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends "${PACKAGES[@]}" </dev/null || done=$? ;;
    fedora) as_root "Pakete installieren" "Install packages" dnf install -y --setopt=install_weak_deps=False "${PACKAGES[@]}" </dev/null || done=$? ;;
    suse) as_root "Pakete installieren" "Install packages" zypper --non-interactive install --no-recommends "${PACKAGES[@]}" </dev/null || done=$? ;;
  esac
  [ "$done" = 0 ] || stop "Die Pakete ließen sich nicht installieren, die Meldung steht darüber. $TITLE wurde nicht eingerichtet. Auf Arch hilft oft zuerst: sudo pacman -Syu" \
    "The packages could not be installed, see the message above. $TITLE was not set up. On Arch this often helps first: sudo pacman -Syu"
  hash -r
  find_missing
  [ ${#MISSING[@]} = 0 ] || stop "Es fehlt immer noch: ${MISSING[*]}. $TITLE wurde nicht eingerichtet." "Still missing: ${MISSING[*]}. $TITLE was not set up."
}

check_vulkan() {
  [ "$ENGINE" != none ] || return 0
  [ "${VULKAN:-0}" = 0 ] || return 0
  count_vulkan vulkaninfo
  if [ "$VULKAN" = 0 ] && [ "$(id -u)" != 0 ]; then
    say "Dein Konto sieht keine Karte. Ich frage noch einmal mit vollen Rechten." "Your account sees no card. I ask once more with full rights."
    printf '   $ sudo vulkaninfo --summary\n'
    sudo -v # asks for the password here, not within the time limit
    count_vulkan sudo -n vulkaninfo
  fi
  [ "$VULKAN" != 0 ] || no_vulkan stop
}

build_engine() {
  title "Motor bauen" "Building the engine"
  local jobs=$((MEMORY_MB / 2000)) code="$WORK/quelle"
  [ "$jobs" -le "$(nproc)" ] || jobs=$(nproc)
  [ "$jobs" -ge 1 ] || jobs=1
  # The commit is itself a checksum over the whole source.
  git -c init.defaultBranch=main init -q "$code"
  git -C "$code" fetch -q --depth 1 "$ENGINE_REPO" "$ENGINE_COMMIT" </dev/null
  git -C "$code" -c advice.detachedHead=false checkout -q FETCH_HEAD
  [ "$(git -C "$code" rev-parse HEAD)" = "$ENGINE_COMMIT" ] || stop "Der Quelltext ist nicht der erwartete Stand." "The source is not the expected version."
  # The switches of the official package, without its extra programs.
  # shellcheck disable=SC2016 # $ORIGIN is for the loader, not for this shell
  nice -n 10 cmake -S "$code" -B "$WORK/bau" -DCMAKE_BUILD_TYPE=Release '-DCMAKE_INSTALL_RPATH=$ORIGIN' -DCMAKE_BUILD_WITH_INSTALL_RPATH=ON \
    -DGGML_BACKEND_DL=ON -DGGML_NATIVE=OFF -DGGML_CPU_ALL_VARIANTS=ON -DGGML_VULKAN=ON -DGGML_RPC=ON \
    -DLLAMA_BUILD_TESTS=OFF -DLLAMA_BUILD_EXAMPLES=OFF -DLLAMA_BUILD_APP=OFF -DLLAMA_USE_PREBUILT_UI=OFF </dev/null
  nice -n 10 cmake --build "$WORK/bau" --parallel "$jobs" --target llama-server ggml-rpc-server </dev/null
  mv "$WORK/bau/bin" "$WORK/motor"
  cp "$code/LICENSE" "$WORK/motor/"
}

# check_engine finds missing libraries before anything is installed.
check_engine() {
  [ "$ENGINE" != none ] || return 0
  local file lost
  for file in llama-server libggml-vulkan.so libggml-rpc.so; do
    [ -f "$WORK/motor/$file" ] || stop "Im Motor fehlt $file." "The engine lacks $file."
    lost=$(LC_ALL=C LD_LIBRARY_PATH="$WORK/motor" ldd "$WORK/motor/$file" 2>&1 | sed -n '/not found/p')
    [ -z "$lost" ] || stop "Der fertige Motor passt nicht zu diesem System. Versuch es mit --motor-bauen. $TITLE wurde nicht eingerichtet.
$lost" "The ready engine does not fit this system. Try --build-engine. $TITLE was not set up.
$lost"
  done
  printf '%s %s\n' "$ENGINE_VERSION" "$ENGINE_COMMIT" >"$WORK/motor/$ENGINE_MARK"
}

# with_answer lets the program ask its own questions, or answers them after --yes.
with_answer() {
  if [ "$YES" = 0 ] && has_terminal; then "$@" </dev/tty; else "$@" <<<"ja"; fi
}

install_program() {
  local new="$WORK/programm/$NAME" done=0
  title "$TITLE einrichten" "Setting up $TITLE"
  if [ -n "$INSTALLED" ] && cmp -s "$new" "$PROGRAM" && systemctl is-active --quiet "$NAME"; then
    say "Version $VERSION läuft schon." "Version $VERSION is running already."
    return 0
  fi
  [ "$GERMAN" = 1 ] || say "" "The next lines come from the program itself. It speaks German: ja means yes."
  # From here on the program looks after itself. An interruption waits for it.
  PHASE=program
  trap 'INTERRUPTED=1' INT TERM
  trap '' HUP
  with_answer as_root "Programm und Dienste einrichten" "Set up program and services" "$new" install || done=$?
  if [ "$done" != 0 ] && [ -z "$INSTALLED" ]; then
    say "Das hat nicht geklappt. Ich räume wieder auf." "That did not work. I clean up."
    as_root "Programm und Dienste entfernen" "Remove program and services" "$new" uninstall <<<"ja" ||
      say "Das Aufräumen ist unvollständig. Übrig sein können $PROGRAM und Dateien mit $NAME in /etc/systemd/system." "The cleaning is incomplete. $PROGRAM and files with $NAME in /etc/systemd/system may be left."
    say "Leere Ordner und die Dienst-Konten bleiben. Mehr zum Fehler: sudo journalctl -u $NAME" "Empty folders and the service accounts stay. More about the error: sudo journalctl -u $NAME"
  fi
  catch_signals
  [ "$done" = 0 ] || stop "$TITLE wurde nicht eingerichtet." "$TITLE was not set up."
  [ "$INTERRUPTED" = 0 ] || stop "Abgebrochen. $TITLE ist eingerichtet, der Rest fehlt noch. Ein neuer Start macht weiter." "Cancelled. $TITLE is set up, the rest is missing. A new start goes on."
}

install_engine() {
  [ "$ENGINE" != none ] || return 0
  title "Motor einrichten" "Setting up the engine"
  PHASE=engine
  as_root "Den geprüften Motor nach /srv/$NAME/motoren kopieren und starten" "Copy the checked engine to /srv/$NAME/motoren and start it" "$PROGRAM" engine-add "$WORK/motor" </dev/null ||
    stop "Der neue Motor läuft nicht, die Oberfläche schon. Mehr dazu: sudo journalctl -u $NAME-motor. Ein neuer Start versucht es noch einmal." "The new engine does not run, the web interface does. More: sudo journalctl -u $NAME-motor. A new start tries again."
}

install_search() {
  [ "$SEARCH" = 1 ] || return 0
  title "Suche einrichten" "Setting up the search"
  PHASE=search
  if ! as_root "SearXNG laden und als Dienst einrichten" "Load SearXNG and set it up as a service" bash "$WORK/suche-einrichten.sh" </dev/null; then
    say "Die Suche läuft nicht. Alles andere ist fertig." "The search does not run. Everything else is ready."
  fi
}

# ---------------------------------------------------------------- the end

show_firewall() {
  local device net port
  device=$(ip -4 -o route show default 2>/dev/null | sed -n 's/.* dev \([^ ]*\).*/\1/p' | sed -n 1p || true)
  net=$(ip -4 -o route show dev "${device:-lo}" scope link 2>/dev/null | awk '$1 ~ /\// && !n++ { print $1 }' || true)
  net=${net:-192.168.1.0/24}
  if have ufw && [ "$(sed -n 's/^ENABLED=//p' "$ROOT/etc/ufw/ufw.conf" 2>/dev/null)" = yes ]; then
    say "Die Firewall ufw läuft. So kommen nur Geräte aus dem Heimnetz durch (bitte prüfen, dann selbst eingeben):" "The firewall ufw is running. This lets in only devices of your home network (please check, then enter it yourself):"
    for port in 8443 8090; do printf '   sudo ufw allow from %s to any port %s proto tcp\n' "$net" "$port"; done
  elif systemctl is-active --quiet firewalld; then
    say "Die Firewall firewalld läuft. So kommen nur Geräte aus dem Heimnetz durch (bitte prüfen, dann selbst eingeben):" "The firewall firewalld is running. This lets in only devices of your home network (please check, then enter it yourself):"
    for port in 8443 8090; do
      printf "   sudo firewall-cmd --permanent --add-rich-rule='rule family=ipv4 source address=%s port port=%s protocol=tcp accept'\n" "$net" "$port"
    done
    printf '   sudo firewall-cmd --reload\n'
  else
    say "Keine laufende ufw oder firewalld gefunden. Nutzt du eine andere Firewall, gib 8443 und 8090 nur für das Heimnetz frei, nie im Router." "No running ufw or firewalld found. If you use another firewall, open 8443 and 8090 only for your home network, never in the router."
  fi
}

show_end() {
  local address
  address=$(ip -4 -o route get 1.1.1.1 2>/dev/null | sed -n 's/.* src \([0-9.]*\).*/\1/p' || true) # asks the own computer only
  title "Fertig" "Done"
  say "1. Im Browser öffnen: http://${address:-ADRESSE}:8090. Dort steht, wie dein Gerät dem Zertifikat vertraut, danach geht es auf https://${address:-ADRESSE}:8443 weiter." \
    "1. Open in the browser: http://${address:-ADDRESS}:8090. It explains how your device trusts the certificate, then go on at https://${address:-ADDRESS}:8443."
  say "2. Der Einrichtungscode für das erste Konto:" "2. The setup code for the first account:"
  printf '   sudo journalctl -u %s | grep -i code\n' "$NAME"
  say "3. Das erste Modell laden: in der Oberfläche unter Modelle eines suchen, herunterladen und starten. Fang mit einem kleinen an, das auf eine Karte passt." \
    "3. Load the first model: search for one under Models in the web interface, download and start it. Begin with a small one that fits on one card."
  show_firewall
  if ! timeout 10 bwrap --ro-bind / / --unshare-net true 2>/dev/null </dev/null; then
    say "Hinweis: bubblewrap darf hier keinen abgeschotteten Bereich anlegen. Agenten in Projekten laufen deshalb nicht. Ubuntu sperrt das als Schutz, dieses Skript ändert es nicht." \
      "Note: bubblewrap may not create a sealed area here, so agents in projects do not run. Ubuntu blocks this as a protection, this script does not change it."
  fi
  say "Aktualisieren: denselben Befehl noch einmal. Zur Version davor: sudo $PROGRAM rollback. Entfernen: --uninstall" "Update: the same command again. To the version before: sudo $PROGRAM rollback. Remove: --uninstall"
}

# ---------------------------------------------------------------- removing

remove() {
  if [ ! -x "$PROGRAM" ]; then
    say "$TITLE ist hier nicht installiert." "$TITLE is not installed here."
    return 0
  fi
  local words options=()
  say "Entfernt werden das Programm und alle Dienste von $TITLE. Offene Terminals und geladene Modelle enden. Pakete deines Systems bleiben." "This removes the program and all services of $TITLE. Open terminals and loaded models end. Packages of your system stay."
  say "Es bleiben: /srv/$NAME mit Modellen, Projekten und Sicherungen und /var/lib/$NAME mit Benutzern und Chats." "These stay: /srv/$NAME with models, projects and backups and /var/lib/$NAME with users and chats."
  if [ "$DRY" = 1 ]; then say "Nur gezeigt, nichts wurde geändert." "Only shown, nothing was changed."; return 0; fi
  confirm "$TITLE entfernen?" "Remove $TITLE?"
  if [ "$YES" = 0 ]; then
    words=$(t "ALLES LÖSCHEN" "DELETE EVERYTHING")
    say "Sollen auch alle Daten endgültig weg, auch auf einer dort eingehängten Platte? Dann tippe genau: $words" "Shall all data go for good too, also on a disk that is mounted there? Then type exactly: $words"
    if [ "$(answer "$(t "Mit Enter bleiben die Daten:" "Enter keeps the data:")")" = "$words" ]; then options=(-alles); fi
  fi
  PHASE=remove
  if [ -e "$ROOT/etc/systemd/system/$NAME-suche.service" ]; then as_root "Die Suche anhalten" "Stop the search" systemctl disable --now "$NAME-suche" </dev/null; fi
  # The question was asked above, the program gets the answer.
  as_root "Programm und Dienste entfernen" "Remove program and services" "$PROGRAM" uninstall ${options[@]+"${options[@]}"} <<<"ja"
}

# ---------------------------------------------------------------- order of the steps

# shellcheck disable=SC2329 # started by trap
clean() {
  local code=$?
  trap - EXIT
  trap '' INT TERM HUP
  if [ -n "$WORK" ]; then rm -rf -- "$WORK"; fi
  if [ "$code" != 0 ] && [ "$PHASE" = packages ]; then say "Bereits installierte Pakete deines Systems bleiben." "Packages of your system that were installed already stay." >&2; fi
  exit "$code"
}

# shellcheck disable=SC2329 # started by trap
interrupted() {
  printf '\n' >&2
  case "$PHASE" in
    start) say "Abgebrochen, es wurde nichts geändert." "Cancelled, nothing was changed." >&2 ;;
    packages) say "Abgebrochen. $TITLE wurde nicht eingerichtet." "Cancelled. $TITLE was not set up." >&2 ;;
    *) say "Abgebrochen. Ein neuer Start macht dort weiter, wo etwas fehlt." "Cancelled. A new start goes on where something is missing." >&2 ;;
  esac
  exit 130
}

catch_signals() { trap interrupted INT TERM HUP; }

main() {
  # Not local: clean still needs them when main has ended.
  GERMAN=0 YES=0 DRY=0 SEARCH=0 REMOVE=0 ENGINE=package VERSION="" PHASE=start WORK="" INTERRUPTED=0
  BASE="" SUMS="" INSTALLED="" ENGINE_STATE=missing VULKAN="" SYSTEM="" FAMILY=unknown
  MEMORY_MB=0 SPACE_GB="" WORK_MB=0 NOTES=() PROBLEMS=() CARDS=() MISSING=() PACKAGES=()
  SOURCE=${GPUSQUAD_QUELLE:-}    # another place for the release, https or file, for tests
  ROOT=${GPUSQUAD_TEST_WURZEL:-} # read the state of the system from another folder, for tests
  PROGRAM="$ROOT/usr/local/bin/$NAME" ENGINE_NOW="$ROOT/srv/$NAME/motoren/aktuell" ENGINE_MARK=motor-fassung.txt
  choose_language
  while [ $# != 0 ]; do
    case "$1" in
      --yes | -y) YES=1 ;;
      --dry-run) DRY=1 ;;
      --version)
        shift
        VERSION=${1:-}
        VERSION=${VERSION#v}
        [[ "$VERSION" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$ ]] || stop "--version braucht eine Nummer wie 0.1.0." "--version needs a number like 0.1.0." ;;
      --ohne-motor | --without-engine) ENGINE=none ;;
      --motor-bauen | --build-engine) ENGINE=build ;;
      --mit-suche | --with-search) SEARCH=1 ;;
      --uninstall) REMOVE=1 ;;
      --help | -h) usage; return 0 ;;
      *) usage >&2; stop "Unbekannt: $1" "Unknown: $1" ;;
    esac
    shift
  done
  have ldconfig || PATH="$PATH:/usr/sbin:/sbin" # not in the path of normal users on some systems
  umask 022
  trap clean EXIT
  catch_signals
  if [ "$REMOVE" = 1 ]; then remove; return; fi

  say "$TITLE, Einrichtung" "$TITLE, setup"
  find_system
  # The next checks need these basics.
  if [ ${#PROBLEMS[@]} = 0 ]; then
    find_installed
    find_space
    find_cards
    find_missing
    find_packages
    [ ${#PROBLEMS[@]} != 0 ] || find_release
  fi
  show_plan
  printf '\n'
  if [ "$DRY" = 1 ]; then say "Nur gezeigt, nichts wurde geändert." "Only shown, nothing was changed."; return 0; fi
  confirm "Soll ich anfangen?" "Shall I start?"

  make_work
  load_all
  install_packages
  check_vulkan
  if [ "$ENGINE" = build ]; then build_engine; fi
  check_engine
  install_program
  install_engine
  install_search
  show_end
}

{ main "$@"; exit; }
