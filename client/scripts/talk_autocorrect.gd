extends RefCounted

## Autocorrect for the talk keyboard (LLM-1401): finds the word a player most
## likely meant when the word they typed is not a known word.
##
## Known words: the game's own words (people, goods, places), which are never
## corrected away and win a close call, then the bundled English list
## (assets/words/autocorrect_words.txt.gz, built by
## tools/autocorrect-words/build_words.py from SCOWL), most common first.
##
## A candidate's score is its edit cost plus a small penalty for being rare.
## The cost is a weighted Damerau-Levenshtein distance (optimal string
## alignment): the slips a finger makes on our layout cost less than a
## letter typed at random.
##
## Candidates one edit away come from making every one-edit variant of the
## typed word and looking each up. Scoring the whole list in GDScript takes
## far too long for a phone, so beyond one edit only some words are scored:
## the TWO_EDIT_RANKS most common, with the typed word's first letter, at most
## two letters longer or shorter. A word outside that (a rare word, a slip on
## the first letter plus another, or many cheap doubled-letter slips) is not
## found even when its cost is under the limit.
##
## Costs are whole tenths of an edit: a float sum such as 1.0 + 0.6 can come
## out a hair over a limit of 1.6 and lose the word.

const WORDS_PATH := "res://assets/words/autocorrect_words.txt.gz"

const COST_NEIGHBOR := 6        # a key next to the right one
const COST_SUBSTITUTE := 10
const COST_TRANSPOSE := 6       # two letters swapped
const COST_DOUBLE := 4          # a doubled letter typed once, or one typed twice
const COST_APOSTROPHE := 2      # "dont" for "don't", "im" for "I'm"
const COST_INSERT_DELETE := 10
const NO_MATCH := 1 << 30
# The rarest word in the list pays this many tenths more than the most common.
const RANK_WEIGHT := 5.0
# Words this common or more are scored two edits away.
const TWO_EDIT_RANKS := 40000
const LETTERS := "abcdefghijklmnopqrstuvwxyz"

var _words := PackedStringArray()   # rank order, most common first
var _rank := {}                     # word -> rank
# (first letter code * 64 + length) -> Array of ranks below TWO_EDIT_RANKS.
var _buckets := {}
# rank -> _letter_mask of the word, worked out the first time it is needed.
var _masks := PackedInt32Array()
var _rank_scale := 1.0
# lowercase -> the word as the game writes it ("ezekiel" -> "Ezekiel").
var _game_words := {}
# 128 * 128 flags: 1 where two keys are neighbours on our layout.
var _neighbors := PackedByteArray()
# letter code -> codes of its neighbours, for the first-letter buckets.
var _neighbor_codes := {}


## `neighbors`: each key character -> the characters of the keys around it.
func _init(neighbors: Dictionary = {}) -> void:
    _neighbors.resize(128 * 128)
    for k in neighbors:
        var a := String(k).unicode_at(0)
        var codes: Array[int] = []
        for n in neighbors[k]:
            var b := String(n).unicode_at(0)
            if a < 128 and b < 128:
                _neighbors[a * 128 + b] = 1
                codes.append(b)
        _neighbor_codes[a] = codes


## Read the bundled list. False when it is missing (then nothing is corrected).
func load_words(path: String = WORDS_PATH) -> bool:
    var packed := FileAccess.get_file_as_bytes(path)
    if packed.is_empty():
        push_warning("talk_autocorrect: no word list at %s" % path)
        return false
    var text := packed.decompress_dynamic(-1, FileAccess.COMPRESSION_GZIP).get_string_from_ascii()
    set_words(text.split("\n", false))
    return not _words.is_empty()


## The English list, most common first.
func set_words(words: PackedStringArray) -> void:
    _words = words
    _rank.clear()
    _buckets.clear()
    _masks = PackedInt32Array()
    _masks.resize(mini(_words.size(), TWO_EDIT_RANKS))
    for rank in _words.size():
        var w: String = _words[rank]
        _rank[w] = rank
        if rank >= TWO_EDIT_RANKS:
            continue
        var key := w.unicode_at(0) * 64 + mini(w.length(), 63)
        if not _buckets.has(key):
            _buckets[key] = []
        _buckets[key].append(rank)
    _rank_scale = RANK_WEIGHT / log(float(_words.size()) + 1.0) if _words.size() > 0 else 0.0


func is_loaded() -> bool:
    return not _words.is_empty()


## The game's own words: names of people, goods and places. Each entry may be
## several words ("General Store"); each word is known on its own.
func set_game_words(names: Array) -> void:
    _game_words.clear()
    for entry in names:
        for part in String(entry).replace("-", " ").split(" ", false):
            var word := _trim_apostrophes(part)
            if word.to_lower().ends_with("'s"):
                word = word.substr(0, word.length() - 2)
            if word.length() < 2 or not _is_word(word.to_lower()):
                continue
            _game_words[word.to_lower()] = word


func is_known(word: String) -> bool:
    var lower := word.to_lower()
    if _game_words.has(lower) or _rank.has(lower):
        return true
    # A possessive is known through its stem: "Ezekiel's", "the smith's".
    if lower.ends_with("'s") and lower.length() > 2:
        var stem := lower.substr(0, lower.length() - 2)
        return _game_words.has(stem) or _rank.has(stem)
    return false


## The word to put in place of `typed`, or "" to leave it. `kept` holds the
## lowercase words the player chose to keep in this line.
func correct(typed: String, kept: Dictionary = {}) -> String:
    if typed.length() < 2 or not _is_word(typed.to_lower()):
        return ""
    if kept.has(typed.to_lower()) or is_known(typed):
        return ""
    var lower := typed.to_lower()
    # Correct the stem of a possessive and keep its "'s": "Ezekeil's".
    var suffix := ""
    if lower.ends_with("'s") and lower.length() > 3:
        suffix = typed.substr(typed.length() - 2)
        lower = lower.substr(0, lower.length() - 2)
    var best := _best_candidate(lower)
    if best.is_empty():
        return ""
    return _match_case(typed, best) + suffix


func _best_candidate(q: String) -> String:
    var limit := _max_cost(q.length())
    if limit <= 0:
        return ""
    var qc := _codes(q)
    var drop := _edge_costs(qc)
    var best := ""
    var best_score := INF
    # The game's words first: rank 0, so no rarity penalty.
    for lower in _game_words:
        var w: String = lower
        if absi(w.length() - q.length()) > 2:
            continue
        var cost := _distance(qc, drop, w, limit)
        if cost <= limit and cost < best_score:
            best_score = float(cost)
            best = _game_words[lower]
    # One edit away, any word in the list.
    for w in _one_edit_words(q):
        if w.length() == 1 and w != "a" and w != "i":
            continue
        var penalty := _penalty(_rank[w])
        var cost := _distance(qc, drop, w, limit)
        if cost <= limit and cost + penalty < best_score:
            best_score = cost + penalty
            best = w
    # Further: common words with the same first letter. A word is skipped
    # before the costly distance when the letters it has and the typed word
    # lacks (and the other way round) are more than the limit can pay for:
    # the cheapest edit that changes which letters a word has is a neighbour
    # key, which changes two. Swaps, apostrophes and doubled letters change
    # none.
    var first := q.unicode_at(0)
    var q_mask := _letter_mask(qc)
    var max_bits := 2 * (limit / COST_NEIGHBOR)
    for length in range(maxi(2, q.length() - 2), q.length() + 3):
        var bucket: Array = _buckets.get(first * 64 + mini(length, 63), [])
        for rank in bucket:
            var penalty := _penalty(rank)
            # Ranks only grow along a bucket, so once the penalty alone
            # loses, every later word does too.
            if penalty >= best_score:
                break
            var mask: int = _masks[rank]
            if mask == 0:
                mask = _letter_mask(_codes(_words[rank]))
                _masks[rank] = mask
            if _bit_count(mask ^ q_mask) > max_bits:
                continue
            var w: String = _words[rank]
            var cost := _distance(qc, drop, w, mini(limit, ceili(best_score - penalty)) if best_score < INF else limit)
            if cost <= limit and cost + penalty < best_score:
                best_score = cost + penalty
                best = w
    return best


func _penalty(rank: int) -> float:
    return _rank_scale * log(float(rank) + 1.0)


## The words in the list one edit from `q`: a letter dropped, added (or an
## apostrophe), changed, or two letters swapped.
func _one_edit_words(q: String) -> Array[String]:
    var found: Array[String] = []
    var n := q.length()
    var variants := {}
    for i in n:
        variants[q.substr(0, i) + q.substr(i + 1)] = true
        if i + 1 < n:
            variants[q.substr(0, i) + q[i + 1] + q[i] + q.substr(i + 2)] = true
    for i in n + 1:
        var head := q.substr(0, i)
        var tail := q.substr(i)
        variants[head + "'" + tail] = true
        for c in LETTERS:
            variants[head + c + tail] = true
            if i < n and c != q[i]:
                variants[head + c + q.substr(i + 1)] = true
    for v in variants:
        if _rank.has(v):
            found.append(v)
    return found


## The most a correction may cost, in tenths: short words get one slip,
## long words two.
func _max_cost(length: int) -> int:
    if length <= 1:
        return 0
    if length <= 3:
        return 10
    if length <= 5:
        return 16
    return 20


## Weighted optimal-string-alignment distance from `a` (typed) to `b` (a
## known word), in edits (a neighbour key is 0.6).
func distance(a: String, b: String) -> float:
    var ac := _codes(a)
    return _distance(ac, _edge_costs(ac), b, NO_MATCH) / 10.0


## A word's character codes. to_utf32_buffer runs in the engine, which is
## much faster than unicode_at in a GDScript loop.
static func _codes(s: String) -> PackedInt32Array:
    return s.to_utf32_buffer().to_int32_array()


## What dropping (from the typed word) or adding (to it, from the known word)
## each character costs: an apostrophe and one of a doubled pair cost less.
static func _edge_costs(c: PackedInt32Array) -> PackedInt32Array:
    var out := PackedInt32Array()
    var n := c.size()
    out.resize(n)
    for i in n:
        if c[i] == 39:  # '
            out[i] = COST_APOSTROPHE
        elif (i > 0 and c[i - 1] == c[i]) or (i + 1 < n and c[i + 1] == c[i]):
            out[i] = COST_DOUBLE
        else:
            out[i] = COST_INSERT_DELETE
    return out


## The distance in tenths, with the typed word's codes and drop costs worked
## out once, since one typed word is measured against many known words.
## Stops early and returns NO_MATCH once every path costs more than `limit`.
func _distance(ac: PackedInt32Array, drop: PackedInt32Array, b: String, limit: int) -> int:
    var bc := _codes(b)
    var add := _edge_costs(bc)
    var n := ac.size()
    var m := bc.size()
    var prev2 := PackedInt32Array()
    var prev := PackedInt32Array()
    var cur := PackedInt32Array()
    prev2.resize(m + 1)
    prev.resize(m + 1)
    cur.resize(m + 1)
    for j in range(1, m + 1):
        prev[j] = prev[j - 1] + add[j - 1]
    var prev_min := 0
    for i in range(1, n + 1):
        var ca := ac[i - 1]
        var cost_drop := drop[i - 1]
        cur[0] = prev[0] + cost_drop
        var row_min := cur[0]
        for j in range(1, m + 1):
            var cb := bc[j - 1]
            var best := prev[j - 1]
            if ca != cb:
                best += COST_NEIGHBOR if ca < 128 and cb < 128 and _neighbors[ca * 128 + cb] == 1 else COST_SUBSTITUTE
            best = mini(best, prev[j] + cost_drop)
            best = mini(best, cur[j - 1] + add[j - 1])
            if i > 1 and j > 1 and ca == bc[j - 2] and ac[i - 2] == cb:
                best = mini(best, prev2[j - 2] + COST_TRANSPOSE)
            cur[j] = best
            row_min = mini(row_min, best)
        # A swap reaches back two rows, so stop only when the last two rows
        # both cost more than the limit.
        if row_min > limit and prev_min > limit:
            return NO_MATCH
        prev_min = row_min
        var rotate := prev2
        prev2 = prev
        prev = cur
        cur = rotate
    return prev[m]


## One bit for each letter a-z a word has.
static func _letter_mask(c: PackedInt32Array) -> int:
    var mask := 0
    for code in c:
        if code != 39:
            mask |= 1 << ((code - 97) & 31)
    return mask


static func _bit_count(x: int) -> int:
    x = x - ((x >> 1) & 0x55555555)
    x = (x & 0x33333333) + ((x >> 2) & 0x33333333)
    x = (x + (x >> 4)) & 0x0F0F0F0F
    return ((x * 0x01010101) & 0xFFFFFFFF) >> 24


## Give the correction the typed word's capitals: "Yu" -> "You", "YU" ->
## "YOU". A game name keeps its own capitals; "i" and its contractions take
## a capital I.
func _match_case(typed: String, fix: String) -> String:
    if typed.length() > 1 and typed == typed.to_upper():
        return fix.to_upper()
    if fix != fix.to_lower():
        return fix
    if fix == "i" or fix.begins_with("i'"):
        return "I" + fix.substr(1)
    if typed.unicode_at(0) != typed.to_lower().unicode_at(0):
        return fix.substr(0, 1).to_upper() + fix.substr(1)
    return fix


static func _is_word(lower: String) -> bool:
    for i in lower.length():
        var c := lower.unicode_at(i)
        if not ((c >= 97 and c <= 122) or c == 39):
            return false
    return true


static func _trim_apostrophes(s: String) -> String:
    var a := 0
    var b := s.length()
    while a < b and s.unicode_at(a) == 39:
        a += 1
    while b > a and s.unicode_at(b - 1) == 39:
        b -= 1
    return s.substr(a, b - a)
