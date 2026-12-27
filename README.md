# FastMile One

Dashboard, CLI, automatic APN detection and FullSpeed with IPA for the Nokia FastMile AOD311NK.

**Preview the terminal** with `.\run.cmd preview` on Windows or `sh run.sh preview` on Linux and macOS. It uses sample data and makes no SSH connection. Set `NO_COLOR=1` for plain output.

## Install or update

Open a terminal in this folder. You need root SSH access and a verified host key. Use your router's IP and port.

| Computer | Install or update | Check status |
| --- | --- | --- |
| Windows PowerShell | `.\run.cmd 192.168.0.1 22` | `.\run.cmd status 192.168.0.1 22` |
| Linux or macOS | `sh run.sh 192.168.0.1 22` | `sh run.sh status 192.168.0.1 22` |

Enter your SSH password if prompted. The script handles the transfer. No ZIP required. After [editing the source](START-HERE.md#edit-and-update), run the same command to rebuild and update.

Keep PoE connected. Save any new passwords shown under **Dashboard Login** and **Router Access**. If SSH disconnects during activation, wait for startup and check status. Use Ethernet **VLAN 0 with DHCP** for FullSpeed.

Open the [dashboard](https://192.168.0.1:8080/) or the URL printed by the installer. Updates keep your password. [Forgot your password?](START-HERE.md#missing-dashboard-password)

## Uninstall

**Before removing FullSpeed, verify a second way to reach the router**, such as USB networking. Removal can disconnect Ethernet and restore tagged VLAN 1999.

Connect from your computer and choose which components to remove.

```sh
ssh -p 22 root@192.168.0.1
```

**Disable the dashboard** and remove its startup entry and firewall rule. This keeps its files and password.

```sh
sh /systemrw/esim-portal/remove.sh
```

**Uninstall FullSpeed and IPA** and restore stock LAN and saved tunnel settings. Run this last.

```sh
sh /systemrw/fastmile-one/fullspeed.sh uninstall
```

The CLI, backups, SSH access manager, APN and USB settings remain.

## Clean reinstall of FullSpeed

1. Uninstall FullSpeed only. Reconnect over USB or VLAN 1999.
2. On the router, run `test ! -e /systemrw/offload && echo "Offload removed"` to verify removal.
3. Repeat the install command from your computer. Return Ethernet to VLAN 0 with DHCP once FullSpeed is active.

**If you also disabled the dashboard**, archive its startup backup on the router before step 3.

```sh
cd /systemrw/esim-portal && if [ -f startup.before ]; then
    backup=$(mktemp -d ./previous-startup.XXXXXX) && mv startup.before "$backup/"
fi
```

**For SSH access without offload**, stop after step 2. Keep `/systemrw/aod-access` and its backups. Removing it, rewriting the shared boot hook or resetting the web account can lock you out. Avoid rerunning the fresh-only `aod311nk.sh`.
