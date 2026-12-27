# FastMile One · Editable kit

## Preview the terminal

Use `.\run.cmd preview` or `sh run.sh preview` for a local demonstration with sample data. Cyan separates sections, green marks successful checks, amber highlights warnings, red marks errors and magenta highlights new passwords. Narrow terminals use a compact header. Redirected output is plain text. To disable color in a terminal, set `$env:NO_COLOR='1'` in PowerShell or `export NO_COLOR=1` in a Unix shell.

## Run the installer

Copy this whole folder to your computer. Open a terminal here. Pick the row for your system and use the same command for first install and updates.

| Computer | Install or update | Local verification only |
| --- | --- | --- |
| Windows x64, PowerShell | `.\run.cmd 192.168.0.1 22` | `.\run.cmd verify` |
| Linux or macOS, Terminal | `sh run.sh 192.168.0.1 22` | `sh run.sh verify` |

Replace the IP and port with your router's SSH details. Omitting the action installs or updates. Named options also work, for example `sh run.sh --host 192.168.0.1 --port 22`. For a compatibility check only, use `sh run.sh check 192.168.0.1 22` or `.\run.cmd check 192.168.0.1 22`. Use the same IP and port with `status`, `doctor`, `save-login` or `forget-login`. The last two commands are for Windows only.

On Windows, double-clicking **run.cmd** does the same thing and keeps the last screen visible. For automation use the explicit `install` or `update` argument. Each computer uses its own SSH login settings. No ZIP, source upload or internet download is needed for the prebuilt release.

## Before your first connection

Use an AOD311NK with existing authenticated root SSH and a verified host key. The default is `root@192.168.0.1` on TCP 22. Arguments override `AOD_HOST` and `AOD_PORT`. Use one private IPv4 address and a port from 1 through 65535. A new computer needs its own trusted host key. Check the fingerprint with a trusted device record before accepting it in OpenSSH. An unauthenticated Telnet shell is unsupported.

The SSH arguments select the connection. They never reconfigure the Nokia's address or SSH port. The installer detects the private /24 on `bridge0` and uses that address for the dashboard, certificate and LAN access rules. Use the URL printed at completion. If the address differs from an existing dashboard's configured LAN the installer stops before modifying that setup. Windows saved passwords are separate for each IP and port.

- **Password prompt** appears automatically in the terminal if OpenSSH needs a password. Type the current router SSH password at `root@192.168.0.1's password:` and press Enter. Nothing appears while you type. The runner does not save this entry.
- **Unattended login** works with an already configured SSH key or agent on any supported host.
- **Windows password login** can be configured once with `.\run.cmd save-login`. Enter the existing SSH password at the hidden prompt. Windows protects the saved value for your user account in `%LOCALAPPDATA%\FastMile-One`, outside this folder. Use `.\run.cmd forget-login` to remove it. An existing `AOD_SSH_PASSWORD` in the process takes priority. The standalone EXE does not read this saved file.
- **Linux and macOS** use the normal OpenSSH terminal prompt if a key is unavailable. Use a configured SSH key for unattended runs.

Run `check` instead of `install` to check compatibility without applying changes. Keep PoE connected. FullSpeed activation can interrupt Ethernet or restart the router. On a compatible fresh install, setup can change the root password. Save any new passwords shown under **Dashboard Login** and **Router Access** and test a second login before disconnecting. Update the Windows saved login if the root password changed. Existing installations keep their passwords. The dashboard is at [https://192.168.0.1:8080/](https://192.168.0.1:8080/).

## Missing dashboard password

If you see **unchanged (existing account)**, the password you previously set still applies. The router stores a verifier and cannot display the original password. If SSH closed during offload activation, reconnect and run `status` first. To replace a forgotten dashboard password and end existing dashboard sessions, run **one** of these commands in a private terminal.

| Computer | Generate a replacement dashboard password |
| --- | --- |
| Windows | `.\run.cmd password-reset 192.168.0.1 22` |
| Linux or macOS | `sh run.sh password-reset 192.168.0.1 22` |

Use your own SSH IP and port. This prints a new password, restarts the dashboard, and leaves the root SSH and Nokia web passwords alone. No reinstallation is needed.

## Edit and update

1. Edit the files under `src`. Save shell files as UTF-8 with LF line endings. For a first edit, change the last line of `src/banner.txt`.
2. Run the same install command. It checks the source and output hashes, rebuilds when needed, runs tests, and uploads the verified package through SSH. A failed build stops deployment. To try just the build offline, use `.\run.cmd build` or `sh run.sh build`.
3. Inspect the terminal report. Use `status` for current services or `doctor` for diagnostics. If activation disconnects the session, allow the router to finish starting before running `doctor`.

| Change | Edit |
| --- | --- |
| Terminal banner | `src/banner.txt` |
| Install sequence and final report | `src/setup.sh` |
| CLI commands | `src/fastmile` |
| Dashboard layout, theme and buttons | `src/portal/web/index.html`, `style.css`, `app.js` and feature files |
| Dashboard backend, APN detection and CLI logic | `src/portal/*.go`, especially `one.go` |
| Router package wrapper | `src/entry.sh` |
| Windows SSH launcher | `src/launcher/main.go` |
| Build steps | `src/pack.py` |

Rebuilds use Python 3.11+, Go 1.25+, Node.js and a POSIX shell. Windows also needs Git for Windows. Prebuilt runs use Windows PowerShell and OpenSSH, or a Unix shell with OpenSSH and `sha256sum` or `shasum`. Keep the folder intact, including both generated installers. Moving it between operating systems works best when you preserve line endings. Keep secrets and private files out of the source, especially the embedded web directory.

## What gets sent

`dist/fastmile-one.sh` is a self-extracting shell script. A Base64-encoded compressed tar archive inside it contains the compiled ARMv7 dashboard with its web files, setup and startup scripts, CLI, access checks, banner, licenses and FullSpeed v2 with IPA. The shell verifies and unpacks the archive on the router. `dist/FastMile-One.exe` embeds that same script for Windows. Neither needs a separate ZIP.

The checksummed vendor files are reference inputs. The original `aod311nk.sh` supplies two helpers, and the standalone IPA script supplies a consistency check. Neither is executed separately. Updates use your local edits and pinned versions. There is no automatic pull from GitHub. Do not edit `dist` directly. Local checksums detect changes, so keep a trusted copy of the folder.

The host OS can vary. The router must match the model, firmware and layout checks in the [technical guide](src/README.md). The included offload engine cannot change carrier plan limits. Keep an independent backup of your edits. A dashboard rollback does not restore the full firmware.
