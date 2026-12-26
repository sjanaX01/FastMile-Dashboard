#!/bin/sh
# Disable the portal and remove its own startup line and firewall rule.
set -eu
d=/systemrw/esim-portal
cd "$d"
if [ -f enabled ]; then mv enabled disabled; fi
systemctl stop esim-portal.service 2>/dev/null || :
a=/systemrw/common_function.sh
if [ -f "$a" ] && grep -qE '# FastMile eSIM portal (8080|8443)$' "$a"; then
    t=$(mktemp /systemrw/.esim-restore.XXXXXX)
    cp -p "$a" "$t"
    sed '/# FastMile eSIM portal \(8080\|8443\)$/d' "$a" > "$t"
    sh -n "$t" && mv "$t" "$a"
fi
if [ -f /configs/nokia_operator.sh ] && grep -qE '# FastMile eSIM portal (8080|8443)$' /configs/nokia_operator.sh; then
    t=$(mktemp /configs/.nokia-op.XXXXXX)
    cp -p /configs/nokia_operator.sh "$t"
    sed '/# FastMile eSIM portal \(8080\|8443\)$/d' /configs/nokia_operator.sh > "$t"
    sh -n "$t" && mv "$t" /configs/nokia_operator.sh
fi
lan=$(cat lan.ip 2>/dev/null || echo 192.168.0.1)
for p in 8080 8443; do
    set -- -i bridge0 -s "${lan%.*}.0/24" -d "$lan" -p tcp --dport "$p" -j ACCEPT
    if iptables -w 5 -C INPUT "$@" 2>/dev/null; then iptables -w 5 -D INPUT "$@"; fi
done
sync
echo "Portal stopped. Its files remain in $d."
