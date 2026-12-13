# OctoDeck

**Cross-platform FT8/FT4/MSK144 client for FlexRadio – native SmartSDR API, multi-slice decoding and direct Wavelog logging. No DAX, no virtual audio cables.**

> ⚠️ **Status:** Early development – not yet usable on air.

---

## Why OctoDeck?

Existing digital-mode programs (WSJT-X, JTDX, MSHV, WSJT-Z) are excellent, but on a FlexRadio they usually need DAX, CAT bridges and an extra gateway to reach Wavelog. OctoDeck talks to the radio directly, decodes several slices in parallel and logs straight to Wavelog.

## Features

| Feature | Status |
|---|---|
| FlexRadio connection via SmartSDR TCP API | ✅ connect, slice status |
| Audio via network streams (VITA-49), no DAX driver | ✅ RX |
| Multi-slice decoding (up to 8 slices on a FLEX-6700) | ✅ |
| FT8, FT4 decoding | ✅ ft8_lib + own multi-pass signal subtraction: 82 % of WSJT-X decodes on a busy band (ft8_lib alone: 64 %) |
| Transmit (TX audio via DAX TX stream, PTT via API), manual messages | ✅ first version |
| Auto-sequence (answer on double-click, CQ with automatic replies), QSOs logged to Wavelog | ✅ first version |
| SNR estimate in dB (calibrated against WSJT-X, ±2 dB) | ✅ |
| Free-frequency suggestion for CQ, band occupancy strip per slice | ✅ |
| Worked-before (band + mode) from OctoDeck's own log; local ADIF backup of all QSOs | ✅ |
| DXCC country, continent and zones of CQ callers in the decode list (AD1C country file, updated weekly) | ✅ |
| Worked-before / new DXCC per year from Wavelog (DX Marathon) | ⏳ planned (#4) |
| "Needed" view across all bands (new DXCC / band / zone), click to call, auto-hunt mode | ⏳ planned (#22) |
| MSK144 | ⏳ planned |
| Auto-sequencing, auto-CQ, multi-answer, filters, worked-before (as in MSHV / WSJT-Z) | ⏳ planned |
| Direct Wavelog logging via API | ✅ backend ready |
| Clock check (NTP offset, warning) | ✅ |
| Decode list per slice: CQ/73 filter, old decodes dimmed and removed after N minutes | ✅ |
| All decodes written to monthly log files | ✅ |
| UI in German and English | ✅ |
| Windows, macOS (Intel + Apple Silicon), Linux (Ubuntu, Debian, Mint) | 🟡 builds via Wails |

## Roadmap

| Phase | Content |
|---|---|
| MVP | FLEX connection, one slice, FT8 decoding, manual QSO, Wavelog logging |
| 1 | Multi-slice, FT4, auto-sequencing |
| 2 | Multi-answer, filters, worked-before, packages for all platforms |
| 3 | MSK144 |
| Later | FT2, further modes |

## Tech stack

- **Backend:** Go
- **Desktop shell:** [Wails v3](https://v3.wails.io) (system WebView)
- **Frontend:** TypeScript + Vite (no framework)
- **Decoder:** [ft8_lib](https://github.com/kgoba/ft8_lib) for FT8/FT4
- **CI:** GitHub Actions on Windows, macOS and Linux

See [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md).

## Credits

- FT8/FT4 decoder: [ft8_lib](https://github.com/kgoba/ft8_lib) by Kārlis Goba (MIT)
- Country file (cty.dat): [AD1C country files](https://www.country-files.com/) by Jim Reisert AD1C. A copy is embedded; OctoDeck downloads the current "big" file once a week into its settings folder (setting `display.ctyAutoUpdate`, default on).
- DAX stream setup follows [nDAX](https://github.com/kc2g-flex-tools/nDAX) by Andrew Rodland, KC2G

## Requirements

- FlexRadio 6000/8000 series with SmartSDR
- Wavelog instance with an API key (read/write) and a station profile
- Accurate system time (NTP)

## Installation

No releases yet. Packages (`.exe`, `.dmg`, `.deb`, AppImage) will follow.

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

OctoDeck ist ein plattformübergreifender FT8/FT4/MSK144-Client für FlexRadio. Er nutzt die SmartSDR-API direkt, dekodiert mehrere Slices gleichzeitig und loggt direkt in Wavelog. DAX und virtuelle Audiokabel braucht er nicht. Die Oberfläche gibt es auf Deutsch und Englisch. Das Projekt befindet sich in einer frühen Entwicklungsphase.
