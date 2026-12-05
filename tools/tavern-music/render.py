"""Make the Tavern's music: each tune in tunes/ becomes two sound files in
client/assets/sound — tavern_<name>.ogg as the room hears it, and
tavern_<name>_muffled.ogg as it is heard outside and upstairs (Godot's web export
ignores bus effects, so the muffled sound has to be a file).

  python -I render.py <MuseScore_General.sf3> [name] [--instrument 110]

A tune is a recording (<name>.wav, already mixed) or a MIDI file (<name>.mid). A
MIDI file plays on the instruments it names, or all on --instrument: 110 fiddle,
74 recorder, 24 guitar. Then list the tune in TUNES in client/scripts/sound.gd.
Needs numpy and ffmpeg. The SoundFont (MIT licence) is at
https://ftp.osuosl.org/pub/musescore/soundfont/MuseScore_General/
"""
import argparse
import shutil
import struct
import subprocess
import tempfile
import wave
from pathlib import Path

import numpy as np

RATE = 44100
HERE = Path(__file__).resolve().parent
SOUND = HERE.parent.parent / "client" / "assets" / "sound"
FFMPEG = shutil.which("ffmpeg") or str(Path.home() / "AppData/Local/Microsoft/WinGet/Links/ffmpeg.exe")
PLUCKED = {*range(24, 32), 46, 105}   # guitars, harp and banjo: no vibrato, they ring
LOUDNESS = -20   # LUFS; the game's volume is set in sound.gd


# ---------------------------------------------------------------- MIDI

def read_midi(path):
    """[(start s, length s, key, velocity, instrument)]"""
    d = path.read_bytes()
    div = struct.unpack(">H", d[12:14])[0]
    o = 14
    tempos, raw, program = [(0, 500000)], [], {}
    while o < len(d):
        size = struct.unpack(">I", d[o + 4:o + 8])[0]
        p, end = o + 8, o + 8 + size
        o = end
        now, status, held = 0, 0, {}
        while p < end:
            delta, p = read_varlen(d, p)
            now += delta
            if d[p] & 0x80:
                status = d[p]
                p += 1
            kind, channel = status & 0xF0, status & 0x0F
            if status == 0xFF or kind == 0xF0:   # meta or system message
                meta, p = (d[p], p + 1) if status == 0xFF else (0, p)
                n, p = read_varlen(d, p)
                if meta == 0x51:
                    tempos.append((now, int.from_bytes(d[p:p + 3], "big")))
                p += n
            elif kind == 0xC0:
                program[channel], p = d[p], p + 1
            elif kind == 0xD0:
                p += 1
            else:
                key, vel = d[p], d[p + 1]
                p += 2
                if kind == 0x90 and vel:
                    held.setdefault((channel, key), []).append((now, vel, program.get(channel, 0)))
                elif kind in (0x80, 0x90) and held.get((channel, key)):
                    start, v, instrument = held[channel, key].pop(0)
                    raw.append((start, now, key, v, instrument))
    tempos.sort(key=lambda t: t[0])   # on one tick, the file's tempo follows the default

    def seconds_at(tick):
        total = 0.0
        for i, (at, usec) in enumerate(tempos):
            until = tempos[i + 1][0] if i + 1 < len(tempos) else tick
            total += max(0, min(tick, until) - at) * usec / div / 1e6
        return total

    return sorted((seconds_at(a), seconds_at(b) - seconds_at(a), k, v, i) for a, b, k, v, i in raw)


def read_varlen(d, p):
    n = 0
    while True:
        n = (n << 7) | (d[p] & 0x7F)
        p += 1
        if not d[p - 1] & 0x80:
            return n, p


# ---------------------------------------------------------------- SoundFont

class Font:
    def __init__(self, path):
        self.d = Path(path).read_bytes()
        self.c = {}
        for i, o, n in self._chunks(12, len(self.d)):
            if i == b"LIST":
                for j, p, m in self._chunks(o + 4, o + n):
                    self.c[j] = (p, m)
        self.cache = {}

    def _chunks(self, o, e):
        while o < e:
            n = struct.unpack("<I", self.d[o + 4:o + 8])[0]
            yield self.d[o:o + 4], o + 8, n
            o += 8 + n + (n & 1)

    def _rows(self, name, fmt):
        p, m = self.c[name]
        size = struct.calcsize(fmt)
        return [struct.unpack(fmt, self.d[p + k:p + k + size]) for k in range(0, m, size)]

    def _zones(self, bag, gen, first, last):
        bags, gens = self._rows(bag, "<HH"), self._rows(gen, "<Hh")
        return [dict(gens[bags[b][0]:bags[b + 1][0]]) for b in range(first, last)]

    def layers(self, program, key, vel):
        """The samples that sound for one key, each with its settings added up."""
        heads = self._rows(b"phdr", "<20sHHHIII")
        k = next(i for i, h in enumerate(heads) if h[1] == program and h[2] == 0)
        insts = self._rows(b"inst", "<20sH")
        out, pglobal = [], {}
        for pz in self._zones(b"pbag", b"pgen", heads[k][3], heads[k + 1][3]):
            if 41 not in pz:
                pglobal = pz
                continue
            pz = {**pglobal, **pz}
            if not in_range(pz, key, vel):
                continue
            iglobal = {}
            for iz in self._zones(b"ibag", b"igen", insts[pz[41]][1], insts[pz[41] + 1][1]):
                if 53 not in iz:
                    iglobal = iz
                    continue
                iz = {**iglobal, **iz}
                if in_range(iz, key, vel):
                    for g in (48, 51, 52):   # attenuation and tuning add up
                        iz[g] = iz.get(g, 0) + pz.get(g, 0)
                    out.append(iz)
        return out

    def sample(self, sid):
        """(audio, loop start, loop end, rate, root key, cents)"""
        if sid not in self.cache:
            row = self._rows(b"shdr", "<20sIIIIIBbHH")[sid]
            start, end, ls, le, rate, root, cents = row[1:8]
            p, _ = self.c[b"smpl"]
            # An sf3 sample is an Ogg Vorbis file; its loop points count from its start.
            pcm = subprocess.run([FFMPEG, "-v", "error", "-i", "-", "-f", "f32le", "-ac", "1", "-"],
                                 input=self.d[p + start:p + end], stdout=subprocess.PIPE, check=True).stdout
            self.cache[sid] = (np.frombuffer(pcm, "<f4"), ls, le, rate, root, cents)
        return self.cache[sid]


def in_range(z, key, vel):
    for gen, v in ((43, key), (44, vel)):
        if gen in z:
            r = z[gen] & 0xFFFF
            if not (r & 0xFF) <= v <= (r >> 8):
                return False
    return True


def seconds(timecents):
    return 2.0 ** (timecents / 1200.0)


def play(font, notes):
    total = int((max(n[0] + n[1] for n in notes) + 3.0) * RATE)
    mix = np.zeros(total)
    for start, length, key, vel, program in notes:
        bowed = program not in PLUCKED
        for z in font.layers(program, key, vel):
            audio, ls, le, rate, root, cents = font.sample(z[53])
            root = z.get(58, root) if z.get(58, -1) >= 0 else root
            pitch = key - root + z.get(51, 0) + (z.get(52, 0) + cents) / 100.0
            ratio = 2 ** (pitch / 12) * rate / RATE
            release = min(max(seconds(z.get(38, -12000)), 0.09), 0.12 if bowed else 1.2)
            count = int((length + release) * RATE)
            t = np.arange(count) / RATE
            bend = np.zeros(count)
            if bowed and length > 0.3:
                # Vibrato grows in on a long note.
                bend = 0.12 * np.clip((t - 0.15) / 0.25, 0, 1) * np.sin(2 * np.pi * 5.4 * t)
            pos = np.cumsum(ratio * 2 ** (bend / 12)) - ratio
            if z.get(54, 0) & 1 and le > ls:
                pos = np.where(pos >= le, ls + np.mod(pos - ls, le - ls), pos)
            wave_ = np.interp(pos, np.arange(len(audio)), audio, right=0.0)
            attack = max(seconds(z.get(34, -12000)), 0.025 if bowed else 0.003)
            env = np.clip(t / attack, 0, 1)
            # Decay to the sustain level (a plucked string dies away).
            decay, floor = seconds(z.get(36, -12000)), 10 ** (-z.get(37, 0) / 200.0)
            env *= np.maximum(10 ** (-5.0 * np.clip(t - attack, 0, None) / max(decay, 1e-3)), floor)
            env *= np.where(t > length, np.exp(-5 * (t - length) / release), 1.0)
            gain = (vel / 127.0) ** 2 * 10 ** (-z.get(48, 0) * 0.4 / 200.0)
            at = int(start * RATE)
            mix[at:at + count] += (wave_ * env * gain)[:total - at]
    return mix


def room(dry, wet_db=-17.0, rt60=0.4):
    """The Tavern: a small wooden room full of people, so the echo is faint and
    gone in under half a second. wet_db is the echo's loudness against the fiddle."""
    rng = np.random.default_rng(3)
    n = int(rt60 * RATE)
    gap = int(0.008 * RATE)   # the walls are a few steps away
    tail = rng.standard_normal(n) * 10 ** (-3.0 * np.arange(n) / n)
    tail = np.concatenate([np.zeros(gap), np.convolve(tail, np.ones(12) / 12, "same")])
    size = len(dry) + len(tail)
    echo = np.fft.irfft(np.fft.rfft(dry, size) * np.fft.rfft(tail, size), size)[:len(dry)]
    return dry + echo * 10 ** (wet_db / 20) * np.std(dry) / (np.std(echo) + 1e-9)


def render(tune, font_path, instrument):
    """The tune's two ogg files."""
    wav = tune
    with tempfile.TemporaryDirectory() as tmp:
        if tune.suffix == ".mid":
            notes = read_midi(tune)
            if instrument is not None:
                notes = [(*n[:4], instrument) for n in notes]
            mix = room(play(Font(font_path), notes))
            mix *= 0.7 / np.max(np.abs(mix))
            wav = Path(tmp) / "mix.wav"
            with wave.open(str(wav), "wb") as w:
                w.setnchannels(1)
                w.setsampwidth(2)
                w.setframerate(RATE)
                w.writeframes((mix * 32767).astype("<i2").tobytes())
        level = f"loudnorm=I={LOUDNESS}:TP=-2"
        muffle = "lowpass=f=500:p=2,lowpass=f=900"
        for name, filters, quality in (("", level, 0), ("_muffled", f"{muffle},{level}", -1)):
            subprocess.run([FFMPEG, "-v", "error", "-y", "-i", str(wav), "-af", filters, "-ac", "1", "-ar", "32000",
                            "-c:a", "libvorbis", "-q:a", str(quality), str(SOUND / f"tavern_{tune.stem}{name}.ogg")], check=True)


def main():
    args = argparse.ArgumentParser(description="Make the Tavern's music.")
    args.add_argument("font")
    args.add_argument("name", nargs="?", help="one tune, without its ending; all of them when left out")
    args.add_argument("--instrument", type=int, help="play every part of a MIDI file on this General MIDI instrument")
    a = args.parse_args()
    for tune in sorted((HERE / "tunes").glob("*.*")):
        if tune.suffix in (".mid", ".wav") and a.name in (None, tune.stem):
            render(tune, a.font, a.instrument)
            print(tune.stem)


if __name__ == "__main__":
    main()
