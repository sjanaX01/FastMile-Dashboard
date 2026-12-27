# First-install configuration for the existing system SSH service only.
# Sourced by setup.sh under the installer lock. No credential files or boot hooks.
bridge_address() {
    # Only use addresses actually assigned to the Nokia LAN. If there are
    # several, require the local side of this SSH connection to select one.
    ip -4 addr show dev bridge0 | awk -v connection="${SSH_CONNECTION:-}" '
      BEGIN { split(connection,s," ") }
      $1=="inet" && $2 ~ /\/24$/ {
        split($2,v,"/")
        if(split(v[1],a,"[.]")!=4) next
        for(i=1;i<=4;i++) if(a[i] !~ /^(0|[1-9][0-9]*)$/ || a[i]>255) next
        if(a[4]==0 || a[4]==255) next
        if(a[1]!=10 && !(a[1]==172 && a[2]>=16 && a[2]<=31) && !(a[1]==192 && a[2]==168)) next
        only=v[1]; count++
        if(only==s[3]) matched=only
      }
      END { if(matched!="") print matched; else if(count==1) print only; else exit 1 }'
}

native_ssh() {
    # Match the actual SSH connection to the running system service. Refuse
    # wildcard bindings, other interfaces, socket activation and unknown PIDs.
    endpoint=$(printf '%s\n' "${SSH_CONNECTION:-}" | awk -v localip="$lan" -v prefix="${lan%.*}." '
      NF == 4 && index($1,prefix)==1 && $3 == localip &&
      $4 ~ /^[0-9]+$/ && $4 > 0 && $4 <= 65535 {print $3 ":" $4}')
    [ -n "$endpoint" ] || return 1
    for unit in sshd.service ssh.service; do
        systemctl is-active -q "$unit" 2>/dev/null || continue
        pid=$(systemctl show -p MainPID "$unit" 2>/dev/null | sed -n 's/^MainPID=//p')
        case "$pid" in ''|0|*[!0-9]*) continue;; esac
        netstat -lntp 2>/dev/null | awk -v p="$pid" -v addr="$endpoint" '
          $1 ~ /^tcp/ && $6 == "LISTEN" {
            if ($7 ~ ("^" p "/sshd$") && $4 == addr) ok=1
            else if ($7 ~ ("^" p "/") || $4 == addr) bad=1
          }
          END {exit !(ok && !bad)}' || continue
        boot=$(systemctl is-enabled "$unit" 2>/dev/null || :)
        case "$boot" in enabled|disabled) return 0;; esac
    done
    return 1
}

admin_plan() {
    admin_action=keep
    admin_result='Root password      unchanged'
    admin_boot='SSH startup        unchanged'
    for old in /systemrw/aod-access /systemrw/root-ssh /systemrw/superadmin-restore.sh; do
        if [ -e "$old" ] || [ -L "$old" ]; then
            admin_boot='SSH startup        already persistent (skipped)'
            admin_reason='existing access manager'
            return
        fi
    done
    if [ -e "$K" ] || [ -e "$D" ] || [ -e "$O" ] || [ "$layout" != fresh ]; then
        if native_ssh; then
            admin_unit=$unit
            if [ "$boot" = enabled ]; then
                admin_boot="SSH startup        $unit already enabled (skipped)"
                admin_reason='already enabled on boot'
            else
                admin_action=boot-only
                admin_boot="SSH startup        $unit ($boot)"
                admin_reason='enable persistent SSH on boot'
            fi
        else
            admin_reason='existing installation'
        fi
        return
    fi
    if ! native_ssh; then
        admin_action=unsupported
        admin_reason='cannot confirm a native LAN-only SSH service'
        return
    fi
    admin_unit=$unit
    admin_action=boot
    admin_boot="SSH startup        $unit ($boot)"
    if ! [ -t 1 ] && [ "${FASTMILE_CONSOLE:-}" != 1 ]; then
        admin_reason='no output terminal for the new password'
        return
    fi
    if ! command -v chpasswd >/dev/null || ! command -v openssl >/dev/null ||
       ! LC_ALL=C passwd -S root 2>/dev/null | awk '$1=="root" && ($2=="P" || $2=="PS"){ok=1} END{exit !ok}'; then
        admin_reason='password tools unavailable or root password status unconfirmed'
        return
    fi
    admin_action=both
    admin_reason='generate a new root password once'
}

admin_apply() {
    [ "$admin_action" != keep ] || return 0
    [ "$admin_action" != unsupported ] || return 1
    if ! native_ssh || [ "$unit" != "$admin_unit" ]; then
        admin_boot='SSH startup        service changed since preflight, skipped'
        return 1
    fi
    if [ "$boot" = disabled ]; then
        if ! systemctl enable "$unit" || [ "$(systemctl is-enabled "$unit" 2>/dev/null || :)" != enabled ]; then
            admin_boot="SSH startup        $unit enablement unverified"
            return 1
        fi
    fi
    admin_boot="SSH startup        $unit enabled (existing port ${endpoint##*:})"
    [ "$admin_action" != boot-only ] || return 0
    [ "$admin_action" = both ] || return 1
    # Print over the current terminal before committing, in case the connection
    # drops. Use a shell builtin and stdin only. Do not store the plaintext.
    set +x
    random_part=$(openssl rand -hex 12) || return 1
    case "$random_part" in *[!0-9a-f]*) return 1;; esac
    [ "${#random_part}" = 24 ] || return 1
    new_root="Fm9!${random_part}"
    unset random_part
    ui_warn 'Save this proposed root password before reconnecting.'
    ui_row 'Proposed password' "$new_root" "$u_key" || return 1
    admin_result='Root password      update unconfirmed. Keep this session open and verify access.'
    if printf 'root:%s\n' "$new_root" | chpasswd -c SHA512; then
        admin_result="Root password      $new_root"
        unset new_root
        ui_ok 'Root password updated. Verify a second login first.'
        return 0
    fi
    unset new_root
    return 1
}
