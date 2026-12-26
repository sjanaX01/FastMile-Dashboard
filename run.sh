#!/bin/sh
# Portable host-side runner. From a terminal use sh run.sh on Linux or macOS.
set -eu
umask 077
unset CDPATH AOD_SSH_PASSWORD FASTMILE_ASKPASS
cd -P "$(dirname "$0")"
. ./src/ui.sh
die() { ui_error "$*"; exit 1; }
action= target= port=
while [ "$#" -gt 0 ]; do
    case "$1" in
    --host|-H)
        [ -z "$target" ] && [ -n "${2:-}" ] || die 'Specify one --host IPv4 address'
        target=$2; shift ;;
    --port|-p)
        [ -z "$port" ] && [ -n "${2:-}" ] || die 'Specify one --port number'
        port=$2; shift ;;
    help|-h|--help)
        ui_mark 'HELP'
        ui_row 'Install or update' 'sh run.sh 192.168.0.1 22'
        ui_row 'Named arguments' 'sh run.sh --host 192.168.0.1 --port 22'
        ui_heading 'LOCAL TOOLS'
        ui_row 'preview' 'View a sample installation'
        ui_row 'build' 'Rebuild and test both installers'
        ui_row 'verify' 'Check source and build integrity'
        ui_heading 'ROUTER COMMANDS'
        ui_row 'check' 'Check compatibility without installing'
        ui_row 'status' 'Show system and network status'
        ui_row 'doctor' 'Diagnose offload and connectivity'
        ui_row 'password-reset' 'Reset only the dashboard password'
        ui_warn 'Reset ends active dashboard sessions.'
        exit 0 ;;
    preview) cd src; exec /bin/sh preview.sh ;;
    install|update|build|verify|check|status|doctor|password-reset)
        [ -z "$action" ] || die 'Only one action is allowed'
        action=$1 ;;
    [0-9]*)
        if [ -z "$target" ]; then target=$1
        elif [ -z "$port" ]; then port=$1
        else die 'Too many SSH parameters'; fi ;;
    *) die 'Use sh run.sh help' ;;
    esac
    shift
done
action=${action:-install}
if [ "$action" = update ]; then action=install; fi
target=${target:-${AOD_HOST:-192.168.0.1}}
port=${port:-${AOD_PORT:-22}}
case "$target" in *[!0-9.]*) die 'Expected a private IPv4 address';; esac
printf '%s\n' "$target" | awk -F '[.]' '
    NF != 4 {exit 1}
    {for(i=1;i<=4;i++) if($i !~ /^(0|[1-9][0-9]*)$/ || length($i)>3 || $i>255) exit 1}
    $1==10 || ($1==172 && $2>=16 && $2<=31) || ($1==192 && $2==168) {exit 0}
    {exit 1}' || die 'Expected a private IPv4 address'
case "$port" in ''|*[!0-9]*|0*|??????*) die 'Invalid SSH port';; esac
[ "$port" -le 65535 ] || die 'Invalid SSH port'

manifest=dist/files.sha256
pkg=dist/fastmile-one.sh
if command -v sha256sum >/dev/null 2>&1; then
    verify_hashes() { sha256sum -c "$manifest"; }
elif command -v shasum >/dev/null 2>&1; then
    verify_hashes() { shasum -a 256 -c "$manifest"; }
else
    die 'Install sha256sum or shasum first.'
fi
current() {
    [ -s "$manifest" ] && [ -s "$pkg" ] && [ -d src ] || return 1
    expected=$(awk 'substr($0,67,4)=="src/" {n++} END{print n+0}' "$manifest")
    actual=$(find src -type f ! -name .DS_Store ! -name Thumbs.db | wc -l)
    [ "$expected" -gt 0 ] && [ "$expected" -eq "$actual" ] || return 1
    verify_hashes >/dev/null 2>&1
}
if [ "$action" = verify ]; then
    current || die 'Source or output differs. Run sh run.sh build to rebuild locally.'
    ui_mark 'VERIFY'
    ui_ok 'Source and both installers verified.'
    exit 0
fi
if [ "$action" = build ] || ! current; then
    for tool in python3 go node; do
        command -v "$tool" >/dev/null 2>&1 || die "Missing $tool. Rebuilds need Python 3.11+, Go 1.25+ and Node.js."
    done
    ui_mark 'BUILD'
    ui_note 'Rebuilding from src. No connection until checks pass.'
    python3 -I -u src/pack.py || die 'Build failed. Deployment cancelled.'
    current || die 'Verification failed. Deployment cancelled.'
    ui_ok 'Verified both installers in dist.'
    if [ "$action" = build ]; then exit 0; fi
fi

command -v ssh >/dev/null 2>&1 || die 'OpenSSH client required.'
router() {
    ssh -T -p "$port" -o StrictHostKeyChecking=yes -o ConnectTimeout=10 \
        -o BatchMode=no -o NumberOfPasswordPrompts=1 -o ForwardAgent=no -o ClearAllForwardings=yes \
        -o ServerAliveInterval=15 -o ServerAliveCountMax=4 "root@$target" "export FM_COLOR=$ui_color FM_WIDTH=$ui_width; $1"
}
ui_host "$(printf '%s' "$action" | tr '[:lower:]' '[:upper:]')" "$target" "$port"
ui_ok 'Local package verified.'
printf '\n'
case "$action" in
    status|doctor|password-reset) router "/bin/sh /systemrw/fastmile $action" </dev/null ;;
    install|check)
        digest=$(awk '$2=="dist/fastmile-one.sh" {print $1}' "$manifest")
        case "$digest" in *[!0-9a-f]*) die 'Invalid router package checksum';; esac
        [ "${#digest}" -eq 64 ] || die 'Missing router package checksum'
        console=0
        if [ -t 1 ]; then console=1; fi
        remote="set -eu; umask 077; export FASTMILE_CONSOLE=$console;"
        remote="$remote f=\$(mktemp /tmp/fastmile.XXXXXX); trap 'rm -f \"\$f\"' EXIT;"
        remote="$remote cat > \"\$f\"; echo \"$digest  \$f\" | sha256sum -c - >/dev/null;"
        remote="$remote /bin/sh \"\$f\" $action"
        router "$remote" < "$pkg" ;;
esac
