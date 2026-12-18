"""Build the talk keyboard's autocorrect word list (LLM-1401).

Writes client/assets/words/autocorrect_words.txt.gz: one lowercase word per
line, the most common first. The client reads a word's line number as its
rank (talk_autocorrect.gd).

Which words: SCOWL (Spell Checker Oriented Word Lists, Kevin Atkinson,
https://wordlist.aspell.net/), sizes 10 to 50 of the English, American and
British lists (words, upper-case words, proper names, contractions). Size 50
is the size most spell checkers ship. The license is in
client/assets/words/SCOWL-Copyright.txt; it allows shipping the list in the
client.

The order: SCOWL's size is its frequency class, so a size-10 word comes
before a size-20 one. Inside one size, words are ordered by how often they
appear in a set of public-domain Project Gutenberg books (only the counts
are used; no text is shipped). That breaks ties such as "the" and "ten".

Usage:
    python build_words.py <scowl final/ dir> <gutenberg books dir> <out .gz>

The books are plain-text Gutenberg files (pg<id>.txt). The set used for the
shipped list is BOOK_IDS below.
"""

import collections
import gzip
import os
import re
import sys

LEVELS = [10, 20, 35, 40, 50]
VARIANTS = ["english", "american", "british"]
KINDS = ["words", "upper", "proper-names", "contractions"]

# Frequency classes, most common first. 35 and 40 are one class: 40 adds
# words from an ESL list, not rarer words.
TIER = {10: 0, 20: 1, 35: 2, 40: 2, 50: 3}

# Project Gutenberg books (public domain in the US) counted for the order.
BOOK_IDS = [
    1342, 76, 74, 1661, 2701, 1400, 98, 25344, 77, 84, 345, 1260, 158, 120,
    11, 55, 45, 215, 236, 16, 113, 514, 2591, 1952, 219, 174, 64317, 1080,
    4300, 2814, 35, 36, 1257, 1184, 6130, 768, 161, 105, 121, 3207, 2600,
]

WORD_RE = re.compile(r"^[a-z]+(?:'[a-z]+)?$")
TOKEN_RE = re.compile(r"[a-z]+(?:'[a-z]+)?")


def read_scowl(final_dir):
    """word -> lowest SCOWL size it appears in."""
    level_of = {}
    for variant in VARIANTS:
        for kind in KINDS:
            for level in LEVELS:
                path = os.path.join(final_dir, "%s-%s.%d" % (variant, kind, level))
                if not os.path.exists(path):
                    continue
                with open(path, encoding="latin-1") as f:
                    for line in f:
                        word = line.strip().lower()
                        # Our keyboard types a-z and the apostrophe only.
                        if not WORD_RE.match(word):
                            continue
                        if word not in level_of or level < level_of[word]:
                            level_of[word] = level
    # A possessive is known through its stem (the client strips "'s"), so the
    # list does not need it.
    for word in [w for w in level_of if w.endswith("'s")]:
        if word[:-2] in level_of:
            del level_of[word]
    return level_of


def count_books(books_dir):
    counts = collections.Counter()
    for book_id in BOOK_IDS:
        path = os.path.join(books_dir, "pg%d.txt" % book_id)
        with open(path, encoding="utf-8-sig", errors="replace") as f:
            text = f.read()
        # Only the book, not the Gutenberg header and license.
        start = text.find("*** START OF")
        end = text.find("*** END OF")
        if start >= 0:
            text = text[text.find("\n", start) + 1:]
        if end >= 0:
            text = text[:text.find("*** END OF")]
        text = text.lower().replace("\u2019", "'").replace("\u2018", "'")
        counts.update(TOKEN_RE.findall(text))
    return counts


def main():
    if len(sys.argv) != 4:
        sys.exit(__doc__)
    final_dir, books_dir, out_path = sys.argv[1:]
    level_of = read_scowl(final_dir)
    counts = count_books(books_dir)
    words = sorted(level_of, key=lambda w: (TIER[level_of[w]], -counts[w], w))
    data = "\n".join(words).encode("ascii")
    # mtime=0 keeps the file byte-identical across runs.
    with open(out_path, "wb") as out:
        with gzip.GzipFile(fileobj=out, mode="wb", compresslevel=9, mtime=0, filename="") as gz:
            gz.write(data)
    print("%d words, %d bytes, %d bytes gzipped" % (len(words), len(data), os.path.getsize(out_path)))
    print("first 40:", " ".join(words[:40]))


if __name__ == "__main__":
    main()
