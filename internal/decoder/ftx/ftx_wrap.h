// OctoDeck glue around ft8_lib: decode one slot of audio in a single call.
// SPDX-License-Identifier: GPL-3.0-or-later
#ifndef OCTODECK_FTX_WRAP_H
#define OCTODECK_FTX_WRAP_H

#define OD_FTX_MAX_TEXT 36

typedef struct
{
    float snr;      // rough SNR estimate in dB
    float time_sec; // signal start relative to the first sample, in seconds
    float freq_hz;  // audio frequency in Hz
    char text[OD_FTX_MAX_TEXT];
} od_ftx_result_t;

// Decodes one slot. protocol: 0 = FT4, 1 = FT8 (ftx_protocol_t).
// Returns the number of results written to out (at most max_out).
// Not thread-safe: the callsign hash table is shared.
int od_ftx_decode(const float* signal, int num_samples, int sample_rate, int protocol,
                  od_ftx_result_t* out, int max_out);

// Encodes a message text into channel tones (FT8: 79 tones 0..7,
// FT4: 105 tones 0..3). Returns the number of tones, or a negative
// ftx_message_rc_t-derived error code if the text cannot be packed.
int od_ftx_encode(const char* text, int protocol, unsigned char* tones, int max_tones);

#endif
