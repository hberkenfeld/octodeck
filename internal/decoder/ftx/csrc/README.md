# ft8_lib (vendored)

Source: https://github.com/kgoba/ft8_lib, commit `9fec6ca39886edbf96f4f5e71edc76da5074e871` (2025-08-24).
License: MIT, see `LICENSE`.

Included: `ft8/`, `fft/` (KISS FFT), `common/monitor.*`, `common/common.h`. The files are unchanged.
They are compiled through the `zz_*.c` unity files in the parent directory, which also silence
ft8_lib's debug output and provide `stpcpy` on platforms that lack it.

Test data in `../testdata/test_01.*` comes from the same repository (`test/wav/20m_busy/`).

## OctoDeck changes

- `ft8/message.c`: decoding of the DXpedition message type (i3=0, n3=1: `K1ABC RR73; W9XYZ <FOX> -12`), following WSJT-X `packjt77`; `#include <stdio.h>`.
- `ft8/message.h`: `FTX_MAX_MESSAGE_LENGTH` 48 for these messages.
