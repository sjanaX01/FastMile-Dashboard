#!/bin/sh
# FastMile One. Runs only from the checked private archive.
set -eu
umask 077
S=$(pwd)
K=/systemrw/fastmile-one
D=/systemrw/esim-portal
O=/systemrw/offload
A=/systemrw/common_function.sh
E=/configs/nonpersistant/common_function.sh
M=$O/aic-startup.sh
W=InternetGatewayDevice.X_Authentication.WebAccount
. "$S/ui.sh"
fail(){ ui_error "$*";exit 1; }
ui_total=6
[ "$1" = install ] || ui_total=2
# Helpers adapted from the supplied aod311nk.sh.
@@ACCESS_HELPERS@@
. "$S/admin.sh"
safe_dir(){
 [ ! -L "$1" ] && [ -d "$1" ] || return 1
 case "$(stat -c '%u:%g:%a' "$1")" in 0:0:700|0:0:750|0:0:755|0:0:770|0:0:775) return 0;; esac
 return 1
}
digest(){ sha256sum "$1" | cut -d' ' -f1; }
place(){
 dst=$2
 t=$(mktemp "$dst.one.XXXXXX")
 cp "$1" "$t" && chmod "$3" "$t" && cmp -s "$1" "$t" && mv -f "$t" "$dst" || fail "Cannot publish $dst"
}
free_kb(){ df -k "$1" | awk 'NR==2{print $4}'; }
port_busy(){ netstat -lnt | awk '$4 ~ /:8080$/ {s=1} END{exit !s}'; }
portal_ok(){
 systemctl is-active -q esim-portal && curl --noproxy '*' -fsS --cacert "$D/portal.crt" --max-time 5 "https://$lan:8080/" -o /dev/null
}
healthy(){
 systemctl is-active -q aod-offload && [ -f "$O/ENABLED" ] &&
 [ "$(cat /proc/sys/net/ipv4/ip_forward)" = 1 ] &&
 [ "$(cat /proc/sys/net/ipv4/conf/bridge0/forwarding)" = 1 ] &&
 [ "$(readlink /sys/class/net/eth0/master | sed 's|.*/||')" = bridge0 ] &&
 { [ "$profile" = r7 ] || [ "$(cat /sys/module/aod_dbpump/parameters/enable 2>/dev/null)" = Y ]; } &&
 { gre=$(cfgget InternetGatewayDevice.X_ALU-COM_GRE.Tunnel.1.Enable 2>/dev/null || :); [ "$gre" = false ] || [ "$gre" = 0 ] || [ "$(cfgget InternetGatewayDevice.X_ALU-COM_GRE.TunnelNumberOfEntries 2>/dev/null || :)" = 0 ]; }
}
ui_step 1 'Router checks'
for c in cfgcli ubus ip bridge systemctl systemd-run iptables curl flock stat netstat timeout cmp awk sed mktemp readlink cp mv ln grep sha256sum; do
 command -v "$c" >/dev/null || fail "Missing $c"
done
[ "$(id -u)" = 0 ] && [ "$(uname -m)" = armv7l ] || fail 'Root ARMv7 shell required'
model=$(cfgget InternetGatewayDevice.DeviceInfo.ModelName) || fail 'Cannot read model'
[ "$model" = AOD311NK ] || fail 'This package requires an AOD311NK'
case "$(uname -r)" in
 5.4.268) profile=r3 ;;
 5.4.281) profile=r4 ;;
 5.4.265) profile=r1 ;;
 5.4.289) profile=r7 ;;
 *) fail 'Unsupported kernel. Nothing installed.' ;;
esac
exec 7>/run/fastmile-one.lock
flock -n 7 || fail 'Another toolkit job is running'
lan=$(bridge_address) || fail 'Cannot identify a unique private IPv4 /24 address on bridge0.'
ui_row 'Device' "$model  /  $profile"
ui_row 'Kernel' "$(uname -r)"
ui_row 'LAN' "$lan/24  on  bridge0"
[ -w /systemrw ] && safe_dir /systemrw && safe_dir /configs || fail 'Unsafe or read-only storage'
[ ! -f /run/esim-portal.usb-pending ] || fail 'Finish the USB trial first'
for dir in "$K" "$D" "$O" /configs/nonpersistant; do
 if [ -e "$dir" ] || [ -L "$dir" ]; then safe_dir "$dir" || fail "Unsafe directory $dir"; fi
done
for f in "$D"/portal "$D"/password.json "$D"/portal.key "$D"/portal.crt "$D"/boot.sh "$D"/register.sh "$D"/remove.sh "$D"/enabled "$O"/offload.sh "$O"/offload.conf "$O"/aod_dbpump.ko "$K"/previous /systemrw/fastmile; do
 [ ! -L "$f" ] || fail "Refusing symlink $f"
done
if [ -e "$D/lan.ip" ] || [ -L "$D/lan.ip" ]; then
 safe_file "$D/lan.ip" && [ "$(cat "$D/lan.ip")" = "$lan" ] || fail 'Existing dashboard LAN differs or is unsafe. Kept the current configuration.'
elif [ -e "$D/portal.crt" ] && [ "$lan" != 192.168.0.1 ]; then
 fail 'Existing dashboard certificate belongs to the previous LAN. No changes made.'
fi
if [ -e "$D/portal" ]; then
 safe_file "$D/portal" && safe_file "$D/boot.sh" && grep -q 'esim-portal' "$D/boot.sh" || fail 'Unknown dashboard installation'
 [ -f "$D/password.json" ] || ui_note 'A dashboard password will be generated.'
fi
if [ -e "$K" ]; then [ -f "$K/one.version" ] || fail 'Unrecognized toolkit directory';fi
if [ -e /systemrw/fastmile ]; then grep -q '^# FastMile One command line' /systemrw/fastmile || fail 'CLI path in use';fi
if port_busy; then
 [ -f "$D/portal" ] && systemctl is-active -q esim-portal || fail 'Port 8080 is in use by another service'
fi
if [ -e "$O" ] && [ ! -f "$O/offload.sh" ];then fail 'Unknown previous offload files';fi
[ ! -f "$O/DISABLED_BY_GUARD" ] || fail 'Offload boot guard is active. Diagnose before installing.'
[ ! -e "$D/portal.crt" ] && [ ! -e "$D/portal.key" ] || { safe_file "$D/portal.crt" && safe_file "$D/portal.key"; } || fail 'Incomplete TLS key pair'
layout=existing
if [ -L "$E" ] && [ "$(readlink "$E")" = "$A" ] && safe_file "$A" && [ -x "$A" ]; then
 sh -n "$A" || fail 'Invalid AIC script'
elif [ ! -e "$E" ] && [ ! -L "$E" ] && safe_file "$A" && [ -x "$A" ]; then
 sh -n "$A" || fail 'Invalid AIC script'
 layout=recover
elif [ -L "$E" ] && [ "$(readlink "$E")" = "$M" ] && safe_file "$M" && [ ! -e "$A" ] && [ ! -L "$A" ]; then
 layout=managed
elif [ ! -e "$E" ] && [ ! -L "$E" ] && [ ! -e "$A" ] && [ ! -L "$A" ] && [ -x /bin/common_function.sh ] && grep -qF ". $E" /bin/alarm_action.sh /bin/dump_info.sh 2>/dev/null; then
 layout=fresh
else
 fail 'Unrecognized AIC startup layout. Kept the current startup script.'
fi
ui_row 'Startup layout' "$layout"
admin_plan
ui_row 'Root access' "$admin_reason"
ui_row 'Nokia web enabled' "$(cfgget "$W.Enable" || echo unknown)"
case "$admin_action" in both|boot) ui_row 'SSH boot plan' "enable existing $admin_unit";; esac
case "$profile" in
 r1) mod='@@265@@' ;; r3) mod='@@268@@' ;; r4) mod='@@281@@' ;; r7) mod=none ;;
esac
match_engine=0
if [ -f "$O/offload.sh" ] && [ "$(digest "$O/offload.sh")" = '@@ENGINE@@' ] &&
 grep -qx "PROFILE=$profile" "$O/offload.conf" && grep -qx 'LAN_PORTS="1 2"' "$O/offload.conf" &&
 { [ "$profile" = r7 ] || { grep -qx 'PUMP=1' "$O/offload.conf" && [ "$(digest "$O/aod_dbpump.ko")" = "$mod" ]; }; } &&
 { grep -qF '/systemrw/offload/offload.sh aic-boot' "$E" 2>/dev/null || grep -qF '/systemrw/offload/offload.sh boot' /lib/systemd/system/ipacm.service 2>/dev/null; }; then match_engine=1;fi
ui_step 2 'FullSpeed v2 and IPA'
if [ "$match_engine" = 1 ] && healthy; then ui_ok 'Already active. No network restart needed.'
else
 ui_diagnostics /bin/sh "$S/fullspeed.sh" --check || fail 'Offload preflight failed'
fi
same=0
if [ -f "$D/portal" ] && cmp -s "$D/portal" "$S/portal";then same=1;fi
need=2200
[ "$same" = 1 ] || need=8000
available=$(free_kb /systemrw)
if [ "$same" = 0 ] && [ "$available" -le "$need" ] && [ -d "$K/previous" ]; then
 [ "$1" != install ] || rm -rf "$K/previous"
 available=$(free_kb /systemrw)
fi
[ "$available" -gt "$need" ] || fail "Need $need KiB free in /systemrw (have $available KiB)"
ui_row 'Storage' "$available KiB free  /  $need KiB required"
for f in boot.sh remove.sh register.sh fastmile ui.sh; do /bin/sh -n "$S/$f" || fail "Syntax error in $f";done
if [ "$1" != install ];then ui_heading 'CHECKS PASSED' "$u_good";ui_note 'No configuration changed.';exit 0;fi
ui_step 3 'Backup and CLI'
mkdir -p "$K" "$D"
chmod 700 "$K" "$D"
printf '1.2\n' > "$K/one.version"
if [ ! -d "$K/original" ]; then
 snapshot=$(mktemp -d "$K/.save.XXXXXX")
 echo "$layout" > "$snapshot/layout"
 for f in "$A" /systemrw/boot_hsusb_comp /systemrw/data/ipacm.service; do [ ! -f "$f" ] || cp -p "$f" "$snapshot/"; done
 [ ! -d "$O" ] || cp -a "$O" "$snapshot/"
 mv "$snapshot" "$K/original"
fi
if [ "$same" = 0 ] && [ -f "$D/portal" ] && [ "$(free_kb /systemrw)" -gt 14000 ];then
 snap=$(mktemp -d "$K/.previous.XXXXXX")
 ln "$D/portal" "$snap/portal"
 for f in boot.sh remove.sh register.sh; do [ ! -f "$D/$f" ] || cp -p "$D/$f" "$snap/"; done
 echo "$(digest "$D/portal")  $K/previous/portal" > "$snap/portal.sha256"
 if [ -d "$K/previous" ]; then
  if [ ! -e "$K/original/portal" ] && [ -f "$K/previous/portal" ];then ln "$K/previous/portal" "$K/original/portal";fi
  mv "$K/previous" "$snap/older"
 fi
 mv "$snap" "$K/previous"
 if [ -d "$K/previous/older" ]; then rm -rf "$K/previous/older";fi
fi
place "$S/ui.sh" "$K/ui.sh" 600
place "$S/fastmile" /systemrw/fastmile 700
place "$S/banner.txt" "$K/banner.txt" 600
place "$S/fullspeed.sh" "$K/fullspeed.sh" 600
place "$S/LICENSE-GPL2" "$K/LICENSE-GPL2" 600
place "$S/LICENSE-DC" "$K/LICENSE-DC" 600
if [ "$layout" != existing ];then
 mkdir -p /configs/nonpersistant
 if [ "$layout" = managed ]; then place "$M" "$A" 750
 elif [ "$layout" != recover ]; then printf '#!/bin/sh\n. /bin/common_function.sh\n' > "$A"; chmod 750 "$A"; fi
 /bin/sh -n "$A"
 linkdir=$(mktemp -d /configs/nonpersistant/.one.XXXXXX)
 ln -s "$A" "$linkdir/common_function.sh"
 mv -f "$linkdir/common_function.sh" "$E"
 rmdir "$linkdir"
fi
cd "$D"
ui_row 'Backup' "$K/original"
ui_row 'CLI help' '/systemrw/fastmile help'
ui_step 4 'HTTPS dashboard'
if [ ! -e lan.ip ]; then
 printf '%s\n' "$lan" > "$S/lan.ip"
 place "$S/lan.ip" "$D/lan.ip" 600
fi
if [ "$same" = 0 ];then
 place "$S/portal" "$D/portal.stage" 700
 app=./portal.stage
else app=./portal;fi
"$app" certificate
tls_id=$("$app" fingerprint)
login='none'
ui_ok 'Direct LAN access enabled (no password prompt).'
print_logins(){
 ui_login "$lan" "$login"
 ui_fingerprint "$tls_id"
 ui_heading 'ROUTER ACCESS'
 ui_row 'Nokia web UI' "https://$lan/"
 ui_row 'Nokia web password' 'unchanged'
 ssh_login=$(printf '%s\n' "${SSH_CONNECTION:-}" | awk 'NF==4 && $3 ~ /^[0-9.]+$/ && $4 ~ /^[0-9]+$/ {print "ssh -p " $4 " root@" $3}')
 [ -z "$ssh_login" ] || ui_row 'SSH login' "$ssh_login"
 ui_row 'SSH startup' "${admin_boot#SSH startup        }"
 case "$admin_result" in
  *unchanged) ui_row 'Root password' 'unchanged' ;;
  *unconfirmed*) ui_warn "$admin_result" ;;
  *) ui_row 'Root password' "${admin_result#Root password      }" "$u_key" ;;
 esac
}
trap 'ui_error "Setup interrupted. Verify service status before using these details."; print_logins >&2' EXIT
for f in boot.sh remove.sh register.sh;do place "$S/$f" "$D/$f" 700;done
/bin/sh ./register.sh >/dev/null
if [ "$app" = ./portal.stage ];then mv -f portal.stage portal;fi
touch enabled
launch(){
 if systemctl is-active -q esim-portal;then
  if [ "$same" = 0 ];then systemctl restart esim-portal || return 1;fi
 else /bin/sh ./boot.sh 7>&- || return 1;fi
 n=0
 until portal_ok;do n=$((n+1));[ "$n" -lt 14 ] || return 1;sleep 1;done
}
if ! launch;then
 if [ "$same" = 0 ] && [ -f "$K/previous/portal" ];then
  flock -u 7
  /bin/sh /systemrw/fastmile dashboard rollback 7>&- || {
   ln "$K/previous/portal" "$D/.revert-$$" && mv -f "$D/.revert-$$" "$D/portal"
   systemctl restart esim-portal || :
  }
 else /bin/sh remove.sh || :;fi
 fail 'Dashboard health check failed. Automatic recovery attempted. Review the service.'
fi
ui_ok 'Startup and LAN HTTPS verified.'
ui_step 5 'SIM, APN and USB'
partial=0
if apn_result=$(./portal apn auto); then
 ui_ok "APN: ${apn_result:-auto-detected}"
else
 ui_warn "${apn_result:-Automatic APN check failed.}"
 partial=1
fi
usb=$(cat /etc/usb/boot_hsusb_comp 2>/dev/null || echo unknown)
if [ "$usb" = 90DB ] && [ ! -e usb-data.off ] && [ -x /sbin/usb/compositions/9057 ] &&
 [ /etc/usb/boot_hsusb_comp -ef /systemrw/boot_hsusb_comp ] &&
 [ -d /sys/kernel/config/usb_gadget/g1/functions/gsi.rndis ] &&
 [ -d /sys/kernel/config/usb_gadget/g1/functions/gsi.ecm ] &&
 [ -z "$(cat /sys/kernel/config/usb_gadget/g1/UDC)" ];then
 /sbin/usb/compositions/9057 n 7>&-
 sleep 4
 if [ "$(cat /sys/kernel/config/usb_gadget/g1/idProduct)" = 0x9057 ] && [ -n "$(cat /sys/kernel/config/usb_gadget/g1/UDC)" ] && [ /sys/class/net/rndis0/master -ef /sys/class/net/bridge0 ];then
  echo 9057 > /systemrw/boot_hsusb_comp
  ui_ok 'USB networking ready.'
 else ui_warn 'USB unverified. Previous boot setting kept.'; partial=1;fi
else ui_row 'USB profile' "$usb  /  retained";fi
ui_step 6 'Hardware acceleration'
if [ "$match_engine" = 0 ];then
 ui_diagnostics /bin/sh "$K/fullspeed.sh" --no-start || fail 'FullSpeed staging failed. Inspect backup before retrying.'
fi
if ! admin_apply; then
 ui_warn 'Keep SSH open. Verify access before disconnecting.'
 ui_row 'Access check' "$admin_reason"
 partial=1
else
 case "$admin_action" in
  keep) ui_ok "Persistent SSH already configured (${admin_reason}) — skipped." ;;
  boot-only) ui_ok "Persistent SSH enabled on boot (${admin_unit})." ;;
 esac
fi
sync
if ! healthy;then
 print_logins
 ui_heading 'NETWORK RESTART' "$u_warn"
 ui_warn 'Activation may disconnect Ethernet or restart the Nokia.'
 ui_row 'After reconnecting' '/systemrw/fastmile doctor'
 /bin/sh "$O/offload.sh" on 7>&-
 n=0
 until healthy;do n=$((n+1));[ "$n" -lt 30 ] || { partial=1;ui_warn 'Offload still pending. Run doctor.';break; };sleep 3;done
else
 ui_ok 'FullSpeed is ready.'
fi
/bin/sh /systemrw/fastmile status summary
/bin/sh /systemrw/fastmile internet || ui_note 'The internet test did not change the APN.'
print_logins
trap - EXIT
if [ "$partial" = 1 ];then
 ui_heading 'FINISHED WITH WARNINGS' "$u_warn"
 ui_row 'Dashboard URL' "https://$lan:8080/" "$u_title"
 ui_row 'Diagnostics' '/systemrw/fastmile doctor'
 exit 3
fi
ui_heading 'SETUP COMPLETE' "$u_good"
ui_row 'Dashboard URL' "https://$lan:8080/" "$u_title"
ui_note 'For Ethernet offload, use VLAN 0 and DHCP.'
printf '\n'
