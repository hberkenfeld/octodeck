# Architecture

OctoDeck is a desktop app built with [Wails v3](https://v3.wails.io): a Go backend and a web frontend in the system WebView. The app is one binary per platform with the frontend embedded.

```
FLEX 6000/8000 ── TCP 4992: commands / status ──┐
               ── UDP: audio streams (VITA-49) ──┤
                                                 ▼
                                   ┌────────── Go backend ──────────┐
                                   │ internal/flex     radio API     │
                                   │ internal/audio    VITA-49 → PCM │  (planned)
                                   │ internal/decoder  FT8/FT4/MSK   │
                                   │ internal/qso      sequencer, TX │  (planned)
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
| `internal/audio` | planned | Receive the audio stream for each slice (VITA-49 over UDP, `client udpport`), resample to 12 kHz mono for the decoders. TX audio back to the radio. |
| `internal/decoder` | interface | `Decoder` interface, slot timing. FT8/FT4 via [ft8_lib](https://github.com/kgoba/ft8_lib) (cgo). MSK144 later. |
| `internal/qso` | planned | Auto-sequencing, auto-CQ, multi-answer, TX scheduling on slot boundaries. |
| `internal/wavelog` | ✅ | ADIF record builder, `POST /index.php/api/qso`, key check via `/api/version`. |
| `internal/clock` | ✅ | SNTP query; warns above ±500 ms. |
| `internal/config` | ✅ | JSON settings in the user config dir (file mode 0600; holds the API key). |
| `internal/app` | ✅ basic | Service bound to the UI: settings, connect/disconnect, clock check, Wavelog test, QSO logging. Emits events. |

## Multi-slice decoding

Each active slice gets its own audio stream and its own decoder goroutine. At every slot boundary the slot's samples are handed to the decoder; decodes go to the UI as `decode` events tagged with the slice letter. A FLEX-6700 has up to 8 slices, a 6600 up to 4.

## Timing

All slot and TX timing is done in the backend from the system clock. The UI only displays. The clock offset is checked at startup and every 10 minutes.

## Events (backend → UI)

| Event | Data |
|---|---|
| `radio:state` | `app.RadioState` |
| `radio:status` | raw status line (debug view) |
| `decode` | `decoder.Decode` |

## License note

OctoDeck is GPL-3.0-or-later. This keeps the door open for MSK144 and other code derived from WSJT-X (GPL-3.0).
