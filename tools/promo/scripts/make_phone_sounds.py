#!/usr/bin/env python3
"""Writes the quiet interface sounds of the phone video: a tap, the start and the end of a recording, a new note, and
three new lines. They go to tools/promo/pro/public/phone.
"""
import math
import pathlib
import random
import struct
import wave

RATE = 48000
OUT = pathlib.Path(__file__).resolve().parent.parent / "pro/public/phone"


def save(name: str, samples: list[float]) -> None:
    peak = max(abs(sample) for sample in samples)
    with wave.open(str(OUT / f"{name}.wav"), "wb") as out:
        out.setnchannels(1)
        out.setsampwidth(2)
        out.setframerate(RATE)
        out.writeframes(b"".join(struct.pack("<h", int(sample / peak * 30000)) for sample in samples))


def create_tone(partials, seconds: float, attack: float) -> list[float]:
    """Each partial is its frequency, its loudness and how fast it dies away."""
    times = (index / RATE for index in range(int(seconds * RATE)))
    return [
        sum(loud * math.exp(-time * decay) * math.sin(2 * math.pi * pitch * time) for pitch, loud, decay in partials)
        * min(1, time / attack)
        for time in times
    ]


def add_later(first: list[float], second: list[float], seconds: float) -> list[float]:
    offset = int(seconds * RATE)
    mixed = first + [0.0] * max(0, offset + len(second) - len(first))
    for index, sample in enumerate(second):
        mixed[offset + index] += sample
    return mixed


def create_tap() -> list[float]:
    random.seed(3)
    samples, noise = [], 0.0
    for index in range(int(0.09 * RATE)):
        time = index / RATE
        noise += (random.uniform(-1, 1) - noise) * 0.12
        knock = math.sin(2 * math.pi * (190 - 500 * time) * time) * math.exp(-time * 55)
        samples.append(noise * math.exp(-time * 90) * 1.2 + knock)
    return samples


def create_signal(pitch: float) -> list[float]:
    return create_tone([(pitch, 1, 16), (2 * pitch, 0.18, 26)], 0.3, 0.006)


def create_bell(pitch: float) -> list[float]:
    return create_tone([(pitch, 1, 3.2), (2 * pitch, 0.3, 5), (3.01 * pitch, 0.1, 8)], 1.6, 0.008)


def main() -> None:
    save("tap", create_tap())
    save("rec-on", add_later(create_signal(587.3), create_signal(880), 0.085))
    save("rec-off", add_later(create_signal(880), create_signal(587.3), 0.085))
    save("note", add_later(add_later(create_bell(659.3), create_bell(987.8), 0.09), create_bell(1318.5), 0.18))
    save("row1", create_tone([(987.8, 1, 14), (1975.5, 0.2, 24)], 0.4, 0.004))
    save("row2", create_tone([(1108.7, 1, 14), (2217.5, 0.2, 24)], 0.4, 0.004))
    save("row3", create_tone([(1318.5, 1, 10), (2637, 0.2, 20)], 0.5, 0.004))


if __name__ == "__main__":
    main()
