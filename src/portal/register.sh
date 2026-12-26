#!/bin/sh
set -eu
cd /systemrw/esim-portal
a=/systemrw/common_function.sh
e=/configs/nonpersistant/common_function.sh
test -f "$a" && test ! -L "$a"
mkdir -p /configs/nonpersistant
if [ ! -e "$e" ] && [ ! -L "$e" ]; then
    ln -s "$a" "$e"
fi
test "$a" -ef "$e"
sh -n "$a"
sh -n boot.sh
sh -n remove.sh
if ! grep -qF '# FastMile eSIM portal 8080' "$a"; then
    [ -e startup.before ] || cp -p "$a" startup.before
    t=$(mktemp /systemrw/.esim-start.XXXXXX)
    sed '/# FastMile eSIM portal 8443$/d' "$a" > "$t"
    printf '\n%s\n' 'if [ -f /systemrw/esim-portal/enabled ]; then /bin/sh /systemrw/esim-portal/boot.sh </dev/null >/dev/null 2>&1 & fi # FastMile eSIM portal 8080' >> "$t"
    chmod --reference="$a" "$t" 2>/dev/null || chmod 750 "$t"
    sh -n "$t"
    mv "$t" "$a"
fi
sh -n "$a"
test "$(grep -cF '# FastMile eSIM portal 8080' "$a")" = 1
# Also hook into /configs/nokia_operator.sh when present so startup survives resets of /configs/nonpersistant
if [ -f /configs/nokia_operator.sh ] && ! grep -qF '# FastMile eSIM portal 8080' /configs/nokia_operator.sh; then
    hook='if [ -f /systemrw/esim-portal/enabled ]; then /bin/sh /systemrw/esim-portal/boot.sh </dev/null >/dev/null 2>&1 & fi # FastMile eSIM portal 8080'
    t=$(mktemp /configs/.nokia-op.XXXXXX)
    awk -v h="$hook" '/^exit 0$/ && !done { print h; done=1 } { print } END { if (!done) print h }' /configs/nokia_operator.sh > "$t"
    chmod --reference=/configs/nokia_operator.sh "$t" 2>/dev/null || chmod 755 "$t"
    sh -n "$t" && mv "$t" /configs/nokia_operator.sh
fi
sync
echo "Startup verified."
