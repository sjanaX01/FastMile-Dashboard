#!/bin/sh
set -eu
cd "$(dirname "$0")"
FM_COLOR=1
FM_WIDTH=80
NO_COLOR=1
export FM_COLOR FM_WIDTH NO_COLOR
. ./ui.sh
plain=$(/bin/sh preview.sh)
esc=$(printf '\033')
case "$plain" in *"$esc"*) exit 1;; esac
case "$plain" in *'01/06'*'06/06'*'SYSTEM STATUS'*'MOBILE NETWORK'*'DASHBOARD ACCESS'*'ROUTER ACCESS'*) :;; *) exit 1;; esac
small=$(FM_WIDTH=48 /bin/sh preview.sh)
case "$small" in *'███'*) exit 1;; esac
printf '%s\n' "$small" | awk 'length($0)>48{print "Overflow:",$0; exit 1}'
colored=$(NO_COLOR= /bin/sh preview.sh)
case "$colored" in *"$esc[1;36m"*"$esc[1;32m"*) :;; *) exit 1;; esac
code=0
diag=$(ui_diagnostics sh -c 'echo "WARNING: simulated"; exit 7') || code=$?
[ "$code" = 7 ]
case "$diag" in *'[!]'*'WARNING: simulated'*) :;; *) exit 1;; esac
echo 'PASS terminal layout, colors and diagnostics'
