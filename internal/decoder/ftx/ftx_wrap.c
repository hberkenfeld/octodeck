// OctoDeck glue around ft8_lib, based on ft8_lib's demo/decode_ft8.c
// (MIT license, Copyright (c) 2018 Kārlis Goba).
// SPDX-License-Identifier: GPL-3.0-or-later
#include "ftx_wrap.h"

#include <stdio.h>

#include <string.h>
#include <stdint.h>
#include <stdbool.h>
#include <math.h>

#include <ft8/decode.h>
#include <ft8/encode.h>
#include <ft8/message.h>
#include <common/monitor.h>

// Defaults as in ft8_lib's demo/decode_ft8.c.
#define K_MIN_SCORE 10
#define K_MAX_CANDIDATES 140
#define K_LDPC_ITERATIONS 25
#define K_MAX_DECODED 200
#define K_FREQ_OSR 2
#define K_TIME_OSR 2
#define K_CANDIDATES_LIMIT 2000

// ---- Callsign hash table (shared between slots, aged out) ----------------

#define HASHTABLE_SIZE 256

static struct
{
    char callsign[12];
    uint32_t hash; // 8 MSBs: age, 22 LSBs: hash
} hashtable[HASHTABLE_SIZE];

static void hashtable_cleanup(uint8_t max_age)
{
    for (int i = 0; i < HASHTABLE_SIZE; ++i)
    {
        if (hashtable[i].callsign[0] == '\0')
            continue;
        uint8_t age = (uint8_t)(hashtable[i].hash >> 24);
        if (age > max_age)
        {
            hashtable[i].callsign[0] = '\0';
            hashtable[i].hash = 0;
        }
        else
        {
            hashtable[i].hash = (((uint32_t)age + 1u) << 24) | (hashtable[i].hash & 0x3FFFFFu);
        }
    }
}

static void hashtable_add(const char* callsign, uint32_t hash)
{
    uint16_t hash10 = (hash >> 12) & 0x3FFu;
    int idx = (hash10 * 23) % HASHTABLE_SIZE;
    for (int n = 0; n < HASHTABLE_SIZE && hashtable[idx].callsign[0] != '\0'; ++n)
    {
        if (((hashtable[idx].hash & 0x3FFFFFu) == hash) && strcmp(hashtable[idx].callsign, callsign) == 0)
        {
            hashtable[idx].hash &= 0x3FFFFFu; // reset age
            return;
        }
        idx = (idx + 1) % HASHTABLE_SIZE;
    }
    if (hashtable[idx].callsign[0] != '\0')
        return; // table full
    strncpy(hashtable[idx].callsign, callsign, 11);
    hashtable[idx].callsign[11] = '\0';
    hashtable[idx].hash = hash;
}

static bool hashtable_lookup(ftx_callsign_hash_type_t hash_type, uint32_t hash, char* callsign)
{
    uint8_t shift = (hash_type == FTX_CALLSIGN_HASH_10_BITS) ? 12 : (hash_type == FTX_CALLSIGN_HASH_12_BITS ? 10 : 0);
    uint16_t hash10 = (hash >> (12 - shift)) & 0x3FFu;
    int idx = (hash10 * 23) % HASHTABLE_SIZE;
    for (int n = 0; n < HASHTABLE_SIZE && hashtable[idx].callsign[0] != '\0'; ++n)
    {
        if (((hashtable[idx].hash & 0x3FFFFFu) >> shift) == hash)
        {
            strcpy(callsign, hashtable[idx].callsign);
            return true;
        }
        idx = (idx + 1) % HASHTABLE_SIZE;
    }
    callsign[0] = '\0';
    return false;
}

static ftx_callsign_hash_interface_t hash_if = {
    .lookup_hash = hashtable_lookup,
    .save_hash = hashtable_add,
};

// ---- SNR estimate ------------------------------------------------------
//
// ft8_lib only reports a sync score. The SNR is estimated like WSJT-X
// reports it (in 2500 Hz bandwidth): the mean power in the bins of the
// transmitted tones compared with the median bin power of the waterfall
// (noise), minus 10*log10(2500 Hz / 6.25 Hz) = 26 dB. SNR_CALIBRATION is
// fitted against the WSJT-X reference in testdata/test_01.txt.

#define SNR_CALIBRATION (-8.8f)

static float waterfall_noise_db(const ftx_waterfall_t* wf)
{
    // WF_ELEM_T is uint8_t (0.5 dB steps): median via histogram.
    uint32_t hist[256] = { 0 };
    long total = (long)wf->num_blocks * wf->block_stride;
    for (long i = 0; i < total; ++i)
        hist[wf->mag[i]]++;
    long half = total / 2, acc = 0;
    for (int v = 0; v < 256; ++v)
    {
        acc += hist[v];
        if (acc >= half)
            return WF_ELEM_MAG(v);
    }
    return -120.0f;
}

static float estimate_snr(const ftx_waterfall_t* wf, const ftx_candidate_t* cand,
                          const ftx_message_t* msg, float noise_db)
{
    uint8_t tones[FT4_NN > FT8_NN ? FT4_NN : FT8_NN];
    int n;
    if (wf->protocol == FTX_PROTOCOL_FT4)
    {
        ft4_encode(msg->payload, tones);
        n = FT4_NN;
    }
    else
    {
        ft8_encode(msg->payload, tones);
        n = FT8_NN;
    }
    double sum = 0;
    int count = 0;
    for (int i = 0; i < n; ++i)
    {
        int block = cand->time_offset + i;
        int bin = cand->freq_offset + tones[i];
        if (block < 0 || block >= wf->num_blocks || bin < 0 || bin >= wf->num_bins)
            continue;
        long idx = (((long)block * wf->time_osr + cand->time_sub) * wf->freq_osr + cand->freq_sub) * wf->num_bins + bin;
        sum += pow(10.0, WF_ELEM_MAG(wf->mag[idx]) / 10.0);
        count++;
    }
    if (count == 0)
        return -30.0f;
    double ratio = (sum / count) / pow(10.0, noise_db / 10.0) - 1.0;
    if (ratio < 1e-3)
        ratio = 1e-3;
    float snr = (float)(10.0 * log10(ratio)) - 26.0f + SNR_CALIBRATION;
    if (snr < -30.0f)
        snr = -30.0f;
    return snr;
}

// ---- Decode --------------------------------------------------------------

static int param(int v, int def) { return v > 0 ? v : def; }

// ---- A-priori hypotheses ---------------------------------------------------

#define OD_AP_MAX_HARD 30 // default false-decode guard (received bits differing)
#define OD_AP_MAX_HYP 3
#define OD_AP_MAX_CAND 100 // AP tries for the first (strongest) failed candidates

typedef struct
{
    int type;
    uint8_t mask[77];
    uint8_t bits[77];
} ap_hyp_t;

static void payload_bits(const ftx_message_t* m, uint8_t* bits)
{
    for (int i = 0; i < 77; ++i)
        bits[i] = (m->payload[i / 8] >> (7 - i % 8)) & 1;
}

// Builds a hypothesis from a standard message: the known fields are the
// first call (bits 0-27), optionally the second call (29-56) and i3 (74-76).
static bool ap_build(ap_hyp_t* h, int type, const char* to, const char* de, bool with_de)
{
    ftx_message_t m;
    if (ftx_message_encode_std(&m, &hash_if, to, de, "RR73") != FTX_MESSAGE_RC_OK)
        return false;
    uint8_t bits[77];
    payload_bits(&m, bits);
    memset(h->mask, 0, sizeof(h->mask));
    for (int i = 0; i < 28; ++i)
        h->mask[i] = 1;
    if (with_de)
        for (int i = 29; i < 57; ++i)
            h->mask[i] = 1;
    for (int i = 74; i < 77; ++i)
        h->mask[i] = 1;
    memcpy(h->bits, bits, sizeof(h->bits));
    h->type = type;
    return true;
}

static int ap_hypotheses(const od_ftx_params_t* p, ap_hyp_t* hyp)
{
    int n = 0;
    bool my = p->ap_mycall && p->ap_mycall[0];
    bool dx = p->ap_dxcall && p->ap_dxcall[0];
    if (my && dx && ap_build(&hyp[n], OD_AP_MYDX, p->ap_mycall, p->ap_dxcall, true))
        ++n;
    if (my && ap_build(&hyp[n], OD_AP_MY, p->ap_mycall, "K1ABC", false))
        ++n;
    if (p->ap_cq && ap_build(&hyp[n], OD_AP_CQ, "CQ", "K1ABC", false))
        ++n;
    return n;
}

// The decoded payload agrees with the hypothesis on all known bits.
static bool ap_agrees(const ap_hyp_t* h, const ftx_message_t* m)
{
    uint8_t bits[77];
    payload_bits(m, bits);
    for (int i = 0; i < 77; ++i)
        if (h->mask[i] && bits[i] != h->bits[i])
            return false;
    return true;
}

int od_ftx_decode(const float* signal, int num_samples, int sample_rate, int protocol,
                  const od_ftx_params_t* params, od_ftx_result_t* out, int max_out)
{
    od_ftx_params_t p = { 0 };
    if (params)
        p = *params;
    int min_score = param(p.min_score, K_MIN_SCORE);
    int max_candidates = param(p.max_candidates, K_MAX_CANDIDATES);
    if (max_candidates > K_CANDIDATES_LIMIT)
        max_candidates = K_CANDIDATES_LIMIT;
    int ldpc_iterations = param(p.ldpc_iterations, K_LDPC_ITERATIONS);

    monitor_config_t cfg = {
        .f_min = 200,
        .f_max = 3000,
        .sample_rate = sample_rate,
        .time_osr = param(p.time_osr, K_TIME_OSR),
        .freq_osr = param(p.freq_osr, K_FREQ_OSR),
        .protocol = (ftx_protocol_t)protocol,
    };
    monitor_t mon;
    monitor_init(&mon, &cfg);

    for (int pos = 0; pos + mon.block_size <= num_samples; pos += mon.block_size)
        monitor_process(&mon, signal + pos);

    const ftx_waterfall_t* wf = &mon.wf;
    static ftx_candidate_t candidates[K_CANDIDATES_LIMIT];
    int num_candidates = ftx_find_candidates(wf, max_candidates, candidates, min_score);
    float noise_db = waterfall_noise_db(wf);

    ftx_message_t decoded[K_MAX_DECODED];
    ftx_message_t* decoded_ht[K_MAX_DECODED];
    memset(decoded_ht, 0, sizeof(decoded_ht));

    ap_hyp_t hyp[OD_AP_MAX_HYP];
    int num_hyp = ap_hypotheses(&p, hyp);
    int max_hard = param(p.ap_max_hard, OD_AP_MAX_HARD);
    int ap_budget = param(p.ap_max_cand, OD_AP_MAX_CAND);

    int n_out = 0;
    for (int i = 0; i < num_candidates && n_out < max_out; ++i)
    {
        const ftx_candidate_t* cand = &candidates[i];
        ftx_message_t message;
        ftx_decode_status_t status;
        int ap = 0;
        if (!ftx_decode_candidate(wf, cand, ldpc_iterations, &message, &status))
        {
            // A-priori: try the known bits of the hypotheses (candidates
            // are sorted by sync score: the first failed ones first).
            if (num_hyp > 0 && ap_budget > 0)
                --ap_budget;
            else
                continue;
            for (int h = 0; h < num_hyp && !ap; ++h)
            {
                int nhard = 0;
                if (ftx_decode_candidate_ap(wf, cand, ldpc_iterations, hyp[h].mask, hyp[h].bits,
                                            &message, &status, &nhard) &&
                    nhard <= max_hard && ap_agrees(&hyp[h], &message))
                    ap = hyp[h].type;
            }
            if (!ap)
                continue;
        }

        // Drop duplicates of the same message.
        int idx = message.hash % K_MAX_DECODED;
        bool empty = false, duplicate = false;
        for (int n = 0; n < K_MAX_DECODED && !empty && !duplicate; ++n)
        {
            if (decoded_ht[idx] == NULL)
                empty = true;
            else if (decoded_ht[idx]->hash == message.hash &&
                     memcmp(decoded_ht[idx]->payload, message.payload, sizeof(message.payload)) == 0)
                duplicate = true;
            else
                idx = (idx + 1) % K_MAX_DECODED;
        }
        if (!empty)
            continue;
        decoded[idx] = message;
        decoded_ht[idx] = &decoded[idx];

        char text[FTX_MAX_MESSAGE_LENGTH];
        ftx_message_offsets_t offsets;
        if (ftx_message_decode(&message, &hash_if, text, &offsets) != FTX_MESSAGE_RC_OK)
            continue;

        od_ftx_result_t* r = &out[n_out++];
        r->freq_hz = (mon.min_bin + cand->freq_offset + (float)cand->freq_sub / wf->freq_osr) / mon.symbol_period;
        r->time_sec = (cand->time_offset + (float)cand->time_sub / wf->time_osr) * mon.symbol_period;
        r->snr = estimate_snr(wf, cand, &message, noise_db);
        r->ap = ap;
        if (protocol == FTX_PROTOCOL_FT4)
        {
            ft4_encode(message.payload, r->tones);
            r->num_tones = FT4_NN;
        }
        else
        {
            ft8_encode(message.payload, r->tones);
            r->num_tones = FT8_NN;
        }
        strncpy(r->text, text, OD_FTX_MAX_TEXT - 1);
        r->text[OD_FTX_MAX_TEXT - 1] = '\0';
    }

    hashtable_cleanup(10);
    monitor_free(&mon);
    return n_out;
}

// ---- Encode --------------------------------------------------------------

static uint32_t get_bits(const uint8_t* p, int pos, int n)
{
    uint32_t v = 0;
    for (int i = 0; i < n; ++i)
        v = (v << 1) | ((p[(pos + i) / 8] >> (7 - (pos + i) % 8)) & 1u);
    return v;
}

static void put_bits(uint8_t* p, int pos, int n, uint32_t v)
{
    for (int i = 0; i < n; ++i)
    {
        int b = pos + i;
        uint8_t bit = (v >> (n - 1 - i)) & 1u;
        p[b / 8] = (uint8_t)((p[b / 8] & ~(1u << (7 - b % 8))) | (bit << (7 - b % 8)));
    }
}

// encode_dxped packs "CALL1 RR73; CALL2 <DXCALL> -12" (i3=0, n3=1). Only
// a Fox sends this; OctoDeck uses it to test its Hound decoding.
static ftx_message_rc_t encode_dxped(ftx_message_t* msg, const char* text)
{
    char c1[14], c2[14], dx[14];
    int rpt;
    if (sscanf(text, "%13s RR73; %13s <%13[^>]> %d", c1, c2, dx, &rpt) != 4)
        return FTX_MESSAGE_RC_ERROR_TYPE;
    char std[48];
    ftx_message_t m;
    snprintf(std, sizeof(std), "%s %s RR73", c1, c2);
    ftx_message_rc_t rc = ftx_message_encode(&m, &hash_if, std);
    if (rc != FTX_MESSAGE_RC_OK)
        return rc;
    uint32_t n28a = get_bits(m.payload, 0, 28), n28b = get_bits(m.payload, 29, 28);
    snprintf(std, sizeof(std), "CQ %s", dx); // stores the DX call's hash
    if ((rc = ftx_message_encode(&m, &hash_if, std)) != FTX_MESSAGE_RC_OK)
        return rc;
    uint32_t n10 = 0;
    for (int i = 0; i < HASHTABLE_SIZE; ++i)
        if (strcmp(hashtable[i].callsign, dx) == 0)
            n10 = (hashtable[i].hash & 0x3FFFFFu) >> 12;
    int n5 = (rpt + 30) / 2;
    if (n5 < 0 || n5 > 31)
        return FTX_MESSAGE_RC_ERROR_GRID;
    memset(msg->payload, 0, sizeof(msg->payload));
    put_bits(msg->payload, 0, 28, n28a);
    put_bits(msg->payload, 28, 28, n28b);
    put_bits(msg->payload, 56, 10, n10);
    put_bits(msg->payload, 66, 5, (uint32_t)n5);
    put_bits(msg->payload, 71, 3, 1); // n3
    put_bits(msg->payload, 74, 3, 0); // i3
    return FTX_MESSAGE_RC_OK;
}

int od_ftx_encode(const char* text, int protocol, unsigned char* tones, int max_tones)
{
    ftx_message_t msg;
    ftx_message_rc_t rc = strstr(text, "RR73;") ? encode_dxped(&msg, text) : ftx_message_encode(&msg, &hash_if, text);
    if (rc != FTX_MESSAGE_RC_OK)
        return -1 - (int)rc;
    if (protocol == FTX_PROTOCOL_FT4)
    {
        if (max_tones < FT4_NN)
            return -100;
        ft4_encode(msg.payload, tones);
        return FT4_NN;
    }
    if (max_tones < FT8_NN)
        return -100;
    ft8_encode(msg.payload, tones);
    return FT8_NN;
}
