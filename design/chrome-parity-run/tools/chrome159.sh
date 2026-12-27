#!/bin/bash
# Runs the local Chrome 159 (headless shell) on a local page. Safe to run several at once.
#   chrome159.sh dump FILE.html [WxH]           prints the DOM after scripts ran
#   chrome159.sh shot FILE.html OUT.png [WxH]   saves a screenshot
set -euo pipefail
mode=$1 page=$(realpath "$2"); shift 2
args=()
case $mode in
  dump) args+=(--dump-dom) ;;
  shot) args+=("--screenshot=$(realpath -m "$1")"); shift ;;
  *) echo "usage: $0 dump|shot FILE.html [OUT.png] [WxH]" >&2; exit 2 ;;
esac
size=${1:-800x600}
export LD_LIBRARY_PATH=/home/ubuntu/.claude/ticket-LOU-1287/float-fuzz/chrome-libs
export FONTCONFIG_FILE=/home/ubuntu/lane-scratch/plan-2026-12-22/chrome-fonts.conf
ud=$(mktemp -d); trap 'rm -rf "$ud"' EXIT
timeout 60 /home/ubuntu/lane-scratch/c15/chrome159/chrome-headless-shell --no-sandbox --disable-gpu --hide-scrollbars \
  --force-device-scale-factor=1 --allow-file-access-from-files --window-size="${size/x/,}" --virtual-time-budget=5000 \
  --user-data-dir="$ud" "${args[@]}" "file://$page" 2>/dev/null
