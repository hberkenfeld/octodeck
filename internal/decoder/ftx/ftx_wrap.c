// OctoDeck glue around ft8_lib, based on ft8_lib's demo/decode_ft8.c
// (MIT license, Copyright (c) 2018 Kārlis Goba).
// SPDX-License-Identifier: GPL-3.0-or-later
#include "ftx_wrap.h"

#include <string.h>
#include <stdint.h>
#include <stdbool.h>

#include <ft8/decode.h>
#include <ft8/encode.h>
#include <ft8/message.h>
#include <common/monitor.h>

#define K_MIN_SCORE 10
#define K_MAX_CANDIDATES 140
#define K_LDPC_ITERATIONS 25
#define K_MAX_DECODED 50
#define K_FREQ_OSR 2
#define K_TIME_OSR 2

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

// ---- Decode --------------------------------------------------------------

int od_ftx_decode(const float* signal, int num_samples, int sample_rate, int protocol,
                  od_ftx_result_t* out, int max_out)
{
    monitor_config_t cfg = {
        .f_min = 200,
        .f_max = 3000,
        .sample_rate = sample_rate,
        .time_osr = K_TIME_OSR,
        .freq_osr = K_FREQ_OSR,
        .protocol = (ftx_protocol_t)protocol,
    };
    monitor_t mon;
    monitor_init(&mon, &cfg);

    for (int pos = 0; pos + mon.block_size <= num_samples; pos += mon.block_size)
        monitor_process(&mon, signal + pos);

    const ftx_waterfall_t* wf = &mon.wf;
    ftx_candidate_t candidates[K_MAX_CANDIDATES];
    int num_candidates = ftx_find_candidates(wf, K_MAX_CANDIDATES, candidates, K_MIN_SCORE);

    ftx_message_t decoded[K_MAX_DECODED];
    ftx_message_t* decoded_ht[K_MAX_DECODED];
    memset(decoded_ht, 0, sizeof(decoded_ht));

    int n_out = 0;
    for (int i = 0; i < num_candidates && n_out < max_out; ++i)
    {
        const ftx_candidate_t* cand = &candidates[i];
        ftx_message_t message;
        ftx_decode_status_t status;
        if (!ftx_decode_candidate(wf, cand, K_LDPC_ITERATIONS, &message, &status))
            continue;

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
        r->snr = cand->score * 0.5f; // as in ft8_lib's demo; not a real SNR estimate yet
        strncpy(r->text, text, OD_FTX_MAX_TEXT - 1);
        r->text[OD_FTX_MAX_TEXT - 1] = '\0';
    }

    hashtable_cleanup(10);
    monitor_free(&mon);
    return n_out;
}

// ---- Encode --------------------------------------------------------------

int od_ftx_encode(const char* text, int protocol, unsigned char* tones, int max_tones)
{
    ftx_message_t msg;
    ftx_message_rc_t rc = ftx_message_encode(&msg, &hash_if, text);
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
