# Architecture

OctoDeck is a desktop app built with [Wails v3](https://v3.wails.io): a Go backend and a web frontend in the system WebView. The app is one binary per platform with the frontend embedded.

```
FLEX/Aurora ───── TCP 4992: commands / status ──┐
               ── UDP: audio streams (VITA-49) ──┤
                                                 ▼
                                   ┌────────── Go backend ──────────┐
                                   │ internal/flex     radio API     │
                                   │ internal/rx       DAX → slots   │
                                   │ internal/decoder  FT8/FT4       │
                                   │ internal/qso      sequencer     │
                                   │ internal/wavelog  Wavelog API   │
                                   │ internal/clock    NTP check     │
                                   │ internal/config   settings      │
                                   │ internal/app      UI service    │
                                   └──────────────┬─────────────────┘
                                                  │ Wails bindings + events
                                                  ▼
                                   frontend/ (TypeScript, Vite, DE/EN)
```

## Packages

| Package | Status | Purpose |
|---|---|---|
| `internal/flex` | ✅ basic | SmartSDR TCP command protocol: handshake (`V`/`H`), commands `C<seq>\|…`, responses `R<seq>\|<code>\|…`, status `S…`, messages `M…`. |
| `internal/flex` (VITA/UDP) | ✅ | VITA-49 parser, `client udpport`, DAX audio (24 kHz int16 mono with `send_reduced_bw_dax`, or 48 kHz float stereo). |
| `internal/rx` | ✅ | Decimation to 12 kHz, cutting the stream into slots (sample count + wall clock, re-aligned on drift). |
| `internal/decoder` | ✅ FT8/FT4 | `Decoder` interface, slot timing. `decoder/ftx`: [ft8_lib](https://github.com/kgoba/ft8_lib) (MIT) vendored in `csrc/`, compiled via cgo. MSK144 later. |
| `internal/qso` | ✅ | Auto-sequence (S&P and CQ), caller queue with answer rules, Hound mode (Fox/Hound), multi-answer second QSO (`TakeSecond`). TX timing and the two-stream mix are in `internal/app/tx.go`. |
| `internal/wavelog` | ✅ | ADIF record builder, `POST /index.php/api/qso`, key check via `/api/version`. |
| `internal/cty` | ✅ | AD1C country file (`cty.dat`): parser with overrides (`=`, `()`, `[]`, `{}`, `<>`, `~~`), lookup for portable forms (`KH6/DL1T`, `UA1ABC/9`, `/P`, `/QRP`; `/MM` and `/AM` have no entity). WAE-only entities (`*`, e.g. Sicily) are skipped, so lookups give the ARRL DXCC entity. Embedded copy plus weekly download of `bigcty/cty.dat` into the settings directory; a download replaces the file only after it parses with ≥300 entities. |
| `internal/worked` | ✅ | Worked-before sets (call, call+band, call+band+mode, entity all time / per band / per mode / per year, CQ zone all time / per year) and the check that returns the reasons a station is new. |
| `internal/udplog` | ✅ | Logged QSOs via UDP: N1MM Logger+ `<contactinfo>` XML (freq in 10 Hz, timestamp `YYYY-MM-DD HH:MM:SS`), plain ADIF datagram, WSJT-X message 12 „Logged ADIF“ (magic `0xadbccbda`, schema 2, QByteArray strings). Targets from the setting `udpLog`. |
| `internal/dxped` | ✅ | DXpeditions: NG3K ADXO RSS (title „Entity: dates -- CALL -- QSL“, description lines QSL/Source/info; date ranges like „Dec 28-Jan 8, 2027“) merged with `data/dxpeditions.json` (embedded via package `data`, JSON wins). Feed refreshed every 12 h, list weekly from GitHub (404 while the repo is private → embedded copy). |
| `internal/clock` | ✅ | SNTP query; warns above ±500 ms. |
| `internal/decodelog` | ✅ | Every decode is appended to `decodes/decodes-YYYY-MM.txt` in the settings directory (date, time, slice, dial MHz, mode, score, DT, audio Hz, message). Can be switched off in the settings. |
| `internal/config` | ✅ | JSON settings in the user config dir (file mode 0600; holds the API key). |
| `internal/app` | ✅ basic | Service bound to the UI: settings, connect/disconnect, clock check, Wavelog test, QSO logging. Emits events. |

## Multi-slice decoding

Decoding is switched on per slice in the UI. For each slice OctoDeck (following the sequence used by [nDAX](https://github.com/kc2g-flex-tools/nDAX)):

1. binds to the GUI client that owns the slice (`client bind client_id=…`),
2. uses the slice's DAX channel, or assigns a free one (`slice set <n> dax=<ch>`; reset to 0 on stop),
3. opens a DAX RX stream (`stream create type=dax_rx dax_channel=<ch>`) and routes the VITA-49 packets of that stream ID to the slice's pipeline.

Each pipeline decimates to 12 kHz and cuts the audio into slots. 0.5 s before each slot boundary the slot (14.5 s for FT8, 7.0 s for FT4) is decoded; decodes go to the UI as `decode` events tagged with the slice letter. The C decoder shares a callsign hash table, so decodes run one after another (about 20 ms per busy FT8 slot).

**Decoder quality:** measured with `go test ./internal/decoder/ftx -run BenchFull` and `OCTODECK_BENCH_DIR` pointing to ft8_lib's `test/wav/20m_busy` (38 busy 20 m recordings with WSJT-X reference output):

| Setting | WSJT-X decodes found | Time per slot* |
|---|---|---|
| ft8_lib defaults, 1 pass | 64 % | 20 ms |
| 3 passes with signal subtraction, time oversampling 4, 300 candidates, 50 LDPC iterations (default) | 82 % | ~0.4 s |

\* single core of the build server. Decodes not in the WSJT-X output (~130) were checked by sample: valid calls and special-event calls shown differently by WSJT-X, no garbage.

Signal subtraction (`subtract.go`): each decoded signal is re-synthesised from its tones, aligned in a complex baseband copy (375 Hz) over ±0.12 s and ±2 Hz, its per-symbol amplitude and phase are fitted, smoothed and the signal is subtracted; the remaining audio is decoded again. CI guards the result on 8 recordings (`testdata/bench`, baseline 83 %).

## Transmit

TX is switched on for one decoding slice in DIGU mode ("Enable TX"):

1. `slice set <n> tx=1`
2. `transmit set dax=1` (TX audio from DAX), restored to the previous value when TX is switched off (read from `sub tx all` status)
3. `dax audio set <ch> slice=<n> tx=1`, `stream create type=dax_tx`

4. Before keying, the TX filter is narrowed around the TX frequency (`transmit set filter_low=<f−100> filter_high=<f+150>`, setting "narrow TX filter", default on). The user's previous filter (from the `transmit` status `lo`/`hi`) is restored when TX is switched off. It is also written to `txfilter.json`: if OctoDeck ended without restoring it (crash, lost connection), the filter is put back at the next connect. A leftover narrow filter without a record (up to 250 Hz wide) becomes 100–2900 Hz. Nothing is changed while someone transmits or another OctoDeck is connected to the radio.

A transmission (`Transmit(message, freq, period)`) encodes the text with ft8_lib, synthesises GFSK audio at 24 kHz (port of ft8_lib's `synth_gfsk`), keys the radio with `xmit 1` at slot + 0.2 s and streams the audio as reduced-bandwidth DAX TX packets (128 samples, 16-bit, same layout as nDAX) to UDP 4991, paced in real time with 40 ms lead. The signal starts at slot + 0.5 s. `xmit 0` follows when the audio has played out. The message is repeated in every own period (every second slot) until HALT (button or ESC), a new message, or the TX watchdog (default 6 minutes, settings). A double-click on a decode or the slice's CQ button moves TX to that slice automatically. If the own period has started less than 2 s ago (FT4: 1 s), the transmission starts immediately (late start, as in WSJT-X; the signal then arrives with a positive DT), otherwise in the next own period.

Not yet verified on a real radio: TX latency of the DAX path and the audio level (`txLevel` = 0.5; RF power is set in SmartSDR).

## TX safety

- **Keepalive:** after connecting, OctoDeck sends `keepalive enable` and then `ping` once per second. The radio drops a client after 15 s without a ping, so a hung computer or broken network ends OctoDeck's control of the radio.
- **Receive audio required:** before each keying OctoDeck checks that DAX RX audio of the TX slice arrived within the last 2 s. Otherwise it does not key, stops the auto-sequence and shows "no receive audio".
- **TX watchdog:** repeated transmissions stop after N minutes without a message change (default 6).
- HALT/ESC, closing the app and disconnecting send `xmit 0`.

## Auto-sequence

`internal/qso` is a pure state machine (unit-tested) for standard QSOs as in WSJT-X:

- **Answering** (double-click): `DX ME GRID` → on `ME DX -12`: `DX ME R-08` → on `RR73`/`RRR`: `DX ME 73` (sent once, then stop). `ME DX R-xx` is answered with `RR73`, `ME DX 73` ends the QSO.
- **CQ**: `CQ ME GRID` → the strongest station calling us gets `DX ME -08` → on `R-xx`: `DX ME RR73` (sent once), then back to CQ.
- A message repeated 4 times without the expected answer gives up (S&P stops, CQ resumes calling).
- The QSO is logged once, when RR73/73 is sent or 73 is received, and sent to Wavelog (`qso:logged` event).

The service feeds the TX slice's decodes into the sequencer after each slot and changes the TX message before the next own slot; the TX loop reports each completed transmission.

**SNR:** the decoder estimates SNR in 2500 Hz bandwidth from the tone-bin power against the median waterfall power, calibrated against the WSJT-X reference output of the test recording (mean deviation 0.4 dB, mean absolute deviation 2.1 dB).

## Auto-hunt

`huntOnDecodes` collects candidates per slot from every slice (after the auto-sequence has seen the decodes); 300 ms after the first slice reports, `huntDecide` picks the best one if `qsoBusy()` is false (no sequence beyond idle, no pending or running transmission). It enables TX on the candidate's slice if needed and calls `Answer` with a free frequency of the reply parity. Presence: the UI calls `HuntPresence` on activity at most every 30 s; `huntDecide` switches hunting off after `hunt.idleMin`. `HaltTX`, the watchdog, the RX-alive guard and `Disconnect` call `stopHunt`.

## Band selection

`bands.go` holds the usual dial frequencies (WSJT-X `models/FrequencyList.cpp`, entries for all regions / R1). `TuneBand` sends `slice tune <n> <MHz>` (autopan defaults to on) and `slice set <n> mode=DIGU` if needed; a transmission on that slice is stopped first and the occupancy history is cleared. `SetSliceMode` switches FT8/FT4: if the slice sits within 1 kHz of the old mode's usual frequency it moves to the new one on the same band, and a running decode restarts.

## Fake split

With `tx.fakeSplit` the signal is synthesized at audio = f − XIT with XIT = 500·⌊f/500⌋ − 1500 (WSJT-X rule, audio 1500–2000 Hz) and the TX slice gets `slice set <n> xit_freq=<XIT>` / `xit_on=1` in `startTX`, before the TX loop starts (so also before a late keying). The narrow TX filter follows the audio frequency. The user's XIT is overwritten while OctoDeck transmits and restored on `DisableTX` (or when fake split is switched off). FlexLib limits XIT to ±99999 Hz; our values stay within ±1500.

## Caller queue

In CQ mode `qso.Seq` keeps every station calling us (grid, report or bare call) in `Queue`, also while we work someone else. A queued station that calls CQ or sends to another station is dropped; one not heard for `tx.queueExpiryMin` (default 3) is dropped. After a QSO (RR73 sent / 73 received / give-up) `next()` takes the best caller by `tx.answerRule` (`first`: earliest first call, then SNR; `distance`: great circle from the locators, else the DXCC position from cty.dat; `strongest`) and sends it the report directly; only with an empty queue does CQ resume. At most `tx.queueMax` (≤ 3) stations wait. A station that re-sends its R-report while we are back on CQ gets RR73 again first. The UI can remove a caller or make it the next one (`QueueRemove`, `QueuePromote`).

## Free frequency

`internal/spectrum` computes the band power per 25 Hz bin (200–3000 Hz, Welch FFT) of each decoded slot. Per slice and slot parity the last 4 slots are kept (slots in which we transmitted are skipped). A bin is busy if it is ≥ 3 dB above the noise floor (median) in any of them, or covered by a decoded signal. "Free" picks the centre of the widest free gap of ≥ 100 Hz between 300 and 2800 Hz in the selected TX period. The UI shows the profile as a colour strip per slice (`slice:occupancy` event).

## Logging

Completed QSOs are appended to `octodeck.adi` in the settings directory (always) and sent to Wavelog. A Wavelog answer counts as success only with `status: created` and at least one imported record (Wavelog answers import errors with HTTP 400 `abort` and messages). CQs from stations in `octodeck.adi` on the same band and mode are marked as worked. CQ and 73/RR73 decodes carry the caller's DXCC entity (`country`, `dxcc`, `continent`, `cqZone`, `ituZone`) and `new` (reasons: `dxcc`, `zone`, `dxccYear`, `zoneYear`, `dxccBand`, `dxccMode`, `call`, `callBand`).

**Worked-before data:** Wavelog QSOs (`api/get_contacts_adif`, ADIF, pages of 5000 by QSO ID; full reload daily, incremental every 10 min; cached in `wavelog-qsos.json`) plus `octodeck.adi`. The ADIF `DXCC` code of a Wavelog QSO is mapped to a cty.dat entity by majority vote over the calls logged with that code, so log and decodes use the same entity names; QSOs without a code use a cty.dat lookup of the call. CQ zone: ADIF `CQZ`, else cty.dat.

## Timing

All slot and TX timing is done in the backend from the system clock. The UI only displays. The clock offset is checked at startup and every 10 minutes.

## Events (backend → UI)

| Event | Data |
|---|---|
| `radio:state` | `app.RadioState` |
| `radio:status` | raw status line (debug view) |
| `decode` | `decoder.Decode` |
| `slice:update` | `app.SliceInfo` |
| `tx:state` | `app.TXState` |
| `qso:logged` | `app.QSOLogEntry` |
| `worked:state` | `app.WorkedState` |
| `hunt:state` | `app.HuntState` |

## License note

OctoDeck is GPL-3.0-or-later. This keeps the door open for code derived from WSJT-X (GPL-3.0).

## UI rule: no layout shift

Nothing that appears, disappears or changes its text may move the rest of
the window. Plan the space in: fixed slots (`.slot-off` keeps an element's
place while it is hidden), fixed widths with `…` for status texts (full text
in the tooltip), fixed heights with scrolling for lists, reserved lines for
result messages (`p.reserve`), floating badges, and the bottom status bar for
status chips. Menus, dialogs, tooltips and the start screen are overlays.
