#!/bin/sh
set -eu
d=/systemrw/esim-portal
[ -f "$d/enabled" ] || exit 0
if [ "${1:-}" != run ]; then
    exec 8>/run/esim-portal.launch.lock
    flock -n 8 || exit 0
    systemctl is-active -q esim-portal.service && exit 0
    systemctl reset-failed esim-portal.service 2>/dev/null || :
    exec systemd-run --unit=esim-portal --no-block -p Restart=on-failure -p RestartSec=12 -p UMask=0077 -p LimitCORE=0 -p NoNewPrivileges=yes /bin/sh "$d/boot.sh" run
fi
cd "$d"
export PATH=/usr/sbin:/usr/bin:/sbin:/bin
umask 077
lan=$(cat lan.ip 2>/dev/null || echo 192.168.0.1)
while ! ip -4 addr show dev bridge0 2>/dev/null | awk -v addr="$lan/24" '$1=="inet" && $2==addr {ok=1} END {exit !ok}'; do sleep 5; done
[ -f enabled ] || exit 0
# Reapply just this LAN rule if the vendor rebuilds the firewall.
lan_rule() {
    set -- -i bridge0 -s "${lan%.*}.0/24" -d "$lan" -p tcp --dport 8080 -j ACCEPT
    iptables -w 5 -C INPUT "$@" 2>/dev/null || iptables -w 5 -I INPUT 1 "$@"
}
lan_rule
(while sleep 15 && [ -f enabled ]; do lan_rule || :; done) &
exec ./portal
