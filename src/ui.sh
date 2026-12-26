# Shared terminal rendering for the local shell, installer and installed CLI.
# No cursor movement, prompts or screen clearing. SSH uses a pipe for uploads.
ui_init() {
    ui_width=${FM_WIDTH:-${COLUMNS:-}}
    if [ -z "$ui_width" ] && [ -t 1 ]; then
        ui_width=$(stty size 2>/dev/null | awk '{print $2}' || :)
    fi
    case "$ui_width" in ''|0*|*[!0-9]*|?????*) ui_width=80;; esac
    [ "$ui_width" -ge 32 ] || ui_width=32
    [ "$ui_width" -le 88 ] || ui_width=88
    ui_color=0
    if [ -z "${NO_COLOR:-}" ] && [ "${FM_COLOR:-}" != 0 ] &&
       { [ "${FM_COLOR:-}" = 1 ] || { [ -t 1 ] && [ "${TERM:-}" != dumb ]; }; }; then
        ui_color=1
    fi
    u_clear= u_title= u_rule= u_good= u_warn= u_bad= u_key= u_bold=
    if [ "$ui_color" = 1 ]; then
        ui_esc=$(printf '\033')
        u_clear="$ui_esc[0m"; u_bold="$ui_esc[1m"; u_title="$ui_esc[1;36m"
        u_rule="$ui_esc[36m"; u_good="$ui_esc[1;32m"; u_warn="$ui_esc[1;33m"
        u_bad="$ui_esc[1;31m"; u_key="$ui_esc[1;35m"
    fi
    ui_dash=----------------------------------------------------------------------------------------
}
ui_init
ui_heading() {
    ui_left=$(($ui_width - ${#1} - 6))
    printf '\n  %s%s%s' "${2:-$u_title}" "$1" "$u_clear"
    if [ "$ui_left" -ge 4 ]; then printf '  %s%.*s%s' "$u_rule" "$ui_left" "$ui_dash" "$u_clear"; fi
    printf '\n'
}
ui_step() { ui_heading "0$1/0${ui_total:-6}   $2"; }
ui_row() {
    # Wrap long values below the label. Keep URLs, keys and commands copyable.
    if [ $((${#2} + 25)) -gt "$ui_width" ]; then
        printf '    %s\n      %s%s%s\n' "$1" "${3:-$u_bold}" "$2" "$u_clear"
    else
        printf '    %-20s%s%s%s\n' "$1" "${3:-$u_bold}" "$2" "$u_clear"
    fi
}
ui_text() {
    if [ $((${#2} + $1)) -lt "$ui_width" ]; then printf '%s\n' "$2"; return; fi
    printf '%s\n' "$2" | awk -v indent="$1" -v width="$ui_width" '
      { for(i=1;i<=NF;i++){
          if(n && n+length($i)+indent+1>=width) {printf "\n%*s", indent, ""; n=0}
          if(n) {printf " "; n++}
          printf "%s",$i; n+=length($i)
        }
        print ""; n=0
      }'
}
ui_note() { printf '    '; ui_text 4 "$1"; }
ui_ok() { printf '    %s[OK]%s   ' "$u_good" "$u_clear"; ui_text 11 "$1"; }
ui_warn() { printf '    %s[!]%s    ' "$u_warn" "$u_clear"; ui_text 11 "$1"; }
ui_error() { { printf '\n  %s[ERROR]%s  ' "$u_bad" "$u_clear"; ui_text 11 "$1"; } >&2; }
# Keep vendor exit codes intact and leave its stderr live.
ui_diagnostics() {
    ui_rc=0
    ui_output=$("$@") || ui_rc=$?
    while IFS= read -r ui_line; do
        case "$ui_line" in
            '') ;;
            *WARNING*|*MISSING*|*'NOT in IPACM'*) ui_warn "$ui_line" ;;
            *offloaded) ui_ok "$ui_line" ;;
            *) ui_note "$ui_line" ;;
        esac
    done <<DETAILS
$ui_output
DETAILS
    return "$ui_rc"
}
ui_mark() { ui_heading "FASTMILE ONE   /   $1"; }
ui_banner() {
    if [ "$ui_width" -ge 72 ]; then
        printf '\n'
        while IFS= read -r ui_art || [ -n "$ui_art" ]; do
            case "$ui_art" in
                ===*) continue ;;
                *'Created by'*|*'Master Toolkit'*) ui_ink=$u_clear ;;
                *'FastMile One'*) ui_ink=$u_bold ;;
                *) ui_ink=$u_title ;;
            esac
            printf '  %s%s%s\n' "$ui_ink" "$ui_art" "$u_clear"
        done
        printf '\n'
    else
        cat >/dev/null
        ui_mark 'NOKIA ODU'
        ui_note 'AOD311NK  /  5G Outdoor CPE'
    fi
}
ui_state() {
    case "$2" in
        active|enabled|connected|configured|yes|true) ui_row "$1" "$2" "$u_good" ;;
        failed|error) ui_row "$1" "$2" "$u_bad" ;;
        *) ui_row "$1" "$2" "$u_warn" ;;
    esac
}
ui_login() {
    ui_heading 'DASHBOARD ACCESS' "$u_good"
    ui_row 'Open in browser' "https://$1:8080/" "$u_title"
    ui_row 'Login' 'None required (direct LAN access)' "$u_good"
    ui_row 'Boot startup' 'Enabled (persistent)' "$u_good"
    ui_row 'Updates' 'Settings -> Dashboard update (ZIP / .sh)'
}
ui_fingerprint() {
    ui_row 'HTTPS SHA-256' "${1#HTTPS SHA-256     }"
}
ui_host() {
    ui_mark "$1"
    ui_row 'SSH target' "root@$2  /  port $3" "$u_title"
}
