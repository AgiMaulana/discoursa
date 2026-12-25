#!/usr/bin/env python3
"""
Synthesizes a custom 44-second, 120 BPM stereo soundtrack for the
Discoursa App Introduction Motion Video (zero external dependencies).

Every scene cut falls on an exact bar downbeat (2.0s per bar):
  0.0s  Intro        (bars 0..1)
  4.0s  Collect      (bars 2..4)
  10.0s Triage       (bars 5..7)
  16.0s Insights     (bars 8..10)
  22.0s Local AI ACP (bars 11..12)
  26.0s Sentiment    (bars 13..15)
  32.0s Full Suite   (bars 16..18)
  38.0s Outro        (bars 19..21)
"""

import math
import random
import struct
import wave
from array import array

SR = 44100
DURATION = 44.0
BPM = 120.0
BEAT = 60.0 / BPM      # 0.5s
BAR = BEAT * 4         # 2.0s
NUM_SAMPLES = int(SR * DURATION)

# MIDI note to frequency
def m2f(note):
    return 440.0 * (2.0 ** ((note - 69) / 12.0))

# Warm chord progression (Dm9 -> Bbmaj7 -> Fmaj7 -> Cadd9)
CHORDS = [
    [50, 57, 60, 64, 67],  # Dm9 (D3, A3, C4, E4, G4)
    [46, 53, 57, 62, 65],  # Bbmaj7 (Bb2, F3, A3, D4, F4)
    [41, 48, 52, 57, 60],  # Fmaj7 (F2, C3, E3, A3, C4)
    [48, 55, 59, 62, 67],  # Cmaj9 (C3, G3, B3, D4, G4)
]

BASS = [38, 34, 29, 36]  # D2, Bb1, F1, C2

# Delicate arpeggio pattern (indices into chord tones)
ARP_PATTERN = [2, 3, 4, 3, 1, 2, 4, 3]

left = array('f', [0.0]) * NUM_SAMPLES
right = array('f', [0.0]) * NUM_SAMPLES

rng = random.Random(42)

def add_sample(idx, l, r):
    if 0 <= idx < NUM_SAMPLES:
        left[idx] += l
        right[idx] += r

def add_kick(t0, gain=0.40):
    dur = 0.24
    s0 = int(t0 * SR)
    n = int(dur * SR)
    phase = 0.0
    for i in range(n):
        t = i / SR
        freq = 48.0 + 115.0 * math.exp(-t * 28.0)
        phase += 2.0 * math.pi * freq / SR
        env = math.exp(-t * 14.0) * (1.0 - math.exp(-t * 450.0))
        val = math.sin(phase) * env * gain
        add_sample(s0 + i, val, val)

def add_hat(t0, gain=0.055, decay=42.0, pan=0.15):
    dur = 0.09
    s0 = int(t0 * SR)
    n = int(dur * SR)
    prev = 0.0
    gl = gain * (1.0 - max(0.0, pan))
    gr = gain * (1.0 + min(0.0, pan))
    for i in range(n):
        t = i / SR
        noise = rng.uniform(-1.0, 1.0)
        # Simple high-pass character
        hp = noise - prev * 0.85
        prev = noise
        env = math.exp(-t * decay)
        val = hp * env
        add_sample(s0 + i, val * gl, val * gr)

def add_rim(t0, gain=0.08, pan=-0.2):
    dur = 0.06
    s0 = int(t0 * SR)
    n = int(dur * SR)
    gl = gain * (1.0 - max(0.0, pan))
    gr = gain * (1.0 + min(0.0, pan))
    for i in range(n):
        t = i / SR
        env = math.exp(-t * 68.0)
        tone = math.sin(2.0 * math.pi * 820.0 * t) + 0.5 * math.sin(2.0 * math.pi * 1640.0 * t)
        val = tone * env * 0.55
        add_sample(s0 + i, val * gl, val * gr)

def add_ep_note(t0, freq, dur, gain=0.075, pan=0.0):
    s0 = int(t0 * SR)
    n = int(dur * SR)
    # Pan -1..1
    ang = (pan + 1.0) * math.pi * 0.25
    gl = gain * math.cos(ang)
    gr = gain * math.sin(ang)
    for i in range(n):
        t = i / SR
        attack = 1.0 - math.exp(-t * 65.0)
        release = math.exp(-max(0.0, t - dur * 0.55) * 4.5)
        decay = math.exp(-t * 1.45)
        env = attack * decay * release
        # Warm electric-piano blend
        val = (
            math.sin(2.0 * math.pi * freq * t)
            + 0.22 * math.sin(2.0 * math.pi * freq * 2.0 * t) * math.exp(-t * 3.0)
            + 0.06 * math.sin(2.0 * math.pi * freq * 3.0 * t) * math.exp(-t * 6.0)
        )
        # Subtle chorus-like warmth
        l = val * env * gl
        r = val * env * gr
        add_sample(s0 + i, l, r)

def add_bass_pluck(t0, freq, dur=0.85, gain=0.20):
    s0 = int(t0 * SR)
    n = int(dur * SR)
    for i in range(n):
        t = i / SR
        attack = 1.0 - math.exp(-t * 95.0)
        env = attack * math.exp(-t * 3.2)
        val = (
            math.sin(2.0 * math.pi * freq * t)
            + 0.28 * math.sin(2.0 * math.pi * freq * 2.0 * t) * math.exp(-t * 6.5)
        ) * env * gain
        add_sample(s0 + i, val, val)

def add_soft_transition_whoosh(t_cut, gain=0.055):
    # Very gentle breath leading into scene cut (never startling)
    dur = 0.36
    s0 = int((t_cut - 0.22) * SR)
    n = int(dur * SR)
    lp = 0.0
    for i in range(n):
        p = i / n
        env = math.sin(p * math.pi) ** 2
        noise = rng.uniform(-1.0, 1.0)
        cutoff = 0.04 + 0.22 * p
        lp += cutoff * (noise - lp)
        val = lp * env * gain
        add_sample(s0 + i, val * (1.0 - 0.3 * p), val * (0.7 + 0.3 * p))

# Build 22 bars (0..21)
for bar_idx in range(22):
    t_bar = bar_idx * BAR
    chord_i = bar_idx % 4
    chord = CHORDS[chord_i]
    bass_freq = m2f(BASS[chord_i])

    # Determine section energy
    is_intro = bar_idx < 2
    is_break = bar_idx == 10  # Gentle breath before AI/ACP reveal at 22.0s
    is_outro = bar_idx >= 19
    energy = 0.72 if is_intro else (0.52 if is_break else (0.68 if is_outro else 1.0))

    # Pad/EP chord (warm voice-leading across bars)
    for k, midi in enumerate(chord):
        pan = -0.35 + (k / max(1, len(chord) - 1)) * 0.7
        chord_gain = (0.046 if is_break else 0.058) * (0.85 if is_outro else 1.0)
        add_ep_note(t_bar, m2f(midi), BAR * 0.98, gain=chord_gain, pan=pan)

    # Bass line: steady warm pulse (layered gently in intro)
    if not is_break:
        add_bass_pluck(t_bar, bass_freq, dur=0.95, gain=0.17 * energy)
        if bar_idx >= 1 and not is_outro:
            add_bass_pluck(t_bar + BEAT * 2.0, bass_freq, dur=0.80, gain=0.14 * energy)
            if bar_idx % 2 == 1:
                add_bass_pluck(t_bar + BEAT * 3.5, bass_freq * 1.122, dur=0.45, gain=0.09 * energy)

    # Kick groove (staggered entry after bar 0)
    if bar_idx >= 1 and not is_break and not is_outro:
        add_kick(t_bar, gain=0.28 * energy)
        add_kick(t_bar + BEAT * 2.0, gain=0.24 * energy)
        if bar_idx >= 2 and bar_idx % 2 == 1:
            add_kick(t_bar + BEAT * 3.0, gain=0.16 * energy)
    elif bar_idx == 0:
        add_kick(t_bar, gain=0.22)
    elif bar_idx == 19:
        add_kick(t_bar, gain=0.24)

    # Hats & rim tick
    if not is_break and not is_outro:
        for b in range(4):
            if bar_idx >= 1:
                add_hat(t_bar + b * BEAT + BEAT * 0.5, gain=0.036 * energy, pan=0.22 if b % 2 == 0 else -0.22)
            if bar_idx >= 2 and (b == 1 or b == 3):
                add_rim(t_bar + b * BEAT, gain=0.042 * energy, pan=-0.18 if b == 1 else 0.18)

    # Delicate editorial marimba/pluck arpeggio during feature scenes
    if 2 <= bar_idx <= 18 and not is_break:
        for step in range(8):
            idx_tone = ARP_PATTERN[step]
            freq = m2f(chord[idx_tone] + 12)
            t_step = t_bar + step * (BEAT * 0.5)
            pan = 0.32 if step % 2 == 0 else -0.32
            add_ep_note(t_step, freq, 0.38, gain=0.026 * energy, pan=pan)

    # Gentle shimmer cadence in outro
    if bar_idx == 19:
        for k, midi in enumerate([62, 69, 74, 76]):
            add_ep_note(t_bar + k * 0.18, m2f(midi), 3.2, gain=0.034, pan=(k - 1.5) * 0.25)

# Soft wipe breaths at scene transitions
for t_cut in [4.0, 10.0, 16.0, 22.0, 26.0, 32.0, 38.0]:
    add_soft_transition_whoosh(t_cut, gain=0.045)

# Gentle opening fade-in (0.08s) and clean ending fade-out (2.2s)
fade_in = int(0.08 * SR)
fade_out = int(2.2 * SR)
for i in range(fade_in):
    m = i / fade_in
    left[i] *= m
    right[i] *= m
for i in range(fade_out):
    idx = NUM_SAMPLES - fade_out + i
    m = (1.0 - i / fade_out) ** 1.5
    left[idx] *= m
    right[idx] *= m

# Normalize safely to -1.5 dBFS
peak = max(max(abs(x) for x in left), max(abs(x) for x in right), 1e-6)
target = 0.84
gain_norm = target / peak

out_path = "motion-video/soundtrack.wav"
frames = bytearray()
for i in range(NUM_SAMPLES):
    lv = max(-32767, min(32767, int(left[i] * gain_norm * 32767)))
    rv = max(-32767, min(32767, int(right[i] * gain_norm * 32767)))
    frames.extend(struct.pack('<hh', lv, rv))

with wave.open(out_path, 'wb') as wf:
    wf.setnchannels(2)
    wf.setsampwidth(2)
    wf.setframerate(SR)
    wf.writeframes(frames)

print(f"Wrote {out_path} ({DURATION:.1f}s, {SR}Hz stereo, norm_gain={gain_norm:.2f})")
