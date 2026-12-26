#!/bin/sh
# Nokia AOD311NK R3: authorized local administration on an already-rooted device.
set -eu
umask 077
PATH=/usr/sbin:/usr/bin:/sbin:/bin

D=/systemrw/aod-access
A=/systemrw/common_function.sh
E=/configs/nonpersistant/common_function.sh
M=/systemrw/offload/aic-startup.sh
W=InternetGatewayDevice.X_Authentication.WebAccount

fail() { echo "ERROR: $*" >&2; exit 1; }

# ---------- Pre-flight checks ----------
[ "$(id -u)" = 0 ] || fail 'Run from an existing root shell.'
[ "$(uname -m)" = armv7l ] || fail 'Unexpected architecture.'
[ -t 0 ] || fail 'Interactive terminal required (SSH -t or a local root shell).'

for t in ssh-keygen passwd openssl curl jq cfgcli systemctl systemd-run \
         ip iptables timeout flock stat awk od stty netstat; do
    command -v "$t" >/dev/null || fail "Missing $t"
done

[ -x /usr/sbin/sshd ] || fail 'OpenSSH server missing.'
[ ! -e "$D" ] && [ ! -L "$D" ] || fail "$D already exists; fresh install only."
[ ! -e /systemrw/root-ssh ] && [ ! -e /systemrw/superadmin-restore.sh ] ||
    fail 'Previous access installation detected.'
ip -4 addr show dev bridge0 | grep -q '192\.168\.0\.1/24' ||
    fail 'Unexpected management interface.'
[ -d /configs/nonpersistant ] && [ ! -L /configs/nonpersistant ] ||
    fail 'AIC directory missing.'
[ -d /systemrw ] && [ -w /systemrw ] || fail 'Persistent storage unavailable.'

if netstat -lnt 2>/dev/null | grep -q ':2222[[:space:]]'; then
    fail 'TCP port 2222 already in use.'
fi

safe_file() {
    [ -f "$1" ] && [ ! -L "$1" ] &&
    case "$(stat -c '%u:%g:%a' "$1")" in
        0:0:600|0:0:640|0:0:644|0:0:700|0:0:750|0:0:755) true ;;
        *) false ;;
    esac
}

# ---------- Locate boot hook ----------
target=$(readlink "$E" 2>/dev/null || true)

if [ "$target" = "$A" ] && safe_file "$A"; then
    base=$A
elif [ "$target" = "$M" ] && safe_file "$M" && [ ! -e "$A" ] && [ ! -L "$A" ]; then
    base=$M
elif [ ! -e "$E" ] && [ ! -L "$E" ] && [ ! -e "$A" ] && [ ! -L "$A" ] &&
     safe_file /bin/common_function.sh &&
     grep -q '/configs/nonpersistant/common_function.sh' \
         /bin/alarm_action.sh /bin/dump_info.sh 2>/dev/null; then
    base=/bin/common_function.sh
else
    fail 'Unrecognized boot-hook layout; no changes made.'
fi

grep -Eq 'aod-root-ssh|aod-superadmin-restore|AOD_ACCESS_BEGIN' "$base" &&
    fail 'Conflicting access startup found.'

# ---------- cfgcli helper ----------
cfgget() {
    timeout 10 cfgcli -g "$1" 2>/dev/null |
        awk -v k="$1=" '
            index($0,k)==1 { print substr($0,length(k)+1); found=1; exit }
            END { if(!found) exit 1 }
        '
}

# ---------- Read and validate initial WebAccount state ----------
echo 'Reading firmware authentication settings...'

# Accept both fresh (disabled) and already-provisioned (enabled) states.
enabled=$(cfgget "$W.Enable") || fail 'Cannot read WebAccount.Enable.'
case "$enabled" in
    true|True|1|false|False|0) ;;
    *) fail "Unexpected WebAccount.Enable value: $enabled" ;;
esac

[ "$(cfgget "$W.UserName")" = superadmin ] ||
    fail 'Unexpected WebAccount username; refusing to touch a non-stock account.'
[ "$(cfgget "$W.Priority")" = 1 ] ||
    fail 'Unexpected WebAccount priority; refusing to touch a non-stock account.'

echo "WebAccount.Enable is currently: $enabled (continuing)."

# Fetch the actual firmware login challenge iteration count
nonce=$(curl -ksS --max-time 12 \
    --data 'userName=admin' \
    'https://192.168.0.1/login_web_app.cgi?nonce') ||
    fail 'Could not obtain local firmware login challenge.'

iter=$(printf '%s' "$nonce" |
    jq -er '.iterations | if type=="number" then . else tonumber end') ||
    fail 'Firmware did not report its hash iteration count.'

case "$iter" in
    ''|*[!0-9]*) fail 'Invalid iteration count.' ;;
esac
[ "$iter" -ge 1 ] && [ "$iter" -le 10000 ] ||
    fail 'Unsupported iteration count.'
echo "Firmware hash iterations: $iter"

# ---------- Read new password interactively ----------
printf 'New superadmin password (12-32 supported ASCII characters): ' >/dev/tty
stty -echo </dev/tty
trap 'stty echo </dev/tty 2>/dev/null || true' EXIT HUP INT TERM

IFS= read -r pw </dev/tty
printf '\nConfirm superadmin password: ' >/dev/tty
IFS= read -r pw2 </dev/tty
stty echo </dev/tty
printf '\n' >/dev/tty
trap - EXIT HUP INT TERM

[ "$pw" = "$pw2" ] || fail 'Passwords do not match.'
printf '%s\n' "$pw" |
    LC_ALL=C grep -Eq '^[A-Za-z0-9!#+,./:=@_-]{12,32}$' ||
    fail 'Use 12-32 characters: letters, numbers or !#+,./:=@_-'
unset pw2

# ---------- Create persistent directory and backups ----------
mkdir -m 700 "$D"
mkdir -m 700 "$D/backup"

for f in UserName Priority Enable Salt Password; do
    cfgget "$W.$f" > "$D/backup/web.$f" ||
        fail "Cannot back up WebAccount.$f; no account changes made."
done

# Password/Salt may be masked by cfgcli; record readability for rollback guidance.
for f in Salt Password; do
    v=$(cat "$D/backup/web.$f" 2>/dev/null || true)
    if [ -n "$v" ] && ! printf '%s' "$v" | grep -Eq '^\*+$'; then
        echo "$f backup readable."
        echo readable > "$D/backup/web.$f.status"
    else
        echo "WARNING: Original WebAccount.$f is masked or empty."
        echo "WARNING: Automatic rollback of $f will be skipped."
        echo masked > "$D/backup/web.$f.status"
    fi
done

# Back up root shadow record
awk -F: '$1=="root" { print $2 ":" $3; ok=1; exit }
         END { if(!ok) exit 1 }' /etc/shadow > "$D/backup/root.record"

printf '%s\n' "$target" > "$D/backup/hook-target"
if [ "$base" = "$A" ]; then
    cp -p "$A" "$D/backup/common_function.sh"
fi

# ---------- Generate new superadmin password hash ----------
salt=$(openssl rand -hex 8)
printf '%s\n' "$salt" > "$D/web.salt"
printf '%s%s' "$salt" "$pw" | openssl dgst -sha256 -binary > "$D/.digest"
unset pw

n=1
while [ "$n" -lt "$iter" ]; do
    openssl dgst -sha256 -binary "$D/.digest" > "$D/.next"
    mv -f "$D/.next" "$D/.digest"
    n=$((n + 1))
done

od -An -tx1 -v "$D/.digest" | tr -d ' \n' > "$D/web.hash"
printf '\n' >> "$D/web.hash"
rm -f "$D/.digest"

[ "$(wc -c < "$D/web.hash")" -eq 65 ] ||
    fail 'Web password hash generation failed.'

# ---------- Generate SSH host key and config ----------
ssh-keygen -q -t ed25519 -N '' -f "$D/host_key"

cat > "$D/sshd_config" <<'EOF'
Port 2222
AddressFamily inet
ListenAddress 192.168.0.1
HostKey /systemrw/aod-access/host_key
PidFile /run/aod-access-sshd.pid
PermitRootLogin yes
PasswordAuthentication yes
PermitEmptyPasswords no
ChallengeResponseAuthentication no
UsePAM no
AllowUsers root
MaxAuthTries 3
LoginGraceTime 30
AllowTcpForwarding no
AllowAgentForwarding no
X11Forwarding no
PermitTunnel no
EOF

mkdir -p /run/sshd
/usr/sbin/sshd -t -f "$D/sshd_config" ||
    fail 'SSH configuration test failed.'

# ---------- Generate shadow.sh ----------
cat > "$D/shadow.sh" <<'EOF'
#!/bin/sh
set -eu
umask 077
D=/systemrw/aod-access
F=${1:-$D/root.record}
[ -s "$F" ]

exec 9>/run/aod-access-shadow.lock
flock -x 9

current=$(awk -F: '$1=="root"{print $2 ":" $3; exit}' /etc/shadow)
[ "$current" != "$(cat "$F")" ] || exit 0

T=$(mktemp /etc/.aod-shadow.XXXXXX)
trap 'rm -f "$T"' EXIT HUP INT TERM

cp -p /etc/shadow "$T"
awk -F: -v file="$F" '
    BEGIN { OFS=":"; if ((getline v < file)!=1) exit 1; split(v,a,":") }
    $1=="root" { $2=a[1]; $3=a[2]; ok=1 }
    { print }
    END { if(!ok) exit 1 }
' /etc/shadow > "$T"

mv -f "$T" /etc/shadow
EOF

# ---------- Generate firewall.sh ----------
cat > "$D/firewall.sh" <<'EOF'
#!/bin/sh
set -eu

iptables -w -N AOD2222_IN 2>/dev/null || true

iptables -w -C AOD2222_IN -i bridge0 -s 192.168.0.0/24 -j ACCEPT 2>/dev/null ||
    iptables -w -I AOD2222_IN 1 -i bridge0 -s 192.168.0.0/24 -j ACCEPT

iptables -w -C AOD2222_IN -j DROP 2>/dev/null ||
    iptables -w -A AOD2222_IN -j DROP

iptables -w -C INPUT -d 192.168.0.1 -p tcp --dport 2222 -j AOD2222_IN 2>/dev/null ||
    iptables -w -I INPUT 1 -d 192.168.0.1 -p tcp --dport 2222 -j AOD2222_IN
EOF

# ---------- Generate web.sh ----------
cat > "$D/web.sh" <<'EOF'
#!/bin/sh
set -eu
D=/systemrw/aod-access
W=InternetGatewayDevice.X_Authentication.WebAccount

cfgget() {
    timeout 10 cfgcli -g "$1" 2>/dev/null |
        awk -v k="$1=" '
            index($0,k)==1 { print substr($0,length(k)+1); found=1; exit }
            END { if(!found) exit 1 }
        '
}

setval() {
    timeout 20 cfgcli --save-flash-now -s "$W.$1" "$2"
}

case "${1:-check}" in
check)
    # Salt and Password are masked by cfgcli on this firmware,
    # so verification relies on the unmasked fields only.
    [ "$(cfgget "$W.Enable")" = true ] &&
    [ "$(cfgget "$W.UserName")" = superadmin ] &&
    [ "$(cfgget "$W.Priority")" = 1 ]
    ;;
apply)
    setval Salt "$(cat "$D/web.salt")"
    setval Password "$(cat "$D/web.hash")"
    setval Enable true
    "$0" check
    ;;
repair)
    user=$(cfgget "$W.UserName")
    priority=$(cfgget "$W.Priority")
    enabled=$(cfgget "$W.Enable")

    [ "$user" = superadmin ] || setval UserName superadmin
    [ "$priority" = 1 ] || setval Priority 1
    [ "$enabled" = true ] || setval Enable true

    # Masked reads cannot tell us whether Salt/Password are correct;
    # rewriting them is idempotent.
    setval Salt "$(cat "$D/web.salt")"
    setval Password "$(cat "$D/web.hash")"

    "$0" check
    ;;
rollback)
    setval Enable false
    setval UserName "$(cat "$D/backup/web.UserName")"
    setval Priority "$(cat "$D/backup/web.Priority")"

    for f in Salt Password; do
        st=$(cat "$D/backup/web.$f.status" 2>/dev/null || echo masked)
        if [ "$st" = readable ]; then
            setval "$f" "$(cat "$D/backup/web.$f")"
        else
            echo "NOTE: Original $f was masked/unreadable; skipping restore." >&2
        fi
    done

    setval Enable "$(cat "$D/backup/web.Enable")"
    ;;
*)
    exit 2
    ;;
esac
EOF

# ---------- Generate start-ssh.sh ----------
cat > "$D/start-ssh.sh" <<'EOF'
#!/bin/sh
set -eu
D=/systemrw/aod-access

n=0
until ip -4 addr show dev bridge0 2>/dev/null |
      grep -q '192\.168\.0\.1/24'; do
    n=$((n + 1))
    [ "$n" -lt 60 ] || exit 1
    sleep 5
done

mkdir -p /run/sshd
"$D/shadow.sh"
"$D/firewall.sh"
/usr/sbin/sshd -t -f "$D/sshd_config"
exec /usr/sbin/sshd -D -f "$D/sshd_config"
EOF

# ---------- Generate guard.sh ----------
cat > "$D/guard.sh" <<'EOF'
#!/bin/sh
D=/systemrw/aod-access
sleep 60
repairs=0

while [ -f "$D/enabled" ]; do
    "$D/shadow.sh" || echo 'Root credential restore failed' >&2
    "$D/firewall.sh" || echo 'SSH firewall restore failed' >&2

    if [ "$repairs" -lt 3 ] &&
       timeout 10 cfgcli -g \
           InternetGatewayDevice.X_Authentication.WebAccount.Enable \
           2>/dev/null | grep -Eq 'Enable=(true|false)$' &&
       ! "$D/web.sh" check; then
        repairs=$((repairs + 1))
        "$D/web.sh" repair || echo 'WebAccount repair failed' >&2
    fi

    sleep 30
done
EOF

# ---------- Generate boot.sh ----------
cat > "$D/boot.sh" <<'EOF'
#!/bin/sh
D=/systemrw/aod-access
[ -f "$D/enabled" ] || exit 0

for unit in aod-root-ssh aod-superadmin-restore; do
    if ! systemctl is-active -q "$unit.service"; then
        case "$unit" in
            aod-root-ssh) script=start-ssh.sh ;;
            *) script=guard.sh ;;
        esac
        systemctl reset-failed "$unit.service" 2>/dev/null || true
        systemd-run --no-block --unit="$unit" \
            -p Restart=on-failure -p RestartSec=15 \
            /bin/sh "$D/$script" >/dev/null 2>&1 || true
    fi
done
EOF

# ---------- Generate manage.sh ----------
cat > "$D/manage.sh" <<'EOF'
#!/bin/sh
set -eu
D=/systemrw/aod-access

case "${1:-status}" in
status)
    for unit in aod-root-ssh aod-superadmin-restore; do
        printf '%s: ' "$unit"
        systemctl is-active "$unit.service" || true
    done
    netstat -lntp 2>/dev/null | grep ':2222' || true
    for f in Enable UserName Priority; do
        cfgcli -g "InternetGatewayDevice.X_Authentication.WebAccount.$f"
    done
    [ ! -f "$D/enabled" ] || echo 'Boot marker enabled'
    ls -l /configs/nonpersistant/common_function.sh
    ;;
disable)
    rm -f "$D/enabled"
    systemctl stop aod-superadmin-restore.service aod-root-ssh.service \
        2>/dev/null || true

    while iptables -w -C INPUT -d 192.168.0.1 -p tcp --dport 2222 \
          -j AOD2222_IN 2>/dev/null; do
        iptables -w -D INPUT -d 192.168.0.1 -p tcp --dport 2222 \
            -j AOD2222_IN
    done
    iptables -w -F AOD2222_IN 2>/dev/null || true
    iptables -w -X AOD2222_IN 2>/dev/null || true

    echo 'Auto-start disabled; root and web credentials themselves unchanged.'
    ;;
rollback)
    "$0" disable
    "$D/web.sh" rollback
    "$D/shadow.sh" "$D/backup/root.record"
    sync
    echo 'Original account values restored (masked fields may need manual fix).'
    ;;
*)
    echo 'Usage: manage.sh status|disable|rollback'
    exit 2
    ;;
esac
EOF

chmod 700 "$D"/*.sh
for f in "$D"/*.sh; do sh -n "$f"; done

# ---------- Build and validate the boot hook ----------
T=$(mktemp /systemrw/.aod-access-hook.XXXXXX)

if [ "$base" = "$A" ]; then
    cp -p "$A" "$T"
else
    printf '#!/bin/sh\n. %s\n' "$base" > "$T"
fi

cat >> "$T" <<'EOF'

# AOD_ACCESS_BEGIN
if [ -f /systemrw/aod-access/enabled ]; then
    /bin/sh /systemrw/aod-access/boot.sh </dev/null >/dev/null 2>&1 &
fi
# AOD_ACCESS_END
EOF

chmod 750 "$T"
sh -n "$T" || fail 'Boot hook syntax invalid.'

# ---------- Set root SSH password ----------
echo 'Set a different, strong ROOT SSH password:'
passwd -a sha512 root </dev/tty >/dev/tty

awk -F: '$1=="root" && $2 ~ /^\$6\$/ { print $2 ":" $3; ok=1; exit }
         END { if(!ok) exit 1 }' /etc/shadow > "$D/root.record" ||
    fail 'Root password was not saved in SHA-512 crypt format.'

# ---------- Apply WebAccount and enable ----------
"$D/web.sh" apply || fail 'WebAccount setup failed. See rollback instructions.'

touch "$D/enabled"
mv -f "$T" "$A"

if [ "$target" != "$A" ]; then
    L=$(mktemp /configs/nonpersistant/.aod-access.XXXXXX)
    rm -f "$L"
    ln -s "$A" "$L"
    mv -f "$L" "$E"
fi

sync
"$D/boot.sh"

echo 'Access setup staged. Wait for the SSH listener, test both logins, then reboot.'
echo 'SSH: ssh -p 2222 root@192.168.0.1'
echo 'Web UI: https://192.168.0.1/ (superadmin)'
echo 'Status: sh /systemrw/aod-access/manage.sh status'
echo 'Keep the original root connection open until you verify both new logins.'