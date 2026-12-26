# FastMile cellular dashboard

This copy is configured for a Nokia AOD311NK R4 on 192.168.0.1/24. It runs directly on the router and uses the firmware's own eSIM commands. No cloud services or external web assets are needed.

The header and tab icon use the [Nokia wordmark](https://commons.wikimedia.org/wiki/File:Nokia_2023.svg) in white. Both SVG files are served locally.

## Open the portal

1. Visit **https://192.168.0.1:8443/** from your LAN. The certificate is self-signed. Verify its SHA-256 fingerprint against your original setup file before signing in from a new device. Do not continue if it differs.
2. On a new installation, connect directly by USB-C and choose a dashboard password of 6 to 128 characters. This signs you in. Existing installations keep their passwords. Normal sign-in works from your LAN.
3. Select **Change password** in the header to change it using your current password. This signs out every device. Sessions last 30 minutes.
4. If you forget it, connect by USB-C with a data cable. Disconnect Ethernet and Wi-Fi if they take priority. Choose **Forgot password?**, enter a new password and choose **Reset password**. Other sessions end. Anyone with direct USB network access can do this. Keep USB data enabled for recovery. The dashboard checks the client's IP and MAC against the router's bridge port and USB state.

The router stores a salted PBKDF2-SHA256 password hash with 600,000 iterations in /systemrw/esim-portal/password.json. This is separate from the router SSH account. This source archive contains no live credentials, SIM identifiers or private TLS key.

## Overview and Network

Overview reads Nokia’s cellular byte counters every two seconds, including hardware-offloaded traffic. Each rate uses the elapsed time between readings. A counter reset, error or long gap requires a fresh pair. The graphs show up to one minute of traffic across all connected devices. Expand each measurement panel for the median, 90th percentile and peak. These are live usage readings. No external speed test runs. Radio measurements refresh every five seconds.

In **Network**, choose **Mode** for the network mode and band selection, or **APN** for carrier settings. A dot marks an unsaved edit. Review the current and proposed values and select **Apply change** to save that one setting. **Discard** clears the current edit. Other drafts stay in this page while you switch sections or refresh readings. Reloading the browser clears them.

Before changing your settings, export the current network snapshot from **Device**. This JSON file covers network settings, device information, serving cells, LAN address and the input firewall policy. It omits credentials and SIM identifiers. It is a reference for manual recovery, not a firmware image or full system backup. Keep cell identifiers private.

- **Mode** selects Auto, NSA, SA or LTE only. NSA uses an LTE anchor. A configured mode and the currently attached technology are separate readings.
- **APN** lets you select an Internet connection and edit its APN. The five presets cover Airtel AirFiber, Airtel mobile, Jio, Vi and BSNL. Verify your plan with your carrier first. A preset cannot change the subscription or remove an operator lock.
- **Mode → Band selection** lets you choose a single band or a subset for LTE, SA or NSA. For an n78-only SA configuration, select 5G SA under Band selection, leave only n78 selected and apply. Choose 5G SA in Network mode and apply separately. For recovery use Select all on each changed band list and restore Auto. The allowed lists reflect this R4 router's original settings.
- **Review changes** shows the current and proposed values. The backend reads the current setting again before applying, then requests readback. A setting can be accepted even if no tower or plan supports it. Stay connected to the LAN so you can revert changes. The original APN for this unit was `airtelfwamdu.com`.

The dashboard uses Nokia's local service and data model. The reference for the APN and access mode operations is [dc-voltage/airtel-nokia-311nk](https://github.com/dc-voltage/airtel-nokia-311nk/blob/main/apnctl_master.py). No third-party login or unlocking script is run.

## Settings

- **USB-C data** controls the existing USB network connection (RNDIS and ECM). It does not switch port power or change USB device functions. Keep Ethernet connected before starting the 90-second off trial. If the browser loses contact, open the dashboard over Ethernet and choose **Settings → Keep off**. Select **Keep USB-C data off after reboot** before confirming if you want the portal to reapply the setting at startup. Otherwise a reboot restores the firmware default. Without confirmation the server attempts to restore USB data automatically after 90 seconds. A service restart also recovers a pending trial.
- **Data roaming** changes whether the router can use a roaming mobile network. If the router reports roaming, disabling it may disconnect cellular data. Roaming charges depend on the plan.
- **Reboot now** or the switch beside it asks you to type **REBOOT** and confirm. This requests a single restart. You cannot request a reboot from the dashboard during a USB trial.

The dashboard reads live state when opening Settings and verifies settings after each change. If the USB network connection is unavailable, use the Ethernet LAN for administration. The optional persistent USB preference is in `/systemrw/esim-portal/usb-data.off`. The existing boot hook loads the portal, which checks this preference. Firmware startup may briefly initialize USB first.

## SMS inbox

Open **SMS** to view recent conversations. Selecting a sender marks that conversation’s displayed messages as read on the router. Search, previews and refresh leave unread flags unchanged. If a new text arrives while the conversation is open, select **Mark as read** or reopen it. The portal checks the conversation revision and verifies read status after updating it. It cannot send or delete texts. Anyone signed in to the portal can view them. Messages and contacts are excluded from settings exports.

The modem's SIM phonebook supplies contact names for matching sender numbers. Only matching names are returned to the browser. Unknown or ambiguous senders keep their original number. The portal has no access to your phone or Google Contacts. The inbox refreshes every 15 seconds while visible. Switching browser tabs pauses updates and keeps the conversation open. Leaving SMS for another dashboard section clears the message text and remembers the conversation and scroll position in memory until you return. Closing the conversation or reloading the page clears the selection.

The inbox hides the short `*/=` tag followed by six letters, digits, hyphens or underscores at the end of an SMS or as a separate prefix. The stored SMS remains unchanged.

The firmware stores the inbox under the cellular interface without identifying the receiving SIM for each message. Older entries may belong to a previously selected SIM. Delivery depends on carrier support and the modem storing incoming texts.

## Profile operations

With a physical SIM selected, Nokia may report reader connection error 0X2008. The saved EID is labelled separately and cannot authorize a download. Stay connected over Ethernet or USB. Under **SIM → Mobile data**, select **eSIM** and type **SWITCH** to map the embedded chip to the modem. You can leave the physical card inserted. The same procedure with **Physical SIM** restores the physical slot. Either operation can drop mobile service. This changes the current mapping only and leaves the boot preference alone. Active means the modem reports the selected SIM ready, the radio up and an Internet APN connected. The dashboard checks this every five seconds. Switching does not change the APN or radio mode. Verify these in Network for the new operator.

The SIM page shows the active mobile number when reported by the router. Use Refresh for a new modem reading. The preferred slot is a configuration preference. It does not identify which slot is carrying traffic. The ICCID identifies the current SIM and the EID identifies the embedded chip.

The modem may continue to report the previous SIM after a switch. A connected eSIM reader confirms chip access only. Check cellular service separately. If the firmware returns 0x2003, the native profile list failed. The dashboard can still show a verified list when the EID, active eSIM, current ICCID and Nokia profile records agree. Otherwise existing profile operations stay blocked. On 0x2003 alone a download without activation can be requested if the live chip ID matches the saved EID. The chip may refuse the download, and a one-time code could be consumed even if activation is unavailable. Confirm carrier support first.

Open **SIM → Add eSIM**. Paste the full carrier activation string beginning with `LPA:1$`. Type **INSTALL** to confirm. The portal requests installation without activation. The firmware may log the code. A working data connection and carrier support are required. If the result is unclear, check with the carrier before using the code again. Keep the active profile until the replacement works. A profile manager error may prevent re-enabling a disabled profile.

To enable, disable or delete a profile, confirm the last four ICCID digits. Only disabled profiles can be deleted. Deletion may require a new carrier code to restore service.

## Maintenance

The files are in /systemrw/esim-portal. The existing startup script has one marked line calling boot.sh. The portal listens on bridge0 at port 8443. The firewall rule is limited to 192.168.0.0/24. Both the address and the subnet are fixed in this build.

Check the service from a router root shell with `systemctl is-active esim-portal`. Start with `sh /systemrw/esim-portal/boot.sh`. To stop it and remove the portal's startup entry and firewall rule while retaining the files, use `sh /systemrw/esim-portal/remove.sh`. Avoid restoring the whole startup backup over newer changes.

The device certificate is valid for 730 days from setup. After a certificate change, verify the new fingerprint separately over trusted SSH before logging in.

## Source and tests

Go 1.25 or newer is required. Run `go test ./...` on Windows or Linux. The tests simulate Nokia responses without modifying any SIM. The web assets are compiled into the binary.

Build from PowerShell with the following commands.

```powershell
$env:GOOS='linux'
$env:GOARCH='arm'
$env:GOARM='7'
$env:CGO_ENABLED='0'
go build -trimpath -ldflags '-s -w' -o portal .
```
