#!/bin/sh
# Run on a development machine. All password and service operations are mocks.
set -eu
cd "$(dirname "$0")"
base=$(mktemp -d)
trap 'rm -rf "$base"' EXIT
sed "s|/systemrw/|$base/|g" admin.sh > "$base/admin-test.sh"
. "$base/admin-test.sh"
FM_COLOR=0
FM_WIDTH=80
. ./ui.sh
tls_id='HTTPS SHA-256     example'
sed -n '/^print_logins(){/,/^}/p' setup.sh > "$base/summary-test.sh"
. "$base/summary-test.sh"
K=$base/fastmile-one
D=$base/esim-portal
O=$base/offload
layout=fresh
SSH_CONNECTION='192.168.0.5 43020 192.168.0.1 22'
FASTMILE_CONSOLE=1
binding=192.168.0.1:22
ip() { printf '%s\n' "$addr_fixture"; }
addr_fixture='inet 192.168.0.1/24 brd 192.168.0.255 scope global bridge0'
lan=$(bridge_address)
[ "$lan" = 192.168.0.1 ]
(
    addr_fixture='inet 10.20.30.1/24 scope global bridge0
    inet 172.18.4.254/24 scope global bridge0'
    if bridge_address >/dev/null; then exit 1;fi
    SSH_CONNECTION='172.18.4.20 43020 172.18.4.254 2022'
    [ "$(bridge_address)" = 172.18.4.254 ]
    for ipaddr in 203.0.113.7/24 10.1.1.1/16 10.0.0.255/24 172.32.0.1/24;do
        addr_fixture="inet $ipaddr scope global bridge0"
        if bridge_address >/dev/null; then exit 1;fi
    done
    echo 'PASS private bridge address selection'
)
account=P
activation=disabled
systemctl() {
    case "$*" in
        'is-active -q sshd.service') return 0;;
        'show -p MainPID sshd.service') echo MainPID=555;;
        'is-enabled sshd.service') echo "$activation"; [ "$activation" = enabled ];;
        'enable sshd.service') echo enable >> "$base/log"; [ "${fail_boot:-}" != 1 ] || return 1; activation=enabled;;
        *) return 1;;
    esac
}
netstat() {
    echo "tcp 0 0 $binding 0.0.0.0:* LISTEN 555/sshd"
    [ -z "${extra:-}" ] || echo 'tcp 0 0 0.0.0.0:22 0.0.0.0:* LISTEN 555/sshd'
}
passwd() { echo "root $account 12/23/2026"; }
openssl() { [ "$*" = 'rand -hex 12' ] && echo 123456789abcdef123456789; }
chpasswd() {
    [ "$*" = '-c SHA512' ] || return 1
    read -r line
    [ "$line" = 'root:Fm9!123456789abcdef123456789' ] || return 1
    echo change >> "$base/log"
    [ "${fail_change:-}" != 1 ]
}
test_case() (
    : > "$base/log"
    want=keep
    result=0
    ops=''
    case "$1" in
        managed) mkdir "$base/aod-access";;
        upgrade) mkdir "$K"; binding=0.0.0.0:22;;
        upgrade-disabled) mkdir "$K"; activation=disabled; want=boot-only; ops=enable; result=0;;
        upgrade-enabled) mkdir "$K"; activation=enabled; want=keep; ops=''; result=0;;
        prior) layout=existing; binding=0.0.0.0:22;;
        wildcard) binding=0.0.0.0:22;want=unsupported;result=1;;
        second) extra=yes;want=unsupported;result=1;;
        foreign) SSH_CONNECTION='10.0.0.1 421 192.168.0.1 22';want=unsupported;result=1;;
        locked) account=L;want=boot;result=1;ops=enable;;
        redirected) unset FASTMILE_CONSOLE;want=boot;result=1;ops=enable;;
        fresh) want=both;ops='enable change';;
        custom)
            lan=10.20.30.1
            SSH_CONNECTION='10.20.30.40 49512 10.20.30.1 2022'
            binding=10.20.30.1:2022
            want=both;ops='enable change';;
        already-enabled) activation=enabled;want=both;ops=change;;
        fail-boot) fail_boot=1;want=both;result=1;ops=enable;;
        fail-password) fail_change=1;want=both;result=1;ops='enable change';;
        changed) want=both;result=1;;
    esac
    admin_plan > "$base/report"
    [ "$admin_action" = "$want" ] && [ ! -s "$base/log" ] || exit 1
    if [ "$1" = changed ]; then binding=0.0.0.0:22;fi
    actual=0
    admin_apply >> "$base/report" || actual=$?
    [ "$actual" = "$result" ]
    [ "$(awk '{s=s (NR>1?" ":"") $0} END{print s}' "$base/log")" = "$ops" ]
    case "$admin_result" in
        *Fm9*) [ "$result" = 0 ] && [ "$want" = both ] || exit 1;;
        *) [ "$result" != 0 ] || [ "$want" != both ] || exit 1;;
    esac
    login='none'
    print_logins > "$base/summary"
    grep -qF 'None required (direct LAN access)' "$base/summary"
    grep -qF 'Boot startup' "$base/summary"
    grep -qF "ssh -p ${SSH_CONNECTION##* } root@$lan" "$base/summary"
    grep -qF "https://$lan:8080/" "$base/summary"
    grep -qE 'Nokia web password +unchanged' "$base/summary"
    if [ "$result" = 0 ] && [ "$want" = both ]; then
        grep -qE 'Root password +Fm9!' "$base/summary"
    elif grep -qF 'Fm9!' "$base/summary"; then
        exit 1
    fi
    if [ "$1" = managed ]; then rmdir "$base/aod-access";fi
    if [ "$1" = upgrade ] || [ "$1" = upgrade-disabled ] || [ "$1" = upgrade-enabled ]; then rmdir "$K";fi
    echo "PASS $1"
)
for scenario in managed upgrade upgrade-disabled upgrade-enabled prior wildcard second foreign locked redirected fresh custom already-enabled fail-boot fail-password changed; do
    test_case "$scenario"
done
