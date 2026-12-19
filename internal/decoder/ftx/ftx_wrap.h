// OctoDeck glue around ft8_lib: decode one slot of audio in a single call.
// SPDX-License-Identifier: GPL-3.0-or-later
#ifndef OCTODECK_FTX_WRAP_H
#define OCTODECK_FTX_WRAP_H

#define OD_FTX_MAX_TEXT 48

typedef struct
{
    float snr;      // rough SNR estimate in dB
    float time_sec; // signal start relative to the first sample, in seconds
    float freq_hz;  // audio frequency in Hz
    char text[OD_FTX_MAX_TEXT];
    int ap;                   // 0 = normal decode, else the a-priori hypothesis (OD_AP_*)
    int num_tones;            // channel tones of the decoded message (for subtraction)
    unsigned char tones[105]; // FT8: 79, FT4: 105
} od_ftx_result_t;

// Tuning parameters of the decoder; 0 selects the default.
typedef struct
{
    int min_score;      // minimum sync score of a candidate
    int max_candidates; // candidates examined
    int ldpc_iterations;
    int freq_osr;       // frequency oversampling (bins per 6.25 Hz)
    int time_osr;       // time oversampling (steps per symbol)
    // A-priori decoding: candidates that fail are tried again with known
    // bits. Empty strings switch a hypothesis off.
    const char* ap_mycall; // "MYCALL ..." (and "MYCALL DXCALL ..." with ap_dxcall)
    const char* ap_dxcall; // the QSO partner
    int ap_cq;             // "CQ ..." hypothesis
    int ap_max_hard;       // false-decode guard: max. differing received bits (0 = default)
    int ap_max_cand;       // AP tries only the first n failed candidates (0 = default)
} od_ftx_params_t;

#define OD_AP_CQ 1     // CQ ???
#define OD_AP_MY 2     // MYCALL ???
#define OD_AP_MYDX 3   // MYCALL DXCALL ???

// Decodes one slot. protocol: 0 = FT4, 1 = FT8 (ftx_protocol_t).
// Returns the number of results written to out (at most max_out).
// Not thread-safe: the callsign hash table is shared.
int od_ftx_decode(const float* signal, int num_samples, int sample_rate, int protocol,
                  const od_ftx_params_t* params, od_ftx_result_t* out, int max_out);

// Encodes a message text into channel tones (FT8: 79 tones 0..7,
// FT4: 105 tones 0..3). Returns the number of tones, or a negative
// ftx_message_rc_t-derived error code if the text cannot be packed.
int od_ftx_encode(const char* text, int protocol, unsigned char* tones, int max_tones);

#endif
