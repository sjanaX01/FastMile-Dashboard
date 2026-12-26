#!/bin/sh
# Local terminal demo, using only sample values.
set -eu
. ./ui.sh
ui_host 'PREVIEW  /  SAMPLE DATA' 192.168.0.1 22
ui_note 'Offline preview. No connection or changes.'
ui_banner < banner.txt
ui_ok 'Embedded files verified.'
ui_step 1 'Router checks'
ui_row 'Device' 'AOD311NK  /  r4'
ui_row 'Kernel' '5.4.281'
ui_row 'LAN' '192.168.0.1/24  on  bridge0'
ui_step 2 'FullSpeed v2 and IPA'
ui_ok 'Already active. No network restart needed.'
ui_step 3 'Backup and CLI'
ui_row 'Backup' '/systemrw/fastmile-one/original'
ui_row 'CLI help' '/systemrw/fastmile help'
ui_step 4 'HTTPS dashboard'
ui_ok 'Direct LAN access enabled (no password prompt).'
ui_ok 'Startup and LAN HTTPS verified.'
ui_step 5 'SIM, APN and USB'
ui_ok 'APN: Connected APN retained.'
ui_row 'USB profile' '9057  /  retained'
ui_step 6 'Hardware acceleration'
ui_ok 'FullSpeed is ready.'
ui_heading 'SYSTEM STATUS'
ui_row 'Device' 'Nokia AOD311NK  /  5.4.281'
ui_state 'Dashboard' active
ui_state 'FullSpeed' active
ui_state 'IPA pump' enabled
ui_row 'USB profile' '9057'
ui_heading 'MOBILE NETWORK'
ui_row 'APN 1' 'example  /  connected  /  INTERNET'
ui_row 'Operator' 'Example Mobile'
ui_row 'Network' NR5GSA
ui_row 'SIM' 'USIM  Valid'
ui_row '5G signal' 'n78  /  RSRP -97 dBm  /  SNR 21 dB'
ui_row 'Mobile internet' 'HTTPS OK via rmnet_data0' "$u_good"
ui_login '192.168.0.1' 'none'
ui_fingerprint 'HTTPS SHA-256     <sample only>'
ui_heading 'ROUTER ACCESS'
ui_row 'Nokia web UI' 'https://192.168.0.1/'
ui_row 'Nokia web password' 'unchanged'
ui_row 'SSH login' 'ssh -p 22 root@192.168.0.1'
ui_row 'SSH startup' 'unchanged'
ui_row 'Root password' 'unchanged'
ui_heading 'END OF PREVIEW' "$u_good"
ui_note 'No connection made. All values above are examples.'
printf '\n'
