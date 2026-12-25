# OctoDeck – User manual

*[Deutsch](MANUAL.de.md) · English*

OctoDeck is an FT8/FT4 program for FlexRadio transceivers (FLEX-6000, FLEX-8000 and Aurora). It works with the radio directly over the network. You need no DAX driver, no virtual audio cables and no CAT bridge.

- **Decodes up to eight slices at the same time**, with no extra programs. The number of slices depends on the radio (FLEX-6700: eight). Each slice has its own mode: you can mix FT8 and FT4, or run normal FT8 on one slice and Fox/Hound for a DXpedition on another.
- **With or without SmartSDR:** if no SmartSDR or Maestro is running, OctoDeck controls the radio itself. It opens slices and sets antennas, AGC, preamp, power, Tune and ATU. It shows power, SWR and ALC as LED bars, see [chapter 2](#2-first-start-and-setup-wizard) and [chapter 3](#3-the-main-window).
- **Power Genius XL:** if the radio reports a PGXL, OctoDeck shows it with Operate/Standby and its own meters.
- **Contest operation** for WW Digi, ARRL Digi and RSGB FT4: contest CQ, exchange, dupes, multipliers, score, hunting by contest value and Cabrillo export, see [chapter 4](#4-operating-calling-cq-auto-sequence).
- **Logging** goes primarily straight to **Wavelog**. OctoDeck also always writes its own ADIF log and can send each QSO via **UDP** to other loggers (N1MM+, DXLog, WSJT-X format, ADIF), see [chapter 10](#10-logbook-wavelog-and-adif).

![Main window](img/en-main.png)

## Contents

1. [Installation](#1-installation)
2. [First start and setup wizard](#2-first-start-and-setup-wizard)
3. [The main window](#3-the-main-window)
4. [Operating: calling, CQ, auto-sequence](#4-operating-calling-cq-auto-sequence)
5. [TX frequency, Hold and fake split](#5-tx-frequency-hold-and-fake-split)
6. [Needed list and hunting mode](#6-needed-list-and-hunting-mode)
7. [DXpeditions and Fox/Hound](#7-dxpeditions-and-foxhound)
8. [Multi-answer](#8-multi-answer)
9. [Alarms, block list, LoTW](#9-alarms-block-list-lotw)
10. [Logbook, Wavelog and ADIF](#10-logbook-wavelog-and-adif)
11. [PSK Reporter and world map](#11-psk-reporter-and-world-map)
12. [Time and DT correction](#12-time-and-dt-correction)
13. [Settings overview](#13-settings-overview)
14. [Transmit safety](#14-transmit-safety)
15. [Troubleshooting](#15-troubleshooting)
16. [Files and contact](#16-files-and-contact)

---

## 1. Installation

Download the package for your system from the [Releases page](https://github.com/hberkenfeld/octodeck/releases).

| System | File | Note |
|---|---|---|
| Windows 10/11 | `OctoDeck-X.Y.Z-windows-amd64-setup.exe` | The installer puts OctoDeck in `C:\Program Files\hamcloud.net\OctoDeck`. The package is not signed. If SmartScreen warns, click "More info", then "Run anyway". |
| Windows 10/11, no installation | `OctoDeck-X.Y.Z-windows-amd64-portable.zip` | Unpack it and start `octodeck.exe`. |
| macOS 11+ | `OctoDeck-X.Y.Z-macos-universal.dmg` | Drag OctoDeck to Applications. For the first start, right-click OctoDeck and choose "Open". macOS packages are built for major versions only (e.g. 1.0.0); between them, use the last major version. |
| Linux | `OctoDeck-X.Y.Z-linux-x86_64.AppImage` | Run `chmod +x` on the file. It needs GTK 4 / WebKitGTK 6.0 (Ubuntu 24.04+, Mint 22+, Debian 13+) and `libfuse2t64`. |

**Virus scanner warnings:** Because the files are not code-signed yet, some scanners (e.g. Windows Defender, Norton "Win32:Malware-gen") report them as a precaution: a false positive. Every release is built by GitHub directly from the public source code. You can check a file by its SHA-256 (PowerShell: `Get-FileHash <file>`) against `SHA256SUMS.txt` on the release page, or with `gh attestation verify <file> --repo hberkenfeld/octodeck`.

To update, install the new version over the old one. Your settings stay as they are.

When a new version is available, **⬆ Update x.y.z** appears at the bottom right, in the status bar. Click it to open the release page.

## 2. First start and setup wizard

When OctoDeck starts, a start screen shows briefly with the version and the contact address. On the very first start, the **setup wizard** follows:

![Setup wizard](img/en-wizard.png)

1. **Language and look:** choose German or English, and a dark or light layout.
2. **Station:** enter your callsign and locator (4 or 6 characters).
3. **Radio:** click **Find radio**. OctoDeck listens for 3 seconds for FlexRadios that announce themselves on the local network. If it finds a radio, it fills in the address. If the radio is only reachable through a VPN, ZeroTier or routing, enter its IP address yourself.
4. **Wavelog (optional):** enter the URL, the API key and the station ID, then use the test button. Without Wavelog, leave the fields empty.
5. **Done:** switches for privacy: PSK Reporter upload, live feed and update check, with a link to the [privacy policy](../PRIVACY.md). Then save. You can connect to the radio right away.

To run the wizard again, choose **Settings ▾ → Setup wizard**.

**With or without SmartSDR:** when it connects, OctoDeck checks whether SmartSDR, Maestro or another control program is connected to the radio.
- **If one is running**, OctoDeck works with its slices.
- **If none is running**, OctoDeck registers itself as the radio's control program. The status bar then shows "Connected · … · standalone". OctoDeck opens the slices it decoded last time and decodes them at once. The first time, this is one slice on 20 m FT8. This needs SmartSDR v3 or later in the radio.
- **If SmartSDR or Maestro is closed**, OctoDeck reconnects after 3 seconds and goes on standalone.
- **If SmartSDR is started later**, both run side by side, as long as the radio allows two control programs (Multi-Flex).

**Before transmitting for the first time:**

- Set the slices to **DIGU**. OctoDeck also does this when it changes bands.
- Set the TX power, in SmartSDR or in OctoDeck under **Power**.
- Close other programs that use DAX TX, such as SmartSDR DAX, WSJT-X or JTDX (see [Troubleshooting](#15-troubleshooting)).

### Over the internet: SmartLink

> **Test builds only for now** (`…-dev.…`): SmartLink will be enabled in releases once FlexRadio has assigned OctoDeck its own client ID. Release builds do not show the SmartLink settings.

Instead of the local network or a VPN, OctoDeck can reach the radio over **FlexRadio SmartLink**. Settings → Radio:

1. **Connection:** choose "SmartLink (over the internet)".
2. **Log in:** enter the e-mail and password of your SmartLink account and click **Log in**. OctoDeck then keeps only a login token (encrypted on Windows), never the password. Several accounts are possible; each profile remembers its account.
3. **Load radios**, choose the radio, then **Save** and **Connect**.

![SmartLink settings](img/en-smartlink.png)

- The radio needs **port forwarding** or **UPnP** in SmartSDR's SmartLink settings. Radios without either are marked in the list; OctoDeck cannot connect without them yet (hole punching).
- On the first connection OctoDeck remembers the radio's certificate. If it changes later (e.g. after a firmware update), OctoDeck refuses the connection. **Accept new radio certificate** forgets the stored one; the next connection takes the new one.
- The status bar shows "Connected · SmartLink · radio name". Everything else (slices, transmitting, operation without SmartSDR) works as on the local network.
- Logins are shared by all profiles; **Log out** removes the stored token.

### Lost connection and automatic reconnect

If the connection to the radio drops without you disconnecting – e.g. the nightly DSL reconnect, a VPN or SmartLink drop or a radio reboot – OctoDeck reconnects by itself:
- First attempt after 5 seconds, then every 15 seconds, for 5 minutes in all (adjustable under Settings → Radio & time). The status bar shows "Connection lost – attempt n, until hh:mm"; **Cancel** stops the attempts.
- Then OctoDeck resumes what ran before: decoding on the same slices, TX on the same slice, a running **CQ** on the same frequency and period, and **hunting** with the same filters.
- A QSO in progress is not continued.
- If you disconnect yourself, OctoDeck does not reconnect. Switch it off with **Reconnect automatically after a lost connection**.

## 3. The main window

**Menu bar:**

| Item | Content |
|---|---|
| **Operate** | Main view: TX bar, Needed list and slices |
| **Logbook ▾** | *Logbook* (all QSOs logged with OctoDeck) and *Import/Export* (ADIF) |
| **PSK Reporter** | Where you are heard, with a world map |
| **Settings ▾** | Station, Radio & time, Logger, TX & automation, Watchdog & safety, Alarms, Block list, Display, Setup wizard, About OctoDeck |
| **Radio status** | Messages from the radio and from OctoDeck. A number on the tab shows how many messages are new. |

![Settings menu](img/en-menu-settings.png)

At the right of the header are the **UTC clock**, the **☀/☾** button (light/dark) and the **connection state** with connect/disconnect.

The **status bar** at the bottom of the window shows:

- the **clock offset** (from NTP)
- the **DT correction**, if one is active
- the **log count** (QSOs from Wavelog and from your own log)
- at the far right, the **update hint** when a new version exists

Every item has a fixed place. When a message appears or a text changes, the rest of the window does not move.

Most controls show a **help text** when you rest the mouse on them.

### TX bar

| Element | Function |
|---|---|
| **TX freq** | Audio frequency for transmitting (500–2900 Hz). Press Enter to apply it. A running CQ or QSO also moves to the new frequency. |
| **Free** | Finds a free frequency in the TX slice's occupied spectrum. |
| **Hold** | Keeps the TX frequency fixed (see [section 5](#5-tx-frequency-hold-and-fake-split)). |
| **Period** | 1st (even) or 2nd (odd) period. When you answer a station, OctoDeck picks the opposite period automatically. |
| **Level** | TX audio level (default 100 %); acts at once, also while transmitting. Power follows the square of the level: 100 % gives the power set under **Power**, 90 % about 81 %, 70 % about 49 %. So leave the level at 100 % and set the power with **Power**. Overdriving as with a sound card input cannot happen through the API. |
| **TX slice** | The slice the radio transmits on, also for Tune and ATU. Use it to tune on the right band before your first period. If OctoDeck is transmitting on another slice, it moves along when the new slice is decoding; otherwise OctoDeck switches its transmitting off. The TX slice shows "TX" in its head. A quicker way: **click the slice letter** (A, B, …). |
| **Power** | The radio's TX power in % for the current band. This is the same setting as in SmartSDR. |
| **Tune** (number) | Power for Tune in %. |
| **Tune** (button) | Switches a carrier for tuning on and off. A running transmission is stopped first. Tune switches off by itself after the set time, 20 s by default. |
| **ATU** | Click: the built-in ATU tunes. Right-click: bypass the ATU. The state is shown next to it, for example "ATU ok". |
| **PWR · SWR · ALC · PA** | LED bars for forward power (0–100 W), SWR (1.0–3.0; yellow from 1.5, red from 2.0) and ALC (−20 to 0 dB; red just below 0), plus the PA temperature. The radio measures all values. A bright segment holds the peak for 1.5 s. If the SWR stays above the SWR limit (3.0 by default) for more than 1 s while transmitting, OctoDeck stops the transmission and reports it in the radio log. This stop does not apply to Tune, so the ATU can tune. |
| **TX ready / blocked** | State of the radio's TX interlock. "TX blocked" gives the reason, for example a frequency outside the band. |
| **PGXL** (own row) | Appears only when the radio reports a Power Genius XL. **Operate** and **Standby** switch the amplifier; its state is shown next to them (STANDBY, IDLE, TRANSMIT_A, FAULT …). LED bars for output power (0–1500 W) and SWR at the amplifier's output, plus drive power, temperature and current. The SWR limit also applies to the amplifier's output. OctoDeck controls the amplifier through the radio; no separate connection to the PGXL is needed. |
| **TGXL** (own row) | Appears only when the radio reports a Tuner Genius XL. **Operate** and **Standby** switch it, **Bypass** bypasses it. **Autotune** tunes automatically; a second click aborts. The tuner keys the radio itself; a running OctoDeck transmission is stopped first. The state, LED bars for power and SWR and the relay settings C1, L and C2 are shown next to them. OctoDeck controls the tuner through the radio as well. |
| Message field + **Send** | Sends a free message without the auto-sequence, in every one of your periods, until you press HALT. |
| **HALT** (or **Esc**) | Stops any transmission at once and stops the auto-sequence. |
| **Answer to** | Decides who in the queue is worked next: the first caller, the farthest or the strongest. |
| **Multi (2)** | Switches on multi-answer ([section 8](#8-multi-answer)). |
| **Queue** | Shows the waiting callers. Click a caller to remove it. Double-click a caller to move it to the front. |

### Slices

Each slice of the radio has its own panel:

**Opening a slice:** the **+ Slice** button next to the heading opens a menu. Choose FT8 or FT4 at the top and the band below. OctoDeck then opens a new slice in the radio in DIGU on the usual frequency and starts decoding at once. If SmartSDR or Maestro is running, the new slice belongs to that program; if none is running, it belongs to OctoDeck itself. Every new slice gets a panadapter of its own. In the radio the RX antenna belongs to the panadapter, not to the slice, so with its own panadapter each slice can use a different RX antenna. Slices that share a panadapter, such as two opened in SmartSDR, change the antenna together. If the radio has no panadapter left, the slice goes on an existing one. OctoDeck takes the antenna from an existing slice. When closing, OctoDeck also removes the panadapter if no other slice is on it. If all receivers of the radio are in use, OctoDeck reports this in the radio log.

![Slice with band strip and context menu](img/en-slice.png)

**Header:**

- Shows the frequency, the mode and the antenna. Turn the **mouse wheel over the frequency** to tune in 100 Hz steps. **Click the mode and antenna** to open a menu for the RX antenna, TX antenna, AGC and preamp or attenuator.
- Filters: **CQ/73** shows only CQ and 73 messages. **LoTW** shows only LoTW users.
- **Band** tunes the slice to the FT8/FT4 frequency or to a DXpedition frequency. On every band change, also one made in SmartSDR, OctoDeck clears the slice's decode list and band strip.
- **FT8/FT4** switches the mode.
- **Decode/Stop** starts and stops decoding.
- **CQ** calls CQ on this slice.
- **✕** closes the slice in the radio. The first click turns the button red; only a second click within 3 s closes it. A running transmission on the slice is stopped first.

**Band strip:**

- Bars show how busy the selected period is. The higher the bar, the stronger the signal. Gaps are free.
- The red marker is your TX frequency.
- The scale has a tick every 250 Hz and a label every 500 Hz.
- **Click in the strip to set the TX frequency.**

**Decode list:**

- Columns: time, SNR, DT, audio frequency, message, and the country with badges.
- `DXCC`, `Zone`, `Year`, `Band` and `Mode` badges mean "new". `DXped` marks an active DXpedition, `F/H` a Fox/Hound Fox, and `L` a LoTW user.
- Row colours:
  - orange: a station calls you
  - red background: your own transmissions
  - grey and struck through: already worked
  - grey italic: a directed CQ that is not for you
- **AP decoding:** OctoDeck knows your callsign and, while a QSO runs, the callsign of the other station. When the normal decoder misses a signal, it tries again with these callsigns as prior knowledge. Weak replies to you then come through that would otherwise be lost. Such rows show the marker `a2` (to you) or `a3` (to you, from the QSO partner) after the message. A check rejects results with too many bit errors. You can switch AP decoding off in Settings → Display.
- Double-click a row to answer. Right-click a row to answer, block or unblock the station.
- **Sending at once:** if the click falls into your TX period, OctoDeck transmits in that same period. Up to 2 s after the period start, the whole message goes out slightly late. With FT8, up to 3.5 s, OctoDeck sends time-aligned and leaves out the part that is already due; a signal of normal strength still decodes. Only a later click waits for the next period. With FT4 the limit is 1 s.

## 4. Operating: calling, CQ, auto-sequence

**Call a station:** double-click a decode, either a CQ or a 73/RR73. TX moves to that slice automatically. The QSO then runs by itself: locator → report → R-report → RR73/73. OctoDeck logs the finished QSO to Wavelog, to its own ADIF log and, if set up, via UDP.

**Call CQ:** click **CQ** in the slice header. Click it again to stop.

- CQ goes on until you stop it (CQ button, HALT/Esc) or the **TX watchdog** ends it (no answer for the set time, 6 min by default). After every QSO and every failed attempt OctoDeck calls CQ again or takes the next caller from the queue.
- If you answer a station yourself while calling CQ (double-click, same slice), OctoDeck calls CQ again after that QSO.

- **Choose a direction:** right-click **CQ** to open a menu with *CQ (everyone)*, *CQ DX*, *CQ EU*, *CQ NA*, *CQ SA*, *CQ AF*, *CQ AS* and *CQ OC*. The choice applies to all following CQ calls until you change it; the button shows it (e.g. "CQ DX"). If CQ is already running it changes at once, otherwise CQ starts on this slice.
- With a directed CQ only matching callers are queued: with *CQ DX* only stations from other continents, with *CQ NA* only North America, and so on. Stations whose continent is unknown are taken. OctoDeck takes your own continent from your call or from Settings → Station.
- After a restart OctoDeck calls everyone again.

- OctoDeck answers callers automatically. After each QSO it goes back to calling CQ.
- If several stations call, up to three wait in the **queue**. OctoDeck works them one after another without calling CQ in between.
- A caller leaves the queue after 3 minutes without a signal (you can change this in the settings). A caller also leaves when it works someone else.

**Repeats:** if the other station does not answer, OctoDeck repeats its last message a few times, then gives up. If the station answers within 3 minutes after that, the QSO continues automatically, as long as no other QSO is running.

**Directed CQs** are shown in grey and never answered. These are:

- `CQ DX` from your own continent
- `CQ NA`, `CQ SA`, `CQ AS`, `CQ OC` and `CQ AF` when you are on another continent

### Contest operation

Choose a contest in the **Contest** tab. While one is selected, OctoDeck works in contest mode; "Off" returns to normal operation.

![Contest tab](img/en-contest.png)

| Contest | CQ | Exchange | Points | Multipliers |
|---|---|---|---|---|
| WW Digi DX Contest | `CQ WW` | 4-character grid | 1 + 1 per full 3000 km | grid fields (2 characters) per band |
| ARRL International Digital Contest | `CQ TEST` | 4-character grid | 1 + 1 per started 500 km (at least 1) | none |
| RSGB FT4 Series | plain CQ | signal report | 1 per QSO | DXCC entities per band |
| World Wide Award (WWA) | plain CQ | signal report | hunter: 2 per team station; activator: 1 per QSO | none |

- **Grid sequence** (WW Digi, ARRL Digi): `CQ TEST DA2E JO31` → `DA2E K1ABC FN42` → `K1ABC DA2E R JO31` → `DA2E K1ABC RR73` → `K1ABC DA2E 73`. When you call a station: grid → R + grid → RR73. No signal report is sent. The distance counts between the centres of the 4-character grids.
- **RSGB FT4:** normal FT4 sequence with reports and a plain CQ. The rules leave open whether a DXCC entity counts per band or once; OctoDeck counts it per band.
- **Dupes:** each station counts once per band, FT8 or FT4. A trailing `/P` or `/QRP` does not make a new station.
- **Marks in the decode lists:** **M** = new multiplier, number = points for this QSO, **DUPE** = already worked on this band (row dimmed). In contest mode `CQ TEST` or `CQ WW` counts as a call to everyone; outside contest mode it stays grey.
- **Run (calling CQ):** the CQ button calls the contest CQ. Callers are worked automatically as usual, also from the queue. OctoDeck does not answer dupes unless you switch on **Answer dupes when calling CQ**. Directed CQs (CQ DX etc.) and special messages are off in grid contests.
- **Search & pounce (hunting):** in a contest the **Hunt** button calls stations by contest value: new multipliers first, then the most points, then the strongest signal. Dupes and bands outside the contest are skipped. The Needed filters do not matter here.
- **Score:** the tab shows QSOs, points, multipliers and the score in total and per band, and the last 50 contest QSOs. The status bar always shows the score; a click opens the tab. ✕ removes a QSO from the contest log; the station log is not changed.
- **Logging:** each contest QSO goes to Wavelog, the own ADIF log and UDP as usual. OctoDeck also sets `CONTEST_ID` (e.g. `WW-DIGI`) and, in grid contests, `STX_STRING`/`SRX_STRING` with the grids.
- **Cabrillo:** fill in the header on the right (operator, assisted, band, power, location, operators etc.), save, then **Export Cabrillo**. Upload the file (`.log`) to the sponsor. For WW Digi, **Location** is the ARRL/RAC section (USA and Canada), otherwise `DX`.
- **New contest log:** starts an empty log (click twice). The old one is kept as `contest-<id>-<date>.json` in the settings folder.

**World Wide Award (WWA, January and July week):** no log is sent in; OctoDeck only shows your own score, there is no Cabrillo. Your role follows from your station callsign:
- **Hunter:** only QSOs with team stations count, each once per day (UTC) and band. FT8 and FT4 count together (DIGI, 2 points). The decode lists show points or DUPE, hunting calls only team stations missing today on the band.
- **Activator** (your station callsign is in the team list, e.g. DA0WWA): every QSO counts, dupes apply per day and band. Calls use a plain CQ.
- **Reload team list** in the tab reads the list again at once.

Rules and dates are published by the sponsor (link **Rules** in the tab). OctoDeck does not check times, categories or special rules (e.g. 24 hours of operating time for single-op in the ARRL Digi).

## 5. TX frequency, Hold and fake split

The TX frequency changes only in these cases:

1. You click **CQ**. With "Pick a free frequency automatically when calling CQ", OctoDeck looks for a gap once. The frequency then stays the same for the whole CQ run.
2. You start a new QSO by answering. With "Pick a free frequency automatically when answering …", OctoDeck looks for a gap once. It never transmits on the frequency of the station you call.
3. In Fox/Hound mode, OctoDeck moves to the Fox's frequency.
4. You click **Free**, click in the band strip, or change the TX field.

**Hold** switches off the automatic gap search of cases 1 and 2. The TX frequency then stays fixed.

**Fake split** (Settings → TX & automation): the TX audio always stays between 1500 and 2000 Hz. OctoDeck makes up the rest with the slice's XIT. This keeps audio harmonics out of the signal.

**Narrow TX filter:** while transmitting, OctoDeck sets the radio's TX filter tightly around the signal. If OctoDeck ends without restoring it (crash, lost connection), it does so at the next connect. Until then the radio keys in other programs but gives no power.

## 6. Needed list and hunting mode

The **Needed** area collects the stations that are new for you, across all bands. Each checked filter gets its own table, side by side:

- **DXCC/Zone:** entities and CQ zones you have never worked.
- **Year** belongs to the same table: checked, it shows everything still missing this year (all-time new included), for example for the DX Marathon; unchecked, only all-time new entities and zones.
- **DXped:** active DXpeditions.
- **Band/Mode:** new on this band or in this mode.
- **New calls:** calls you have never worked.
- **WWA** (selectable during the WWA only: January from Jan 1, 00:00 UTC, and the July week June 28 – July 4, UTC): World Wide Award team stations you have not worked today (UTC) on this band. FT8 and FT4 count as one mode (DIGI). A team station shows up again every day, even if you worked it on the band before. OctoDeck reads the team list at every start (and every 6 hours) from [hamaward.cloud/wwa/teams](https://hamaward.cloud/wwa/teams) and keeps a copy for starts without internet. OctoDeck knows "worked today" from its own log, imported logs and the network, not from other loggers.

The tables follow the window width. If there is not enough room for all of them, the remaining filters share the last table (e.g. "Band/Mode + New calls"). A station can appear in several tables if it falls under several filters. The number in the heading counts the entries.

Double-click a station to call it on its slice.

**DXpeditions from PSK Reporter:** DXpeditions that you do not decode (yet) also appear in the list as soon as stations in **your DXCC entity** report them to PSK Reporter. For example, you see that A33AA is coming through on 15m in DL although no slice is on 15m.
- Such rows are *italic* and show "PSK 3×" instead of the slice: the number of receivers in your DXCC in the last 20 minutes. dB is the best SNR of these receivers. The tooltip lists their calls.
- Only DXpeditions that are active today according to the DXpedition list are watched, and only if the chosen filters say they are needed.
- **Right-click or double-click** a PSK row to open a menu with your slices, e.g. "Slice B (20m) → 15m". The chosen slice is tuned to the spotted frequency and decodes there: within the usual FT8/FT4 range to the standard frequency; if the station works elsewhere, to a round frequency below it, as DXpeditions announce it. A full 5 kHz step 200–1500 Hz below the signal comes first, e.g. 14.0913 MHz → 14.090; otherwise OctoDeck takes the full kHz below, e.g. 21.0936 → 21.093. If the DXpedition is in the DXpedition list with a frequency, that frequency always wins. For PSK rows the Freq column therefore shows the spotted frequency in MHz. It does not call yet: as soon as OctoDeck decodes the station itself, the normal row replaces the PSK row, and a double-click calls it.
- The data comes live from the PSK Reporter MQTT feed (mqtt.pskreporter.info, TLS port 1884). You can switch it off under Settings → Logger.

OctoDeck knows what you have worked from Wavelog and from its own log. Without Wavelog, you can import an ADIF file instead. If it has the `DXCC` field, a QSO counts for that DXCC entity even when the call itself does not show it, for example with special calls. You can count only confirmed QSOs (LoTW/QSL); see the Logger settings.

**Hunting mode** calls needed stations automatically while no QSO is running:

- You switch it on and off by hand only. It keeps running: after QSOs, after failed attempts and when it moves TX to another slice for the next target.
- After OctoDeck has called a station, it does not call that station again for 5 minutes. You can change this time in the settings.
- Only **HALT** (Esc), switching TX off or the hunting-mode button end it.
- **Without Wavelog and without an imported log**, OctoDeck knows only its own QSOs, none on a new install, so almost every station counts as new. The log display in the status bar turns yellow, and switching the hunting mode on writes a note in the radio log. The hunting status then shows "own log only". Fix: import an ADIF under Logbook ▾ → Import/Export, or set up Wavelog.
- **All CQ to me** (check box next to the button): the hunting mode also calls every station that calls CQ and is not yet worked on this band and mode. Needed stations still come first.
- Only CQs that include you are called: plain CQ, CQ with your continent (e.g. CQ EU) and CQ DX from another continent. The hunting mode never calls CQs directed at others, such as CQ NA from Europe, CQ WI, CQ POTA or CQ TEST.

**How the hunting mode chooses:** it decides once per period, 300 ms after the first slice has delivered its decodes, so the stations of all slices compete. It calls only while no QSO is running.

A station is a candidate if all of these hold:
- It calls CQ and the CQ includes you. For the needed reasons, a station that has just ended a QSO with 73 or RR73 also counts; for "All CQ to me" only CQ calls count.
- It is not yet worked on this band and mode.
- It is not on the block list.
- It was not already called within the block time.
- It is not your own running QSO.

Among these stations this order applies:
1. **By reason:** new DXCC, new CQ zone, DXCC new this year, zone new this year, DXCC new on the band, DXCC new in the mode, and "All CQ to me" last.
2. **With the same reason**, by the setting under Settings → TX & automation → "Hunting: with the same reason, first":
   - **strongest signal** (default): the highest report (SNR).
   - **farthest station:** the station farthest away. OctoDeck works out the distance from the grid in the CQ, or from the centre of the country if there is no grid. A station with no known distance comes last, and then the signal decides.

OctoDeck calls the first station in this order and moves TX to its slice if needed.

## 7. DXpeditions and Fox/Hound

OctoDeck knows active DXpeditions from two sources: the NG3K calendar and the file `data/dxpeditions.json`. The file holds their frequencies and modes (F/H, SuperFox).

- DXpedition calls get the **DXped** badge.
- The slice's band menu lists the DXpedition frequencies.

**Fox/Hound as a Hound:** OctoDeck recognises the Fox automatically by its compound messages and marks it with **F/H**. The QSO then runs like this:

1. OctoDeck calls the Fox above 1000 Hz.
2. When the Fox sends your report, OctoDeck sends the R-report on the Fox's frequency.
3. When the Fox sends RR73, the QSO is complete and OctoDeck logs it. It sends no 73.

**Compound messages** such as `K1ABC RR73; DA2E <A33AA> -08` are also handled in normal operation.

SuperFox decoding is not included yet.

## 8. Multi-answer

With **Multi (2)** switched on, OctoDeck works the next caller from the queue **at the same time** while you call CQ:

- The second QSO runs on its own signal, 60 Hz above the first one (100 Hz in FT4).
- Both signals share the TX power, so each one is 6 dB weaker.
- Multi-answer does not work on the standard frequencies, for example 14.074 MHz.
- It is off by default.

**Special messages (FT8):** Independently of that, while you call CQ OctoDeck ends a QSO and starts the next caller in **one** transmission, as MSHV does:

```
K1ABC RR73; W9XYZ <DA2E> -14
```

- K1ABC gets the RR73 and the QSO is logged. W9XYZ, next in the queue, gets the report in the same transmission. This saves one transmission per QSO, at full power.
- It is used only when someone is already waiting when the R-report arrives and both calls are standard callsigns (no `/P`, no `DL/…`). Otherwise everything works as usual: first RR73, then the next caller.
- The report goes out in 2 dB steps (−30 to +30), your call only as the short form `<…>`; the caller knows it because they called you.
- If the new caller does not answer, the report follows as a normal message. If K1ABC sends the R-report again, OctoDeck repeats the special message.
- FT8 only. Switch it on or off under **Settings → TX & automation** (default: on).

## 9. Alarms, block list, LoTW

**Alarms** (Settings → Alarms): each event has its own tones.

- Events: station calls me, DXpedition, new DXCC, new zone, new this year, new on band/mode, new call.
- You can set the volume and a repeat time per station.
- **Test sounds** plays the tones.

**Block list** (Settings → Block list, or right-click a decode → *block*):

- OctoDeck never answers, queues or hunts the stations on this list.
- An entry is a call, or a pattern with `*`, such as `JA1*` or `*/QRP`.

**LoTW:**

- Stations that uploaded to LoTW in the last 365 days get an **L**. You can change the number of days under Display.
- OctoDeck downloads the ARRL user list once a week.
- The **LoTW** filter in the slice header shows only these stations.

## 10. Logbook, Wavelog and ADIF

OctoDeck saves every finished QSO in up to three places:

1. **Wavelog**, through its API, if you have set it up.
2. OctoDeck's own ADIF log `octodeck.adi`. This always happens.
3. Other loggers via **UDP**, if you set this up under Settings → Logger. Enter one target per line, as `host:port format`:
   - `n1mm` for N1MM+, DXLog or hamConnect (port 12060)
   - `wsjtx` for the WSJT-X message "Logged ADIF" (12, port 2237)
   - `wsjtx5` for the WSJT-X message "QSO Logged" (5, port 2237)
   - `adif` for plain ADIF

**Connecting other loggers:** which format and port fit (as of December 2026, from the loggers' documentation, not all tested):

| Logger | System | Enter in OctoDeck | Set in the logger |
|---|---|---|---|
| Log4OM 2 | Windows | `127.0.0.1:2236 adif` | Settings → Software Integration → Connections → UDP inbound, type **ADIF_MESSAGE**, port 2236 |
| HRD Logbook | Windows | `127.0.0.1:2333 adif` or `127.0.0.1:12060 n1mm` | Tools → Configure → QSO Forwarding → **UDP Receive**, same port |
| DXKeeper (DXLab) | Windows | `127.0.0.1:12060 n1mm` | "N1MM to DXKeeper Gateway" from dxlabsuite.com |
| Logger32 | Windows | `127.0.0.1:2237 wsjtx5` (else `wsjtx`) | UDP BandMap → "Allow automatic QSO logging" |
| Swisslog | Windows | `127.0.0.1:2237 wsjtx5` (else `wsjtx`) | Options → Digital Modes-Interface → WSJT-X / JTDX, UDP port |
| N1MM Logger+ | Windows | – | no input for QSOs of other programs; import an ADIF from OctoDeck |
| MacLoggerDX | macOS | `<Mac IP>:2237 wsjtx5` | switch on the WSJT-X link in Station prefs (for `wsjtx` also tick "WSJT-X Log ADIF") |
| RUMlogNG | macOS | `<Mac IP>:12060 n1mm` | switch on N1MM UDP receive |
| CQRLOG | Linux | `127.0.0.1:2237 wsjtx` or `adif` | New QSO → File → "Remote mode for ADIF" (Ctrl+K) |
| KLog | Linux/Win/Mac | `127.0.0.1:2237 wsjtx5` (else `wsjtx`) | Settings → UDP, port 2237 |
| QLog | Linux/Win/Mac | `127.0.0.1:2237 wsjtx` (else `wsjtx5`) | Settings → Network → WSJT-X port |

If the logger runs on another computer, enter its IP address instead of `127.0.0.1`. Several targets work at once (one line each). If you also use Wavelog and the logger uploads to Wavelog, LoTW etc. itself, you get duplicates there: switch off one of the two.

**Reading QSOs from these loggers:** these interfaces work one way only: the logger takes QSOs but gives none back. For worked-before, export an ADIF there and import it under Logbook ▾ → Import/export (duplicate QSOs are skipped), or use Wavelog.

**Special event and club calls – operator:** When you operate a special event call (e.g. for the World Wide Award) or a club call, enter under **Settings → Station**

- the call sent on the air under **Callsign** (e.g. `DL26WWA`), and
- your own call under **Operator callsign** (e.g. `DF1QR`).

Every QSO then gets `STATION_CALLSIGN` = the call sent on the air and `OPERATOR` = your call in the ADIF: in Wavelog, in the own log and via UDP (as the operator for N1MM+). This way each QSO can be assigned to its operator later. The top right of the menu bar then shows "DL26WWA OP DF1QR", with the profile below it.

- In Wavelog, best create a **separate station location** for the special call and enter its ID under Settings → Logger.
- When you operate under your own call, leave the operator field empty.

**Logbook ▾ → Logbook** shows all QSOs logged with OctoDeck. The filter field searches by call, band, mode, country or date.

![Logbook](img/en-logbook.png)

**Logbook ▾ → Import/Export:**

- **Import ADIF:** the QSOs from another logger then count as worked. Duplicates are skipped.
- **Export ADIF:** choose one of three options:
  - *new QSOs since the last export*
  - a *date range* (UTC dates)
  - *all* QSOs, optionally including the imported ones

![Import/Export](img/en-impexp.png)

### Network (several windows or computers)

If one station runs several OctoDeck windows (e.g. two radios on one computer) or several computers, the **network** connects them (Settings → Network):

- **QSOs everywhere at once:** every logged QSO is known as worked in all other windows at once. When you move to another band, the station is already struck through there, and the Needed list and hunting mode skip it. Only QSOs under the same station callsign count.
- **Contest:** if the windows run the same contest, the QSO also goes into the contest log of the others. Dupes, multipliers and score agree everywhere.
- **No double logging:** only the window that made the QSO logs it to Wavelog, its own ADIF and UDP.
- **One station per band:** a window holds the band of its TX slice as soon as TX is switched on there. If another window has held the band longer, this one does not transmit: the TX status shows "20m in use: DA2E (computer / profile) – no TX here". A running CQ ends before the next transmission. As soon as the other window leaves the band or switches TX off, the band is free.
- **No double calls:** hunting does not call a station another window is working, nor one on a band another window holds.
- **Catch-up:** if a window was off or a message got lost, it gets the missing QSOs at the next contact (up to 90 days back). Older QSOs come from Wavelog as before.

![Network settings](img/en-peers.png)

**Setup:** in every window switch on **Enable network** and enter the same **network name** (e.g. the callsign) and **key**. In the LAN all members find each other, also several windows on one computer. Computers behind a VPN or in another network go under **Partners by address**, on both sides. OctoDeck uses UDP port 52088; the firewall must allow it in the private network (Windows asks at the first start). The status bar shows "Network: n" with the number of other members; a click opens the settings with the list.

## 11. PSK Reporter and world map

OctoDeck reports every station it hears to [PSK Reporter](https://pskreporter.info) every 5 minutes. You can switch this off under Settings → Logger. There you can also enter your antenna.

The **PSK Reporter** menu item shows **where you are heard**:

- **Period:** from 2 minutes to 24 hours. Up to 15 minutes the reports come **live** from the PSK Reporter MQTT feed: new receivers appear within seconds, without a query. For longer periods OctoDeck asks PSK Reporter (at most every 5 minutes) and adds the live reports. The live feed only knows what was reported since OctoDeck started. You can switch it off under Settings → Logger.
- **Band:** "All bands" by default. If you choose a band, the map and the table show only its reports. Clicking a band in the summary below selects it too; a second click goes back to all bands. No new query is needed.
- **Per band:** the number of receivers, the farthest receiver and the best SNR.
- **World map:**
  - receivers as dots, coloured by SNR (green is strong, red is weak)
  - your station as a red triangle
  - great-circle paths to the receivers
  - the current **sun position**, day and night, and the **greyline** as a golden edge
  - country borders (dashed) and, from zoom level 2, cities. The further you zoom in, the more cities appear; capitals are shown as squares.
- **Using the map:**
  - Click a dot or a table row to highlight its path.
  - **Zoom** with the mouse wheel (around the mouse pointer), by double-clicking or with **+**/**−** at the top right of the map. **⤢** shows the whole world again.
  - **Move** the map by dragging it with the mouse.
  - The map works without an internet connection; all map data is built into the program.

PSK Reporter asks programs to query at most once every 5 minutes. Between queries, OctoDeck shows the last answer.

![PSK Reporter](img/en-psk.png)

### DXCC map

The **DXCC** menu shows a world map of all DXCC entities or, switched under **Map**, of the 40 **CQ zones** (e.g. for the DX Marathon, where entities and zones count per calendar year: choose the year, band "All"):
- **Original colour:** not worked yet.
- **Light green:** worked, not confirmed.
- **Strong green:** confirmed (LoTW or paper QSL).
- **Filters:** band (or all bands), mode (all, Digi, FT8, FT4, CW, Phone; Digi covers FT8, FT4 and other data modes) and year (or all time). Next to them, the number of worked and confirmed entities.
- **Tooltip:** prefix, name and the bands on which the entity is worked and confirmed (for the chosen mode and year).
- **Based on** your OctoDeck log, imported logs and Wavelog. Each new QSO and each Wavelog sync changes the map at once.
- **Entities that are not countries of their own** (Alaska, Hawaii, Canary Islands, Corsica, Sardinia, the parts of the United Kingdom, European and Asiatic Russia etc.) have areas of their own. Small islands and entities are drawn as a dot at their position.
- **CQ zones:** translucent over land and sea, with borders and zone numbers. A QSO's zone comes from the log (CQZ) or from the country file.
- **Greyline:** shows day and night, the greyline and the sun position live (redrawn every minute).
- **DXpeditions:** today's DXpeditions (from the DXpedition list) are marked red where their entity or zone is missing for the chosen filters: red area = not worked yet, red outline = worked but not confirmed. The tooltip gives the call and end date.
- The choice of map, greyline and DXpeditions is kept.
- Zoom and move as on the PSK Reporter map. The map works without internet.

![DXCC map](img/en-dxcc.png)

## 12. Time and DT correction

FT8 needs an accurate clock, within about ±1 s. To check the PC clock against an NTP server, go to Settings → Radio & time and click *Check clock*. The status bar then shows the offset.

**Automatic DT correction** is on by default:

- For each period, OctoDeck takes the median DT of the decodes.
- If this median is more than ±0.15 s, OctoDeck adjusts the time it uses for receiving and transmitting. It does this in steps, up to ±3 s in total.
- The **DT corr.** chip in the status bar shows the current correction.
- To reset the correction, go to Radio & time.

## 13. Settings overview

![Settings](img/en-settings.png)

| Section | Content |
|---|---|
| Station | Language, callsign (sent on the air), operator callsign (optional), locator, continent (taken from the callsign automatically) |
| Radio & time | FlexRadio address, automatic reconnect (minutes), NTP server, clock check, DT correction |
| Logger | Wavelog (URL, API key, station ID, test), UDP targets, Wavelog stations and year for worked-before, confirmed QSOs only, PSK Reporter |
| TX & automation | Narrow TX filter, free frequency for CQ and for answers, fake split, queue expiry, hunting-mode block time, hunting choice with the same reason (signal or distance) |
| Watchdog & safety | TX watchdog (minutes without a change of the message), SWR limit (3.0 by default; 0 = off), Tune switch-off (20 s by default; 0 = never) |
| Alarms | See [section 9](#9-alarms-block-list-lotw) |
| Block list | One entry per line |
| Network | Network name, key, UDP port, multicast, partners by address, list of members (see [chapter 10](#10-logbook-wavelog-and-adif)) |
| Display | Decode age, decode log files, AP decoding, WAV recording, LoTW period, update check, appearance |

## 14. Transmit safety

- **HALT** or **Esc** stops any transmission immediately.
- OctoDeck does not key while no receive audio arrives from the TX slice. This happens, for example, when RF in the LAN disturbs the network.
- **TX watchdog:** if the message has not changed for a set time (6 minutes by default), OctoDeck stops transmitting.
- **SWR limit:** if the SWR stays above the limit (3.0 by default) for more than 1 s while transmitting, OctoDeck stops the transmission. This does not apply to Tune.
- **Tune switch-off:** Tune switches off by itself after the set time, 20 s by default.
- If the radio transmits another program's DAX TX stream, OctoDeck stops with a clear message instead of transmitting nothing.

## 15. Troubleshooting

| Problem | What to do |
|---|---|
| Radio not found | Make sure the PC and the radio are on the same network. Over a VPN or ZeroTier, enter the IP address by hand. |
| Keyed, but no power | Close any other program that uses DAX TX (SmartSDR DAX, WSJT-X, JTDX). Check the TX antenna of the slice ("Slice A · ANT1" in the TX bar). Check that the level is high enough. Look at **Radio status**. |
| Few decodes, DT far from 0 | Check the clock (NTP). Make sure DT correction is on. |
| A station is not answered | It may be a directed CQ (shown in grey). The call may be on the block list. TX may be enabled on another slice. |
| No alarm sounds (Linux) | Sound goes through GStreamer. Install `sudo apt install gstreamer1.0-plugins-base gstreamer1.0-plugins-good gstreamer1.0-pulseaudio`, restart OctoDeck and press **Settings → Alarms → Test**. |
| No spots on PSK Reporter | Check Settings → Logger → PSK Reporter. Look for errors in Radio status. The first report goes out about 1 minute after the start, then every 5 minutes. |

## 16. Files and contact

Settings, logs and cache files are stored here:

- Windows: `%AppData%\octodeck`
- macOS: `~/Library/Application Support/octodeck`
- Linux: `~/.config/octodeck`

Important files:

- `config.json`: the settings
- `octodeck.adi`: OctoDeck's own log
- `imported.adi`: the imported ADIF
- monthly decode logs, the country file, the LoTW list and the DXpedition data
- `wav/` with the slot recordings when **Save slots as WAV files** is on (Settings → Display). Each file holds one slot of one slice (12 kHz, 16 bit, mono), e.g. `wav/2026-12-15/B-20m-FT8-183015.wav`. They are for comparing the decoder with other programs on the same audio. Expect about 85 MB per slice and hour; when the set maximum is reached, OctoDeck deletes the oldest files.

**Profiles: several callsigns, several radios**

A **profile** has its own settings (callsign, locator, radio, Wavelog station), its own log, its own decode logs and its own WAV recordings. This keeps, for example, your own callsign apart from a club or contest callsign. One window works with exactly one FLEX. For two radios on one computer, open two profiles in their own windows.

You manage the profiles in **Settings ▾ → Profiles** or by clicking the callsign at the top right of the menu bar. It always shows the call sent on the air, the operator (when set and different) and the active profile:

![Callsign and profile in the menu bar](img/en-station-id.png)


![Profiles](img/en-profiles.png)

- **New profile:** type a name and click **New profile**. The new profile takes over the current settings; its log starts empty. Usually you then only change the callsign, locator and Wavelog station.
- **Switch:** OctoDeck restarts with the chosen profile; this window closes.
- **New window:** also opens the profile in a window of its own, e.g. for the second radio.
- **Rename** and **Delete** (click twice; the log is deleted too) work only for profiles that are not open. The default profile can also be renamed in its own window (only the displayed name; its folder stays), but not deleted.
- A profile runs in one window only. If you start it a second time, that window cannot change anything or connect to the radio; it only offers switching to another profile.
- A profile name may contain letters, digits, `-` and `_` (up to 32 characters). The window is then called "OctoDeck – name". The tooltip of the callsign at the top right gives the folder.
- A profile can also be started directly, e.g. from a shortcut of its own: `octodeck --profile name` (Windows: in the shortcut's **Target** field, add ` --profile name` after the program path).
- Profile folders: `%AppData%\octodeck\profiles\<name>` (macOS: `~/Library/Application Support/octodeck/profiles/<name>`, Linux: `~/.config/octodeck/profiles/<name>`). The default profile is directly in `%AppData%\octodeck`.

**Idea and development:** Holger Berkenfeld, DF1QR – support@hamcloud.net

**Bugs and wishes:** [GitHub Issues](https://github.com/hberkenfeld/octodeck/issues)

OctoDeck is free software under the GPL-3.0-or-later.
