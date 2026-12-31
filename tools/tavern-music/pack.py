"""Take the Tavern's instruments out of a SoundFont, one file each, for the player in
the browser (client/web/music/tavern-band.js).

  python -I pack.py <MuseScore_General.sf3>

Each instrument becomes client/web/music/<name>.<hash>.bin and is named in FILES in
tavern-band.js. The hash of what is in the file is in its name, so a browser can keep
it for good. The SoundFont (MIT licence) is at
https://ftp.osuosl.org/pub/musescore/soundfont/MuseScore_General/

The file: "BAND", the length of the JSON (4 bytes, little-endian), the JSON, then the
recordings (Ogg Vorbis, as they are in the SoundFont) one after another.
JSON: {"zones": {sound: [zone]}, "samples": {id: [start, length]}}. A zone says for which
keys and velocities a recording plays, and how:
  s sample id, k [low, high] key, v [low, high] velocity, root the key it was recorded at,
  db gain, a attack s, d decay s, sus sustain 0..1, r release s, loop [start, end] s or null
"""
import argparse
import hashlib
import json
import re
import struct
from pathlib import Path

HERE = Path(__file__).resolve().parent
MUSIC = HERE.parent.parent / "client" / "web" / "music"
PLAYER = MUSIC / "tavern-band.js"

DRUM_KIT = 128   # the SoundFont's bank for drum kits
# instrument: {sound: (program, bank, keys it is needed for)}
INSTRUMENTS = {
    "fiddle": {"fiddle": (110, 0, (55, 88))},
    "recorder": {"recorder": (74, 0, (62, 94))},
    "lute": {"lute": (24, 0, (38, 78))},          # a nylon guitar
    "drum": {"tom": (117, 0, (43, 57)), "hand": (0, DRUM_KIT, (62, 64))},
}

# SoundFont generators: https://www.synthfont.com/sfspec24.pdf, section 8.1.2
ATTACK, DECAY, SUSTAIN, RELEASE = 34, 36, 37, 38
INSTRUMENT, KEYS, VELOCITIES, ATTENUATION = 41, 43, 44, 48
COARSE_TUNE, FINE_TUNE, SAMPLE, SAMPLE_MODES, ROOT_KEY = 51, 52, 53, 54, 58


def seconds(timecents):
    return 2 ** (timecents / 1200)


class Font:
    def __init__(self, path):
        self.data = Path(path).read_bytes()
        self.chunks = {}
        for name, at, size in self._chunks(12, len(self.data)):
            if name == b"LIST":
                for inner, start, length in self._chunks(at + 4, at + size):
                    self.chunks[inner] = (start, length)
        self.presets = self._rows(b"phdr", "<20sHHHIII")
        self.instruments = self._rows(b"inst", "<20sH")
        self.samples = self._rows(b"shdr", "<20sIIIIIBbHH")
        self.bags = {name: self._rows(name, "<HH") for name in (b"pbag", b"ibag")}
        self.generators = {name: self._rows(name, "<Hh") for name in (b"pgen", b"igen")}

    def _chunks(self, at, end):
        while at < end:
            size = struct.unpack("<I", self.data[at + 4:at + 8])[0]
            yield self.data[at:at + 4], at + 8, size
            at += 8 + size + (size & 1)

    def _rows(self, name, layout):
        start, length = self.chunks[name]
        return list(struct.iter_unpack(layout, self.data[start:start + length]))

    def _groups(self, bag, generators, first, last, wanted):
        """The zones first..last. One without the wanted generator is the common settings."""
        common = {}
        for i in range(first, last):
            zone = dict(self.generators[generators][self.bags[bag][i][0]:self.bags[bag][i + 1][0]])
            if wanted in zone:
                yield {**common, **zone}
            else:
                common = zone

    def recording(self, sample):
        """A sample's own Ogg file. In an .sf3 the header's start and end are bytes."""
        start = self.chunks[b"smpl"][0]
        return self.data[start + self.samples[sample][1]:start + self.samples[sample][2]]

    def zones(self, program, bank, keys):
        k = next(i for i, h in enumerate(self.presets) if h[1] == program and h[2] == bank)
        out = []
        for p in self._groups(b"pbag", b"pgen", self.presets[k][3], self.presets[k + 1][3], INSTRUMENT):
            which = p[INSTRUMENT]
            for z in self._groups(b"ibag", b"igen", self.instruments[which][1], self.instruments[which + 1][1], SAMPLE):
                key = meet(meet(span(p, KEYS), span(z, KEYS)), keys)
                velocity = meet(span(p, VELOCITIES), span(z, VELOCITIES))
                if key[0] > key[1] or velocity[0] > velocity[1]:
                    continue
                _, _, _, loop_start, loop_end, rate, root, cents = self.samples[z[SAMPLE]][:8]
                if z.get(ROOT_KEY, -1) >= 0:
                    root = z[ROOT_KEY]
                # What the preset says is added to the instrument's own value.
                total = lambda g, unset=0: z.get(g, unset) + p.get(g, 0)
                looped = z.get(SAMPLE_MODES, 0) & 1 and loop_end > loop_start
                out.append({
                    "s": z[SAMPLE], "k": key, "v": velocity,
                    "root": round(root - total(COARSE_TUNE) - (total(FINE_TUNE) + cents) / 100, 3),
                    # The format's attenuation counts for 0.4 of what it says, as every player reads it.
                    "db": round(-total(ATTENUATION) * 0.04, 2),
                    "a": round(seconds(total(ATTACK, -12000)), 4), "d": round(seconds(total(DECAY, -12000)), 3),
                    "sus": round(10 ** (-total(SUSTAIN) / 200), 4), "r": round(seconds(total(RELEASE, -12000)), 3),
                    "loop": [round(loop_start / rate, 6), round(loop_end / rate, 6)] if looped else None,
                })
        return out


def span(zone, generator):
    both = zone.get(generator, 0x7F00) & 0xFFFF
    return both & 0xFF, both >> 8


def meet(a, b):
    return max(a[0], b[0]), min(a[1], b[1])


def pack(font, sounds):
    zones = {name: font.zones(*wanted) for name, wanted in sounds.items()}
    if "hand" in zones:   # 63 is another sound of the kit, which the band does not play
        zones["hand"] = [z for z in zones["hand"] if z["k"][0] != 63]
    samples, recordings = {}, b""
    for sample in sorted({z["s"] for group in zones.values() for z in group}):
        ogg = font.recording(sample)
        samples[sample] = [len(recordings), len(ogg)]
        recordings += ogg
    head = json.dumps({"zones": zones, "samples": samples}, separators=(",", ":")).encode()
    return b"BAND" + struct.pack("<I", len(head)) + head + recordings


def main():
    args = argparse.ArgumentParser(description="Pack the Tavern's instruments.")
    args.add_argument("font")
    font = Font(args.parse_args().font)
    # All of them first, so that a SoundFont that cannot be read changes nothing.
    packed = {name: pack(font, sounds) for name, sounds in INSTRUMENTS.items()}
    files = {}
    for name, data in packed.items():
        files[name] = f"{name}.{hashlib.sha256(data).hexdigest()[:16]}.bin"
        (MUSIC / files[name]).write_bytes(data)
        print(f"{files[name]}  {len(data) / 1024:.0f} KB")
    if PLAYER.exists():
        lines = "".join(f'        {name}: "{file}",\n' for name, file in files.items())
        text = PLAYER.read_bytes().decode()
        text, changed = re.subn(r"const FILES = \{\n.*?    \};", lambda _: "const FILES = {\n" + lines + "    };", text, flags=re.S)
        if changed != 1:
            raise SystemExit("FILES was not found in " + str(PLAYER))
        PLAYER.write_bytes(text.encode())
    # The old ones go last, when nothing names them any more.
    for old in MUSIC.glob("*.bin"):
        if old.name not in files.values():
            old.unlink()


if __name__ == "__main__":
    main()
