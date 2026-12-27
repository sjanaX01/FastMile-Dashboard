# FastMile One 1.2

An offline installer and LAN dashboard for an already accessible Nokia FastMile AOD311NK. The Windows launcher contains the same installer as `fastmile-one.sh`. Use either one.

**Telnet-only routers** need an authenticated management connection before the Windows installer can run. There is no automatic fallback to a passwordless root shell. Keep such devices isolated from other clients and ask your provider for supported firmware or secure provisioning. A new dashboard password does not secure an open Telnet shell.

**On a fresh, compatible install the root password changes automatically.** Use a private terminal, save the new root and dashboard passwords separately and verify a second SSH login before closing the original session. Keep a recovery connection available. For a preview use `sh /tmp/fastmile-one.sh check` or `.\FastMile-One.exe check`.

## Install

**From an existing root SSH shell**, copy the file to the router and run it once. From your PC, the transfer command is `scp -O -P 2222 fastmile-one.sh root@192.168.0.1:/tmp/`. In the router shell run

```sh
sh /tmp/fastmile-one.sh
```

**From Windows x64**, start with `run.cmd` in the parent folder. For a standalone prebuilt launcher, open PowerShell in `dist`. Use Windows OpenSSH with the Nokia’s verified host key already in known_hosts. The default connection is `root@192.168.0.1` on port 2222. Set `AOD_PORT` in the current process if needed. OpenSSH prompts for the existing SSH password when needed. You can also use a working SSH key or supply `AOD_SSH_PASSWORD` in the process environment for an unattended run. The launcher never accepts an unknown or changed host key.

```powershell
.\FastMile-One.exe
```

If your automation already supplies the password, remove it from the session after use. This optional PowerShell wrapper asks for a one-session password up front.

```powershell
$secret = Read-Host 'Existing router SSH password' -AsSecureString
try {
    $env:AOD_SSH_PASSWORD = [Net.NetworkCredential]::new('', $secret).Password
    .\FastMile-One.exe
} finally {
    Remove-Item Env:AOD_SSH_PASSWORD -ErrorAction SilentlyContinue
    $secret.Dispose()
}
```

Run in a terminal to see the results. `check` runs preflight only. `sh fastmile-one.sh verify` checks the internal archive offline. Compare the file against the supplied SHA-256 list before copying. Internal hashes detect damage, not malicious replacement of an entire package.

## Sign in

Look for **Logins and access** near the end of the terminal output. It groups the dashboard URL and login, Nokia web UI URL, current SSH command, startup status and root password result. It also appears before a possible network restart. An unchanged password stays private. A proposed password alone does not confirm a successful change.

Use the dashboard URL in the installer report, normally [the default LAN dashboard](https://192.168.0.1:8443/). Compare the self-signed certificate’s SHA-256 fingerprint with the value printed over trusted SSH. On a new installation, the installer prints a random dashboard password. No username or separate setup screen is needed. Use **Change password** in the account menu. Protect terminal output, especially when running through automation.

Upgrades preserve existing credentials. Nokia web credentials are always left alone. The installer cannot display an old password. If needed, `/systemrw/fastmile password-reset` generates a new dashboard password, prints it in the terminal and restarts the dashboard. Direct USB password recovery is also available. Keep physical access to the unit controlled.

## Root access on first installation

The new setup runs only on a fresh startup layout with no prior toolkit, dashboard, offload or access manager. It requires an existing root SSH session from the router's private /24 LAN. The installer matches the active connection to a native `ssh.service` or `sshd.service` listening only on the router's LAN address. It uses [systemctl enable](https://man7.org/linux/man-pages/man1/systemctl.1.html) on that existing service when needed. It keeps the current port, SSH configuration and firewall policy. Boot enablement is checked immediately. Firmware persistence across reboot needs testing on the target device.

With a terminal, an existing unlocked root password confirmed by `passwd -S`, OpenSSL and [chpasswd](https://man7.org/linux/man-pages/man8/chpasswd.8.html) with SHA512 support, setup generates a unique root password. It prints a proposed value before applying it and reports the result at the end. On a warning, keep your session open and verify access. No plaintext credential file is created. After a successful native setup you can change the root password with `passwd`. The older aod-access manager has its own credential handling and can undo manual changes.

On unsupported fresh configurations, check the access warnings. If boot setup succeeds but password setup is skipped or fails, the service remains enabled. Subsequent runs preserve the installed system. The script does not run the entire original `aod311nk.sh`, provision a second SSH server, repeatedly restore passwords or enable a disabled superadmin account. The new provisioning path was tested using mock services. Run `sh test-admin.sh` from the source directory to repeat those tests.

## What the installer does

1. Identifies the model and kernel, checks LAN, storage, startup files, and verifies the embedded files before installation. LAN must be a private IPv4 /24 on `bridge0`. The installer selects the SSH server address on the bridge or its sole private /24 address. It stops on ambiguous layouts or if an installed dashboard belongs to a different LAN. Use `AOD_HOST` and `AOD_PORT` for a standalone Windows EXE, or pass IP and port to the runners. R4 (5.4.281) was tested on the device with the stock LAN. Other addresses have only been simulated. R1, R3 and R7 require the supported AIC startup layout and are untested here. R7 uses no pump. The bundled engine must also pass its firmware checks.
2. Checks for the supplied `aod311nk.sh` access manager, reports its boot status and preserves existing installations. Eligible first installs configure native SSH as described above. Locked firmware is unsupported.
3. Installs the HTTPS dashboard with local assets, telemetry, APNs, bands, network mode, SIM and eSIM controls, SMS, roaming, USB data, IPA control and reboot. Availability depends on firmware. It keeps the previous dashboard executable in a private rollback directory. The original access and network configuration is preserved on an upgrade.
4. Reads SIM and registered operator information. It preserves a connected Internet APN even if an internet test fails. It never automatically edits combined TR-069/Internet, IMS, credentialed, ambiguous or unrecognized profiles. On an eligible disconnected Internet-only profile it tries a matching carrier preset, reads back the result and attempts to restore the prior APN if no data session comes up. An APN name cannot change subscription entitlements.
5. Keeps existing USB networking. On an idle, compatible 90DB configuration it tries the built-in 9057 RNDIS/ECM profile and saves that choice after verifying the LAN bridge. No ADB activation or modem partition flashing.
6. Reuses matching FullSpeed v2.0 or stages it once. It includes the IPA offload engine, manages both LAN ports and disables the carrier EoGRE tunnel. First activation can interrupt connectivity or trigger a firmware restart. Keep PoE connected. If the session drops, allow startup to finish, then reconnect and run `/systemrw/fastmile doctor`. Offload can reduce CPU overhead. It cannot override an ISP plan or physical link speed.

The final HTTPS check makes small requests through the cellular IPv4 interface to Google and Cloudflare. A failed check can reflect DNS, coverage, carrier policy or a blocked test endpoint. It does not cause an APN change. The test measures reachability, not throughput.

## Commands

Use `/systemrw/fastmile` in a router shell. In Windows use `.\FastMile-One.exe cli` followed by the same arguments. For example, `.\FastMile-One.exe cli apn plan` previews the APN choice. The installer also forwards `sh fastmile-one.sh cli ...`.

| Arguments | Action |
|---|---|
| `help`, `status`, `access` | Commands, LAN addresses and service status |
| `doctor`, `radio`, `internet` | Health, mobile signals or just internet reachability |
| `apn`, `apn plan`, `apn auto` | List profiles, preview or run detection |
| `apn set ID NAME`, `apn reset` | Manual Internet profile edit or restore the previous CLI/auto APN. Manual edits of a combined profile can interrupt remote management. |
| `mode auto`, `mode sa`, `mode nsa`, `mode lte` | Choose radio mode |
| `bands 5GSA n78`, `bands 5GSA all` | Select or restore the R4 preset band list. LTE and 5GNSA are separate. |
| `ipa status`, `ipa on`, `ipa off` | Inspect or switch FullSpeed. Disabling can require VLAN 1999. Use USB as a recovery path. |
| `dashboard status`, `dashboard start`, `dashboard stop`, `dashboard restart` | Control the dashboard service |
| `dashboard rollback` | Restore the previous dashboard binary and launch files, retaining credentials. Older builds may lack CLI features. |
| `password-reset` | Rotate only the dashboard password and end current dashboard sessions |

Run one management operation at a time. Reinstall to refresh the package. A second run skips restarting a healthy identical dashboard and FullSpeed engine. The router holds an initial snapshot under `/systemrw/fastmile-one/original`, the previous dashboard under `previous` and the latest CLI APN backup in `apn-before.json` when applicable. This is not a full firmware backup. For an intentional FullSpeed removal use `sh /systemrw/fastmile-one/fullspeed.sh uninstall` from a separate recovery connection. It reverts carrier tunnel and LAN settings. To disable just the dashboard and its startup entry, use `sh /systemrw/esim-portal/remove.sh`.

## Sources and build

- [sjanax01 / FastMile-Dashboard](https://github.com/sjanaX01/FastMile-Dashboard) maintains this installer, dashboard UI, and automated setup workflow.
- [airtel-nokia-311nk](https://github.com/dc-voltage/airtel-nokia-311nk) supplied the APN and radio operation reference. The CLI uses local Nokia services over SSH. The original host-side login and remote unlock routines are not needed.
- [Nokia-Fastmile-IPA](https://github.com/dexapro-on-lexapro/Nokia-Fastmile-IPA/tree/4a2df8a6f350a225f57664b764b97d2061467b44) supplied the offload engine and module source. The build checks the shared module hashes against its installer.
- [Nokia-FastMile-AOD311NK-FullSpeed](https://github.com/dexdigi-tech/Nokia-FastMile-AOD311NK-FullSpeed) v2.0 supplies the active installer with integrated IPA. Do not stack the two installers.
- The vendor folder contains the original supplied access script for reference. Only the file validation and configuration reading helpers are extracted at build time. Do not run the original on top of this setup.
- See `vendor/LICENSE-DC` and `vendor/LICENSE-GPL2`. The existing dashboard source is in `portal`. Its older manual first-sign-in instructions apply to standalone deployment only. FastMile One initializes the password automatically.

Use `run.cmd build` from the parent folder on Windows x64 with Python 3.11+, Node.js, Git for Windows and Go 1.25+. Tests, ARMv7 cross-compilation, assembly, Windows cross-compilation and checksums run locally. Files go to the sibling `dist` directory. No router credentials, SIM details, or live TLS keys are bundled.
