#!/bin/sh
# FastMile One -- self-extracting installer, do not edit the encoded archive.
set -eu
umask 077
PATH=/usr/sbin:/usr/bin:/sbin:/bin
export PATH
unset AOD_DIR OFFLOAD_DELAY CDPATH ENV BASH_ENV
@@UI@@
banner() {
ui_banner <<'ONE_ART'
@@ART@@
ONE_ART
}
case "${1:-install}" in
 help|--help|-h) banner; echo 'sh fastmile-one.sh [check|install|verify|status|cli ...]'; exit 0 ;;
 status) exec /bin/sh /systemrw/fastmile status ;;
 cli) shift; exec /bin/sh /systemrw/fastmile "$@" ;;
 check|--check|verify|install) ;;
 *) ui_error 'Unknown action. Use help.'; exit 2 ;;
esac
case "${1:-install}" in
 install) banner ;;
 verify) ui_mark 'VERIFY' ;;
 *) ui_mark 'COMPATIBILITY' ;;
esac
[ "$#" -le 1 ] || exit 2
[ -f "$0" ] || { ui_error 'Save the installer to a file before running it.'; exit 1; }
if [ "${1:-install}" != verify ]; then
 [ "$(id -u)" = 0 ] && [ "$(uname -m)" = armv7l ] || { ui_error 'Run on a Nokia AOD311NK from root SSH.'; exit 1; }
fi
temp=$(mktemp -d /tmp/fastmile-one.XXXXXX)
cleanup() { case "$temp" in /tmp/fastmile-one.??????) rm -rf "$temp";; esac; }
trap cleanup EXIT
trap 'exit 1' HUP INT TERM
tail -n +@@START@@ "$0" | base64 -d > "$temp/bundle.tar.gz"
echo "@@HASH@@  $temp/bundle.tar.gz" | sha256sum -c - >/dev/null || { ui_error 'Payload integrity check failed.'; exit 1; }
cd "$temp"
gzip -dc bundle.tar.gz > bundle.tar
tar xf bundle.tar
sha256sum -c manifest >/dev/null || exit 1
ui_ok 'Embedded files verified.'
if [ "${1:-install}" = verify ]; then exit 0; fi
/bin/sh ./setup.sh "${1:-install}"
exit $?
# Payload follows
