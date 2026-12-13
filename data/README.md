# data/dxpeditions.json

Shared list of DXpeditions and their frequencies (issue #36, „Weg 2“). OctoDeck will load it from GitHub once a week and show the entries in the slice band menu while they are valid. Changes by pull request.

| Field | Meaning |
|---|---|
| `call`, `name`, `dxcc` | Callsign, entity name, DXCC primary prefix (as in cty.dat) |
| `from`, `to` | Validity, `YYYY-MM-DD` (UTC). Empty = not yet known; entries without dates are not shown. |
| `operator`, `location`, `iota` | Operator(s), QTH, IOTA reference |
| `bands`, `modes` | Announced bands and modes (may be empty) |
| `source` | Link to the announcement or listing |
| `qsl`, `notes` | Free text shown in the tooltip |
| `alsoStandardFT8` | The team also works normal FT8 on the standard frequencies (e.g. when traffic is low) |
| `frequencies[]` (may be empty: dates known, QRGs not; then only spots/standard frequencies) | `band`, `mode` (`FT8`, `FT4`, `CW`, `SSB`), `kHz` (dial frequency), `operation` for FT8/FT4: `normal`, `foxhound`, `superfox` |

Entity names/prefixes are the cty.dat result for the call. For calls like VP8xxx (Falklands, South Georgia, South Orkney, …) check against the announcement.
