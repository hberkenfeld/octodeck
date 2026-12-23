<p align="center"><img src="build/appicon.svg" alt="OctoDeck logo" width="128"/></p>

# OctoDeck

**FT8/FT4 for FlexRadio 6000/8000/Aurora – runs with or without SmartSDR: multi-slice decoding, radio control (slices, antennas, power, Tune/ATU, LED meters), Power Genius XL, direct Wavelog logging. No DAX, no virtual audio cables. Windows, Linux & macOS.**

🌐 **Project page:** https://hberkenfeld.github.io/octodeck/ · 📖 **User manual:** [Deutsch](docs/MANUAL.de.md) · [English](docs/MANUAL.en.md)

> ⚠️ **Status:** Beta (0.5) – in use on air at DA2E, expect rough edges. Feedback only as [GitHub issues](https://github.com/hberkenfeld/octodeck/issues).

---


**Code signing policy:** [CODE_SIGNING_POLICY.md](CODE_SIGNING_POLICY.md) (packages not signed yet) · **Privacy:** [PRIVACY.md](PRIVACY.md)

## Why OctoDeck?

Existing digital-mode programs (WSJT-X, JTDX, MSHV, WSJT-Z) are excellent, but on a FlexRadio they usually need DAX, CAT bridges and an extra gateway to reach Wavelog. OctoDeck talks to the radio directly, decodes several slices in parallel and logs straight to Wavelog.

## Features

| Feature | Status |
|---|---|
| FlexRadio connection via SmartSDR TCP API | ✅ connect, slice status |
| Audio via network streams (VITA-49), no DAX driver | ✅ RX |
| Multi-slice decoding (up to 8 slices on a FLEX-6700) | ✅ |
| Standalone: without SmartSDR/Maestro OctoDeck registers as the radio's GUI client, reopens its last slices and decodes them (SmartSDR v3+; first time: 20 m FT8). Goes standalone when SmartSDR is closed | ✅ first version |
| Tuner Genius XL (via the radio): Operate/Standby, Bypass, Autotune, state, LED bars for power and SWR, relay settings; shown only when present | ✅ tested by users with a TGXL |
| Power Genius XL (via the radio): Operate/Standby, state, LED bars for output power and SWR, drive, temperature, current; shown only when present | ✅ tested by users with a PGXL |
| Radio controls for FT8/FT4: TX slice (menu or click on the slice letter), TX power, tune power, Tune (auto-off), ATU, RX/TX antenna, AGC, preamp; LED bar meters (power, SWR, ALC) and PA temperature, TX interlock state; SWR stop | ✅ first version |
| Open and close slices from OctoDeck (`+ Slice`: band + FT8/FT4, DIGU, own panadapter so each slice can use its own RX antenna, decoding starts at once; ✕ closes) | ✅ |
| Special event / club calls: separate operator call, logged as ADIF `OPERATOR` next to `STATION_CALLSIGN` (Wavelog, own log, UDP) | ✅ |
| MSHV-style special messages (FT8): `K1ABC RR73; W9XYZ <ME> -12` ends a QSO and starts the next queued caller in one transmission (default on) | ✅ |
| Profiles: several callsigns or radios, managed in the program (own settings, log and caches per profile; one window per radio; see the manual, chapter 16) | ✅ |
| **SmartLink**: connect over the internet with your SmartLink account (port forwarding or UPnP needed; no hole punching yet), several accounts, certificate pinning – **test builds only** until FlexRadio assigns OctoDeck its own client ID | 🧪 tested with a FLEX-6700 |
| FT8, FT4 decoding | ✅ ft8_lib + own multi-pass signal subtraction: 82 % of WSJT-X decodes on a busy band (ft8_lib alone: 64 %) |
| Transmit (TX audio via DAX TX stream, PTT via API), manual messages; warns when the radio transmits another program's DAX TX stream | ✅ |
| Auto-sequence (answer on double-click, auto-CQ: CQ with automatic replies and back to CQ after each QSO), QSOs logged to Wavelog | ✅ |
| SNR estimate in dB (calibrated against WSJT-X, ±2 dB) | ✅ |
| Free-frequency suggestion (never below 500 Hz) for CQ, band occupancy strip per slice; CQ and answers to CQ / 73 go out on a free frequency automatically (settings) | ✅ |
| DXCC country, continent and zones of CQ callers in the decode list (AD1C country file, updated weekly) | ✅ |
| Worked-before from Wavelog + OctoDeck's own log: badges for new DXCC, new CQ zone, new DXCC / zone in a selectable year (DX Marathon), DXCC new on band / in mode; worked call greyed out | ✅ |
| "Needed" view across all bands (new DXCC / zone / year / band / mode), double-click calls the station on its slice | ✅ |
| Hunting mode (Jagdmodus): calls needed stations automatically when no QSO is running; switched on and off only by hand | ✅ first version |
| **Automatic reconnect** after a lost connection (nightly DSL reconnect, VPN/SmartLink drop): tries for 5 min (adjustable), then resumes decoding, TX, CQ and hunting | ✅ |
| **Network** (Settings → Network): several windows or computers of one station share every QSO at once (worked-before, contest dupes and mults, catch-up after being offline), only one station transmits per band (first come keeps it), hunting skips stations another instance works; LAN multicast (also several windows on one computer) plus partners by address, HMAC-signed, UDP 52088 | ✅ first version |
| **Contest mode** (tab *Contest*): WW Digi DX Contest, ARRL International Digital Contest, RSGB FT4 Series, World Wide Award (hunter/activator, team list from hamaward.cloud, dupes per UTC day; WWA Needed filter in January and the July week) – contest CQ (`CQ WW` / `CQ TEST`), grid exchange (`R FN42`) or reports, dupes per band, live points and multipliers, marks in the decode lists (M / points / DUPE), run with automatic replies (dupes skipped), hunting by contest value, ADIF `CONTEST_ID`/`STX_STRING`/`SRX_STRING`, Cabrillo export | ✅ first version |
| A station that answers after the calls were given up is worked on automatically (within 3 min, if no other QSO runs) | ✅ |
| Directed CQs (`CQ DX` from your own continent, `CQ NA`/`SA`/`OC`/`AS`/… elsewhere) are greyed out and never answered – not by double-click, auto-hunt or the auto-sequence | ✅ |
| Band selection per slice (160 m – 2 m) with the usual FT8/FT4 frequencies (WSJT-X list, IARU R1); FT8 ↔ FT4 moves to the other mode's frequency and restarts decoding | ✅ |
| Caller queue while calling CQ: up to 3 waiting stations, worked one after another without a new CQ; "Answer to": first caller / max. distance / strongest; callers expire after 3 min (setting) or when they work someone else | ✅ |
| Fake split (setting): TX audio always 1500–2000 Hz, RF offset via the slice's XIT (as WSJT-X "Fake It"); FT8 and FT4 | ✅ |
| QSOs also via UDP to other loggers, parallel to Wavelog: N1MM+/DXLog XML (`contactinfo`, e.g. hamConnect, port 12060), plain ADIF, WSJT-X "Logged ADIF" (12) or "QSO Logged" (5) (port 2237) – setup for Log4OM, HRD, DXKeeper, Logger32, Swisslog, MacLoggerDX, RUMlogNG, CQRLOG, KLog, QLog in the manual (chapter 10) | ✅ |
| DXpeditions: NG3K ADXO feed (as Wavelog's DX calendar) merged with `data/dxpeditions.json` (frequencies, SuperFox/F&H); "DXped" badge, Needed filter, DXpedition frequencies in the slice band menu | ✅ first version (Hound/SuperFox decoding: #36) |
| Fox/Hound (WSJT-X FT8 DXpedition Mode) as Hound: DXpedition messages decoded („K1ABC RR73; DA2E <FOX> -08“), Fox detected automatically (badge F/H), call above 1000 Hz, R-report on the Fox's frequency, QSO complete with the Fox's RR73. MSHV multi-stream answers handled in normal mode | ✅ first version |
| Local ADIF backup of all QSOs | ✅ |
| Setup wizard on the first start (language/look, callsign and locator, radio – finds FlexRadios on the network via their discovery broadcasts –, optional Wavelog with test); again via Settings ▾ → Setup wizard | ✅ |
| Update hint: once a day OctoDeck asks GitHub for the latest release and shows “⬆ Update x.y.z” in the status bar (click opens the release page); can be switched off under Settings → Display | ✅ |
| Start screen with logo, version and contact (closes after 4 s, click or Esc); again via Settings ▾ → About OctoDeck | ✅ |
| Light and dark layout: ☀/☾ button in the header, or Settings → Display (dark, light, follow the system) | ✅ |
| **PSK Reporter**: decoded stations are reported every 5 minutes (like WSJT-X; Settings → Logger, default on, optional antenna); menu **PSK Reporter** shows where you are heard (15 min – 24 h, per band count / farthest / best SNR, distance) on a **world map with the current greyline and sun position** next to the table (click a dot or row to highlight the path), queried at most every 5 minutes; **DXpeditions heard by stations in your own DXCC** appear in Needed via the PSK Reporter MQTT live feed (mqtt.pskreporter.info by Tom Fanning M0LTE; Settings → Logger) | ✅ |
| **DXCC map**: all DXCC entities or the 40 CQ zones on a world map (DX Marathon), optional live greyline, active DXpeditions marked red when missing; not worked / worked / confirmed (LoTW or QSL) per band, mode (all, Digi, FT8, FT4, CW, Phone) and year or all time; changes live with each QSO; small entities as dots; offline | ✅ |
| Automatic DT correction (like JTDX/MSHV, Settings → Radio & time, default on): the median DT of the decodes (≥ 8 per slot, dead band ±0.15 s) shifts the time used for RX slots and keying in damped steps, up to ±3 s; shown in the status bar, resettable | ✅ |
| LoTW users marked with **L** (ARRL user activity list, downloaded weekly; last upload within 365 days, adjustable in Settings → Display); filter **LoTW** next to CQ/73 in each slice header | ✅ |
| Alarms (Settings → Alarms): own tones for “station calls me”, active DXpedition, new DXCC, new zone, new this year, new on band/mode, new call; volume; repeat time per station; test button | ✅ |
| Block list (Settings → Block list, or right-click a decode → block): calls or patterns with `*` (`JA1*`, `*/QRP`) are never answered, queued or hunted; blocked decodes are struck through | ✅ |
| Settings in the menu bar with sections: station, radio & time, logger, TX & automation, watchdog & safety, block list, display | ✅ |
| Band strip under each slice header: occupancy of the selected TX period as bars (higher = stronger), red marker = TX frequency, frequency scale (ticks every 250 Hz, labels every 500 Hz). Hover shows the frequency, **a click sets the TX frequency** (also moves a running CQ/QSO from its next transmission; 500–2900 Hz). | ✅ |
| **Hold** (TX bar, like WSJT-X “Hold Tx Freq”): CQ and answers keep the TX frequency, the auto-free settings are not applied; Fox/Hound still moves to the Fox's frequency. Without Hold the TX frequency only changes when CQ is started, a new QSO is started by answering (double-click, Needed list, hunting mode), on Fox/Hound, or with “Free” – never between CQ repeats. | ✅ |
| Menu bar **Operate · Logbook ▾ (Logbook, Import/Export) · Radio status**; Logbook view of all QSOs logged with OctoDeck (filter by call, band, mode, country, date); radio status log in its own view with a counter for new messages; tooltips on all buttons and controls (DE/EN) | ✅ |
| Import/Export: import an ADIF file for worked-before (without Wavelog; duplicates skipped), export OctoDeck's QSOs as ADIF – new since the last export, a date range or all, optionally with the imported QSOs | ✅ |
| Multi-answer (MSHV style): second caller of a CQ on its own stream, 2 streams at −6 dB each, not on the standard frequencies (switch, default off) | ✅ first version |
| Direct Wavelog logging via API | ✅ |
| Clock check (NTP offset, warning) | ✅ |
| Decode list per slice: CQ/73 filter, old decodes dimmed and removed after N minutes | ✅ |
| All decodes written to monthly log files | ✅ |
| UI in German and English | ✅ |
| Windows, macOS (Intel + Apple Silicon), Linux (Ubuntu, Debian, Mint) | ✅ installer / AppImage on the Releases page; macOS dmg with major versions (X.0.0) |

## Roadmap

| Phase | Content |
|---|---|
| MVP | FLEX connection, one slice, FT8 decoding, manual QSO, Wavelog logging |
| 1 | Multi-slice, FT4, auto-sequencing |
| 2 | Multi-answer ✓, filters ✓, worked-before ✓, packages for all platforms ✓ |
| 3 | Contest mode ✓ (WW Digi, ARRL Digi, RSGB FT4, WWA), network of several windows/computers ✓, automatic reconnect ✓ |
| Later | SmartLink release (waiting for FlexRadio), SuperFox, more contests, Icom ([#174](https://github.com/hberkenfeld/octodeck/issues/174)) |

## Tech stack

- **Backend:** Go
- **Desktop shell:** [Wails v3](https://v3.wails.io) (system WebView)
- **Frontend:** TypeScript + Vite (no framework)
- **Decoder:** [ft8_lib](https://github.com/kgoba/ft8_lib) for FT8/FT4
- **CI:** GitHub Actions on Windows and Linux for every change; macOS weekly and by hand

See [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md).

## Credits

- FT8/FT4 decoder: [ft8_lib](https://github.com/kgoba/ft8_lib) by Kārlis Goba (MIT)
- Country file (cty.dat): [AD1C country files](https://www.country-files.com/) by Jim Reisert AD1C. A copy is embedded; OctoDeck downloads the current "big" file once a week into its settings folder (setting `display.ctyAutoUpdate`, default on).
- DAX stream setup follows [nDAX](https://github.com/kc2g-flex-tools/nDAX) by Andrew Rodland, KC2G

## Worked-before

OctoDeck loads the QSOs of your Wavelog station locations via `api/get_contacts_adif` (in full once a day, new QSOs every 10 minutes) and keeps a copy in `wavelog-qsos.json` in the settings folder. QSOs from OctoDeck's own `octodeck.adi` count too. Settings:

- **Wavelog stations for worked-before:** station location IDs, e.g. `1, 3` (empty: the logging station).
- **Year for "new in year":** empty = current year.
- **Only confirmed QSOs:** DXCC and zone marks count only LoTW/QSL-confirmed QSOs.

A read-only Wavelog API key is enough for loading; logging needs a read/write key. The chip "Log: … QSOs" in the top bar shows the state (hover: last sync or error).

## Directed CQs

`CQ DX` is not answered when the caller is on your continent; `CQ EU`, `NA`, `SA`, `AF`, `AS`, `OC`, `AN` only when you are on that continent. Other additions (`CQ POTA`, `CQ TEST`, …) are open. Your continent comes from your callsign via cty.dat; for portable operation set it in the settings. The check is in the backend (`Answer`), so no way of answering bypasses it.

## Fox/Hound and MSHV multi-stream

OctoDeck decodes the DXpedition message type (i3=0, n3=1) that a Fox – and MSHV in multi-stream mode – uses to finish one QSO and call the next in one signal: `K1ABC RR73; DA2E <A33AA> -08`.

- **Fox detection:** a station sending such messages (or listed with Fox/Hound frequencies in `data/dxpeditions.json` for today) counts as Fox for 30 minutes; its lines get an **F/H** badge.
- **Hound QSO** (double-click, Needed view or hunting mode on a Fox): the call goes out on a free frequency **above 1000 Hz**; when the Fox sends the report, OctoDeck answers with the R-report **on the frequency the Fox called on** (as WSJT-X Hound); the Fox's RR73 completes and logs the QSO, no 73 is sent.
- **MSHV multi-stream DX** (not Fox/Hound): compound answers are handled like normal ones on your own frequency, with 73 at the end.
- A Fox call whose hash is not known yet (`<...>`) is accepted as the DX of a running QSO.
- SuperFox is not decoded yet.

## Multi-answer (MSHV-style, 2 streams)

With **Multi (2)** in the TX bar switched on, OctoDeck works the next caller
of your CQ from the queue at the same time as the current QSO: the second
QSO goes out on its own audio stream 60 Hz (FT4: 100 Hz) above the first.
Both streams share the TX power, so each is sent 6 dB weaker; while a CQ
runs with multi-answer the level stays at −6 dB per stream. The second QSO
is logged like any other and ends after its RR73. Like MSHV's multi-stream
it is **not used on the standard FT8/FT4 frequencies** (it takes more
bandwidth) – OctoDeck shows a hint there and works single-stream. Default:
off.

## Hunting mode (Jagdmodus)

The **hunting mode** (button „Jagdmodus“ in the Needed panel) calls a needed station by itself whenever no QSO, CQ or manual transmission is running:

- Candidates: stations calling CQ or just ending a QSO (73/RR73), not worked on this band and mode, with a reason checked in the Needed filters (DXCC/zone, year, band/mode). The hunting mode calls what the Needed view shows.
- After a hunted QSO (logged or not) hunting goes on with the next needed station; the status shows the last result.
- Priority: new DXCC > new zone > new DXCC this year > new zone this year > band > mode; then SNR. All slices compete.
- Directed CQs are never answered when they are not for you (see below).
- TX moves to the station's slice; the reply goes out on a free frequency (as every answer to a CQ or 73, setting `tx.autoFreeAnswer`). A station is not called again for 5 minutes (setting, `hunt.blockMin`).
- **Operator present:** hunting stops after 15 minutes without mouse or keyboard activity in OctoDeck (setting, `hunt.idleMin`). HALT/ESC, the TX watchdog, lost RX audio and disconnecting also stop it.

## Contact

Idea and development: Holger Berkenfeld, DF1QR – support@hamcloud.net

## Third-party data

- `internal/cty/cty.dat`: country file by AD1C (see `internal/cty/README.md`).
- `frontend/src/world-land.json`, `world-borders.json`, `world-cities.json`: land outlines and country borders from world-atlas (ISC), cities from Natural Earth populated places (public domain), built with `scripts/make-map-data.mjs`; see `frontend/src/world-LICENSE.txt`.
- `frontend/src/dxcc-areas.json`: DXCC entity areas from Natural Earth (public domain), assigned to the cty.dat entities with `scripts/make-dxcc-map.py`.
- `frontend/src/cq-zones.json`: CQ zone areas from [hamradio-zones-geojson](https://github.com/HB9HIL/hamradio-zones-geojson) by HB9HIL (MIT), built with `scripts/make-cq-zones.py`.
- PSK Reporter (pskreporter.info) by Philip Gladstone N1DQ; MQTT live feed (mqtt.pskreporter.info) by Tom Fanning M0LTE.

## Troubleshooting: keyed but no power

The radio takes TX audio from one DAX TX stream only and marks it with
`tx=1`. If another program (SmartSDR DAX, WSJT-X, JTDX, …) also has a DAX TX
stream, the radio may key but send that program's (silent) audio. OctoDeck
shows the other streams as a warning when TX is switched on, and stops the
transmission with an error if the radio uses another program's stream. The
TX status also shows the TX antenna of the TX slice.

## Requirements

- FlexRadio FLEX-6000, FLEX-8000 or Aurora (AU-510/520, tested with an AU-510), with or without SmartSDR
- Wavelog instance with an API key (read/write) and a station profile
- Accurate system time (NTP)

## Installation

Download the package for your system from the
[Releases](https://github.com/hberkenfeld/octodeck/releases) page:

| System | File | Notes |
|---|---|---|
| Windows 10/11 (x64) | `OctoDeck-X.Y.Z-windows-amd64-setup.exe` | Installer into `C:\Program Files\hamcloud.net\OctoDeck` (from 0.1.1; an update removes the old folder `Holger Berkenfeld\OctoDeck`). Not code-signed: SmartScreen may warn → "More info" → "Run anyway". Installs the WebView2 runtime if missing. |
| Windows 10/11 (x64), portable | `OctoDeck-X.Y.Z-windows-amd64-portable.zip` | No installer: unpack anywhere and start `octodeck.exe` (needs the WebView2 runtime, part of Windows 10/11). Settings are the same as with the installer. |
| macOS 11+ (Apple Silicon and Intel) | `OctoDeck-X.Y.Z-macos-universal.dmg` | Drag OctoDeck to Applications. Not notarized: first start via right-click → Open (or System Settings → Privacy & Security → "Open anyway"). Built for major versions (X.0.0) only. |
| Linux x86_64 | `OctoDeck-X.Y.Z-linux-x86_64.AppImage` | `chmod +x OctoDeck-*.AppImage && ./OctoDeck-*.AppImage`. Needs GTK 4 / WebKitGTK 6.0 (Ubuntu 24.04+, Mint 22+, Debian 13+); AppImages also need FUSE (`sudo apt install libfuse2t64`). |

**Virus scanner warnings / checking a download.** The files are not code-signed yet; some scanners (e.g. Windows Defender, Norton/Avast "Win32:Malware-gen") then report unsigned new programs on heuristics alone — a false positive. Every release is built by GitHub Actions from this repository. To check a file:
- compare its SHA-256 with `SHA256SUMS.txt` on the release page (Windows: `Get-FileHash <file>`), or
- check the build provenance: `gh attestation verify <file> --repo hberkenfeld/octodeck`.

**Code signing.** The packages are not code-signed yet; the SignPath Foundation did not accept the application for now. Check downloads with the SHA-256 sums and the build provenance in each release. Details: [Code signing policy](CODE_SIGNING_POLICY.md).

Settings, the local ADIF log and the decode logs are kept in the user
config directory (Windows `%AppData%\octodeck`, macOS
`~/Library/Application Support/octodeck`, Linux `~/.config/octodeck`).

Releases are built by `.github/workflows/release.yml` when a tag `vX.Y.Z`
is pushed.

## Development

See [docs/DEVELOPMENT.md](docs/DEVELOPMENT.md). Short version:

```sh
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
go mod tidy
wails3 dev
```

## License

[GPL-3.0-or-later](LICENSE)

## Author

Holger Berkenfeld, DF1QR / DA2E

---

### Kurz auf Deutsch

OctoDeck ist ein plattformübergreifender FT8/FT4-Client für FlexRadio. Er nutzt die SmartSDR-API direkt, dekodiert mehrere Slices gleichzeitig und loggt direkt in Wavelog. DAX und virtuelle Audiokabel braucht er nicht. Die Oberfläche gibt es auf Deutsch und Englisch. Das Projekt befindet sich in einer frühen Entwicklungsphase.
