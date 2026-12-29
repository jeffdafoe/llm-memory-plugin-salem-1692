extends RefCounted

## The picture of each kind of line in "For your attention" (LLM-1642), and the
## candle glow behind it for the top bar. Several kinds can have the same pair: they
## share one turn in the bar. A new kind gets a pair here; until then,
## and in a client older than the engine, it shows the plain wax seal.
## tools/landscape-art/attention_icons.py makes them.

## The scroll is for whatever passes between villages (Jeff, 2026-12-29).
const PICTURES := {
    "letters": [preload("res://assets/ui/attention-letter.png"), preload("res://assets/ui/attention-letter-glow.png")],
    "join_requests": [preload("res://assets/ui/attention-scroll.png"), preload("res://assets/ui/attention-scroll-glow.png")],
}
const PLAIN := [preload("res://assets/ui/attention-seal.png"), preload("res://assets/ui/attention-seal-glow.png")]
## The long side of the thing in its picture, which has room round it for the glow.
const LONG := 192.0
const SIDE := 288.0


static func picture(kind: String) -> Texture2D:
    return PICTURES.get(kind, PLAIN)[0]


static func glow(kind: String) -> Texture2D:
    return PICTURES.get(kind, PLAIN)[1]
