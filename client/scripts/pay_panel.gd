extends CanvasLayer

## The Pay box (LLM-722) — the player buys from, or pays, someone they are
## talking with. Opened from the talk sheet's Pay button (talk_panel.gd).
##
## Pages:
##   OFFERS — what the player can answer or buy right now. On top, a seller's
##     counter to the player's own offer (answered with in_response_to). Then
##     one list per seller: posted quotes (GET pc/quotes; Buy takes one by
##     quote_id, the fast path) and the goods they have spoken of
##     (speak.mentions, gathered by talk_panel.gd). A remark is not a binding
##     offer, so a spoken good opens the DEAL page instead of paying.
##   DEAL — the player's own offer for one good: what they get, and what they
##     give for it: coins, goods from the pack, or both (LLM-1499). The send
##     button names the whole deal.
##   GIVE — coins handed to anyone here, nothing bought (LLM-725): a gift, a
##     tip, a debt paid back. Who, how much, an optional "what for". POST
##     pc/give; the recipient may be another player.
##
## Every pay is POST pc/pay, every gift POST pc/give. The engine owns every
## rule (co-presence, stock, funds, counter chains, a gift that is really a
## purchase); a refusal shows on the status line.
##
## The panel reads the talk panel's live state through `host`: huddle_members,
## character_name, pc_actor_id, pc_coins, pc_lodging, vendor_mentions,
## vendor_mention_prices, vendor_last_lines, pc_inventory.
##
## The box opens by itself when a seller puts an offer to the player or answers
## the player's own (note_quote_posted, note_countered; see "opening by itself").
##
## Layer 30, above the talk sheet. talk_panel.gd forwards open_changed as its
## modal_open_changed, so main.gd blocks world input while the box is open.

const PhoneKeyboard = preload("res://scripts/phone_keyboard.gd")
const FONT_PATH := "res://assets/fonts/IMFellEnglish-Regular.ttf"
const TAP_H := 44.0
## The engine's PayLedgerInResponseToWindow: a counter older than this can no
## longer be answered, so its card is dropped.
const COUNTER_WINDOW_MS := 60 * 60 * 1000
## The engine's cap on a gift's "what for" line (pc/give, maxPayForChars).
const GIVE_FOR_MAX := 200
## The engine's cap on the goods of one offer (MaxPayWithItemPayItems).
const PAY_GOODS_MAX := 8
## How long the box waits before it opens by itself, and how often it looks
## again while the player is typing or busy. The pause lets the seller's words
## arrive first.
const AUTO_TICK_S := 1.0
## An offer the player could not be shown in this time is left for the Pay button.
const AUTO_GIVE_UP_MS := 3 * 60 * 1000
## The published village state can lag the offer's own message: ask this often.
const AUTO_TRIES := 4
## After the player closes the box on an offer, the same offer posted again does
## not open it for this long.
const AUTO_QUIET_MS := 3 * 60 * 1000
## A tap meant for the village can land on a box that has just opened: nothing
## is bought in this time.
const AUTO_TAP_GUARD_MS := 700
const WORDS_MAX := 180
const GOODS_CUT := "You no longer have all of that. Check your offer and send again."
const HOLD_WAIT_S := 0.4
const HOLD_STEP_S := 0.09

const COLOR_TITLE := Color(0.92, 0.78, 0.42)
const COLOR_TEXT := Color(0.92, 0.84, 0.70)
const COLOR_DIM := Color(0.78, 0.68, 0.50)
const COLOR_ERROR := Color(0.93, 0.62, 0.48)
const COLOR_BORDER := Color(0.55, 0.42, 0.24, 0.95)

signal open_changed(open: bool)
## A slow-path offer was minted; the seller answers on a later tick.
signal offer_pending(seller: String)
## Any pay the engine took (2xx) — the host re-polls pc/me for the purse.
signal paid()
## A gift the engine took — the host writes it in the talk log.
signal gave(recipient: String, amount: int)
## A take of a made-to-order lot: the coin moved, the seller still owes the
## goods (pc/pay commissioned). The host writes it in the talk log.
signal commissioned(seller: String, what: String)

enum Page { OFFERS, DEAL, GIVE }

var host: Node = null
## Test seam, like repair_panel.gd's: when set, called as
## send_hook.call(route, body) instead of making the request.
var send_hook: Callable = Callable()

var page := Page.OFFERS
var quotes: Array = []
## Counters to the player's own offers, keyed by the countered ledger id:
## {ledger_id, seller, item, qty, amount, pay_items, original_payment,
## message, consume_now, at_ms}.
var counters: Dictionary = {}
## Counters answered or dismissed, by ledger id: GET pc/quotes may list one still.
var done_counters: Dictionary = {}
var _quotes_asked_ms := 0
## consume_now of the player's own pending offers, keyed by ledger id, so a
## counter's answer keeps the disposition the player first asked for.
var _offer_consume_now: Dictionary = {}

var catalog_labels: Dictionary = {}  # lowercase item name -> display label
var catalog_dispo: Dictionary = {}   # lowercase item name -> choice | eat_here | tonight
var catalog_one: Dictionary = {}     # lowercase item name -> "bag of flour"
var catalog_many: Dictionary = {}    # lowercase item name -> "bags of flour"
var _catalog_requested := false
var _asked_names: Dictionary = {}    # goods for which the catalog was asked for again

## Have it here (true) or take it home. One choice for both pages; kept for
## the session. Have-it-here is the default (LLM-415).
var eat_here := true

## The player's own offer.
var sel_seller := ""
var sel_item := ""
var qty := 1
var amount := 1
var days_ahead := 0
## The goods offered beside the coins or in their place: [{item, qty}].
var pay_goods: Array = []
## The pack took goods out of the offer: the player must see it before it is sent.
var _goods_cut := false

## What the box is about to open for: {counters: [ledger id], quotes: [{id, named}],
## at_ms, tries, asked}. All that came while it waits are kept: one that is turned
## down must not cost another its opening. Empty when there is none.
var _auto: Dictionary = {}
var _auto_timer: Timer = null
## Offers the player closed the box on: quote_key -> when (ms).
var _auto_quiet: Dictionary = {}
var _auto_opened_ms := -AUTO_TAP_GUARD_MS
## The seller whose words stand on top of a box that opened by itself.
var _words_of := ""

## The player's gift.
var give_to := ""
var give_amount := 1

var _busy := false
var _busy_kind := ""
var _busy_seller := ""
var _busy_counter := 0
## What the take in flight buys ("2× Shovel"), for the commissioned receipt.
var _busy_what := ""
## Counts opens. A pay answer closes the box only if it is still the same
## open it was sent from — not a box the player closed and opened again.
var _open_gen := 0
var _busy_gen := 0
## True while a background refresh rebuilds the offer page — the one time a
## field the player is typing in must not be rewritten.
var _refreshing := false

var _font: Font = null
var _http_pay: HTTPRequest = null
var _http_quotes: HTTPRequest = null
var _http_items: HTTPRequest = null
var _http_give: HTTPRequest = null

var root: Control = null
var backdrop: ColorRect = null
var frame: MarginContainer = null     # holds the sheet; see _layout
var sheet: PanelContainer = null
## The share of the screen under the phone's keyboard while a field here has it.
var _keyboard_covers := 0.0
var coins_label: Label = null
var title_label: Label = null
var status_label: Label = null
var offers_page: VBoxContainer = null
var words_label: Label = null
var offers_scroll: ScrollContainer = null
var offers_box: VBoxContainer = null
var offers_dispo_row: Control = null
var give_button: Button = null
var deal_page: VBoxContainer = null
var deal_scroll: ScrollContainer = null
var deal_box: VBoxContainer = null
var get_label: Label = null
var qty_stepper: Dictionary = {}
var amount_stepper: Dictionary = {}
var goods_box: VBoxContainer = null
var goods_steppers: Dictionary = {}   # item -> stepper
var add_good_button: Button = null
var pack_flow: HFlowContainer = null
var price_hint: Label = null
var offer_dispo_row: Control = null
var night_row: Control = null
var night_stepper: Dictionary = {}
var send_button: Button = null
var give_page: VBoxContainer = null
var give_who_flow: HFlowContainer = null
var give_amount_stepper: Dictionary = {}
var give_for_field: LineEdit = null
var give_hint: Label = null
var give_send_button: Button = null
var _dispo_buttons: Array = []  # [eat, home] pairs, one per page


func _ready() -> void:
    layer = 30
    _font = load(FONT_PATH) if ResourceLoader.exists(FONT_PATH) else ThemeDB.fallback_font
    _build_ui()
    _auto_timer = Timer.new()
    _auto_timer.wait_time = AUTO_TICK_S
    _auto_timer.timeout.connect(_on_auto_tick)
    add_child(_auto_timer)
    visible = false


# --- public ------------------------------------------------------------------

func open() -> void:
    _stop_auto()
    quotes = []
    _send("quotes")
    _words_of = ""
    _show_box()


func _show_box() -> void:
    _open_gen += 1
    _keyboard_covers = 0.0
    _layout()
    _asked_names.clear()
    _ensure_catalog()
    _set_status("")
    _show_page(Page.OFFERS)
    visible = true
    open_changed.emit(true)


## Close, and leave the offers it showed in peace: a seller who posts the same
## one again soon does not bring the box back.
func close() -> void:
    if not visible:
        return
    for q in visible_quotes():
        _auto_quiet[quote_key(q)] = Time.get_ticks_msec()
    _hide()


func _hide() -> void:
    visible = false
    open_changed.emit(false)


func is_open() -> bool:
    return visible


## Rebuild what is showing — new mentions, a purse change, a roster change.
func refresh() -> void:
    if not visible or sheet == null:
        return
    _rebuild_coins()
    if page == Page.OFFERS:
        _rebuild_offers()
    else:
        _refreshing = true
        if page == Page.DEAL:
            _rebuild_deal_page()
        else:
            _rebuild_give_page()
        _refreshing = false


## The player left the conversation: the bookkeeping of their own offers, and
## the offers they closed the box on, do not carry over.
func reset_huddle() -> void:
    done_counters.clear()
    _offer_consume_now.clear()
    _auto_quiet.clear()
    _stop_auto()


func note_pay_offer(data: Dictionary) -> void:
    if _pc_id() == "" or str(data.get("buyer_id", "")) != _pc_id():
        return
    _offer_consume_now[int(data.get("ledger_id", 0))] = bool(data.get("consume_now", true))


func note_countered(data: Dictionary) -> void:
    if _pc_id() == "" or str(data.get("buyer_id", "")) != _pc_id():
        return
    var id := int(data.get("ledger_id", 0))
    if id == 0:
        return
    var item := str(data.get("item", ""))
    var consume_now: bool = _offer_consume_now.get(id, _default_consume_now(item))
    counters[id] = {
        "ledger_id": id,
        "seller": str(data.get("seller_name", "")),
        "item": item,
        "qty": int(data.get("qty", 1)),
        "amount": int(data.get("counter_amount", 0)),
        "pay_items": _goods_list(data.get("counter_pay_items")),
        "original_payment": payment_text(data, "original_payment", "original_amount"),
        "message": str(data.get("message", "")),
        "consume_now": consume_now,
        "at_ms": Time.get_ticks_msec(),
    }
    _offer_consume_now.erase(id)
    refresh()
    _want_auto("counters", id)


func note_resolved(data: Dictionary) -> void:
    var id := int(data.get("ledger_id", 0))
    _offer_consume_now.erase(id)
    if counters.has(id):
        _drop_counter(id)
        refresh()


## The player answered a counter elsewhere (the character creator).
## Kept as answered even with no card here: pc/quotes may list it still.
func drop_counter(id: int) -> void:
    if id == 0:
        return
    _drop_counter(id)
    refresh()


func _drop_counter(id: int) -> void:
    counters.erase(id)
    done_counters[id] = true


## The counters that can be answered, as GET pc/quotes lists them (LLM-1201): a
## pay_countered frame may have been missed, and an offer is forgotten when the
## engine restarts. A counter made since the question was asked stays.
func _sync_counters(listed: Variant) -> void:
    if typeof(listed) != TYPE_ARRAY:
        return
    var ids: Array = listed.map(func(c): return int(c.get("ledger_id", 0)) if typeof(c) == TYPE_DICTIONARY else 0)
    for id in counters.keys():
        if not ids.has(id) and int(counters[id]["at_ms"]) < _quotes_asked_ms:
            counters.erase(id)
    for c in listed:
        var id := int(c.get("ledger_id", 0)) if typeof(c) == TYPE_DICTIONARY else 0
        if id == 0 or counters.has(id) or done_counters.has(id):
            continue
        counters[id] = {
            "ledger_id": id,
            "seller": str(c.get("seller", "")),
            "item": str(c.get("item", "")),
            "qty": int(c.get("qty", 1)),
            "amount": int(c.get("amount", 0)),
            "pay_items": _goods_list(c.get("counter_pay_items")),
            "original_payment": payment_text(c, "original_payment", "original"),
            "message": "",
            "consume_now": bool(c.get("consume_now", true)),
            "at_ms": Time.get_ticks_msec() - int(c.get("age_seconds", 0)) * 1000,
        }


## The catalog label for an item name, else the name itself.
func item_label(item_name: String) -> String:
    _ask_for_name_of(item_name)
    return str(catalog_labels.get(item_name.to_lower(), item_name))


# --- opening by itself ---------------------------------------------------------

## A seller posted an offer (the quote_posted frame). The box opens for one put
## to the player: addressed to them, or to nobody by name while the two of them
## are alone together. An open box shows it in its list.
func note_quote_posted(data: Dictionary) -> void:
    var me := _pc_id()
    var target := str(data.get("target_buyer_id", ""))
    var seller := str(data.get("seller_name", ""))
    if me == "" or str(data.get("seller_id", "")) == me:
        return
    if target != me and not (target == "" and _alone_with(seller)):
        return
    if visible:
        _send("quotes")
        return
    _want_auto("quotes", {"id": int(data.get("quote_id", 0)), "named": target == me})


func _alone_with(seller: String) -> bool:
    var here := recipients()
    return here.size() == 1 and _same(str(here[0]), seller)


func _want_auto(kind: String, what: Variant) -> void:
    if visible:
        return
    if _auto.is_empty():
        _auto = {"counters": [], "quotes": [], "asked": false}
    _auto[kind].append(what)
    _auto["at_ms"] = Time.get_ticks_msec()
    _auto["tries"] = 0
    if _auto_timer != null and _auto_timer.is_stopped():
        _auto_timer.start()


func _stop_auto() -> void:
    _auto = {}
    if _auto_timer != null:
        _auto_timer.stop()


## The player is in the middle of something: a half-written line, a repair game.
func _must_wait() -> bool:
    return host != null and host.has_method("pay_box_must_wait") and bool(host.pay_box_must_wait())


func _on_auto_tick() -> void:
    if _auto.is_empty() or visible or Time.get_ticks_msec() - int(_auto["at_ms"]) > AUTO_GIVE_UP_MS:
        _stop_auto()
        return
    if _must_wait():
        return
    var answers := visible_counters().filter(func(c): return _auto["counters"].has(int(c["ledger_id"])))
    if not answers.is_empty():
        _open_by_itself(str(answers[-1]["seller"]))
        return
    if _auto["quotes"].is_empty():
        _stop_auto()
        return
    # A quote: its terms are on pc/quotes only, so ask, and open on the answer.
    if not _auto["asked"]:
        _auto["asked"] = _send("quotes")


## The answer to the question _on_auto_tick asked. ok false: no answer came.
func _auto_quotes_came(ok: bool) -> void:
    if _auto.is_empty() or not _auto["asked"]:
        return
    _auto["asked"] = false
    if visible:
        _stop_auto()
        return
    var listed := {}
    for q in (visible_quotes() if ok else []):
        listed[int(q.get("quote_id", 0))] = q
    var seller := ""
    var unlisted: Array = []
    for want in _auto["quotes"]:
        if not listed.has(want["id"]):
            unlisted.append(want)
            continue
        var q: Dictionary = listed[want["id"]]
        # Somebody may have joined the two of them since it was posted.
        if not _is_quiet(q) and (want["named"] or _alone_with(str(q.get("seller", "")))):
            seller = str(q.get("seller", ""))
    if seller != "":
        # Began to type meanwhile: ask again on a later tick.
        if not _must_wait():
            _open_by_itself(seller)
        return
    _auto["quotes"] = unlisted
    _auto["tries"] += 1
    if unlisted.is_empty() or int(_auto["tries"]) >= AUTO_TRIES:
        _stop_auto()


func _is_quiet(q: Dictionary) -> bool:
    var key := quote_key(q)
    return _auto_quiet.has(key) and Time.get_ticks_msec() - int(_auto_quiet[key]) < AUTO_QUIET_MS


func _open_by_itself(seller: String) -> void:
    _words_of = seller
    _stop_auto()
    _auto_opened_ms = Time.get_ticks_msec()
    _show_box()
    # All that stands open now, not only what it opened for.
    _send("quotes")


func _tap_too_soon() -> bool:
    return Time.get_ticks_msec() - _auto_opened_ms < AUTO_TAP_GUARD_MS


## The same seller, goods and price: one offer, however often it is posted.
func quote_key(q: Dictionary) -> String:
    return "%s|%s|%d" % [str(q.get("seller", "")).to_lower(), quote_what(q), int(q.get("amount", 0))]


## The box covers the talk, so one that opened by itself repeats what the seller
## said last.
func words_text() -> String:
    if _words_of == "" or host == null:
        return ""
    var said := str(host.vendor_last_lines.get(_words_of, "")).strip_edges()
    if said == "":
        return ""
    if said.length() > WORDS_MAX:
        said = said.left(WORDS_MAX).strip_edges() + "…"
    return "%s: “%s”" % [_words_of, said]


# --- state the host owns -----------------------------------------------------

func _pc_id() -> String:
    return str(host.pc_actor_id) if host != null else ""


func _coins_held() -> int:
    return int(host.pc_coins) if host != null else 0


func recipients() -> Array:
    var out: Array = []
    if host == null:
        return out
    for m in host.huddle_members:
        if typeof(m) != TYPE_DICTIONARY:
            continue
        var n := str(m.get("name", ""))
        if n != "" and n != str(host.character_name) and not out.has(n):
            out.append(n)
    return out


func _mentions_of(seller: String) -> Array:
    var out: Array = []
    if host == null:
        return out
    var m = host.vendor_mentions.get(seller, [])
    if typeof(m) == TYPE_ARRAY or typeof(m) == TYPE_PACKED_STRING_ARRAY:
        for k in m:
            var s := str(k)
            if s != "" and not out.has(s):
                out.append(s)
    return out


## The pack rows the player can pay with now: {item, have, worn}. The engine says
## how many of each (tradeable); the good being bought does not pay for itself.
func pack_goods() -> Array:
    var out: Array = []
    if host == null:
        return out
    for row in host.pc_inventory:
        if typeof(row) != TYPE_DICTIONARY:
            continue
        var item := str(row.get("item_kind", ""))
        var have := int(row.get("tradeable", 0))
        if item == "" or have < 1 or _same(item, sel_item):
            continue
        var actions = row.get("actions", [])
        # The pack's own sign that a thing is worn: it can be taken off.
        out.append({"item": item, "have": have, "worn": typeof(actions) == TYPE_ARRAY and actions.has("remove")})
    return out


func tradeable(item: String) -> int:
    if host == null:
        return 0
    for row in host.pc_inventory:
        if typeof(row) == TYPE_DICTIONARY and _same(str(row.get("item_kind", "")), item):
            return int(row.get("tradeable", 0))
    return 0


func _heard_price(seller: String, item: String) -> int:
    if host == null:
        return 0
    var prices = host.vendor_mention_prices.get(seller, {})
    if typeof(prices) != TYPE_DICTIONARY:
        return 0
    return maxi(int(prices.get(item.to_lower(), 0)), 0)


func _dispo(item: String) -> String:
    return str(catalog_dispo.get(item.to_lower(), ""))


func _default_consume_now(item: String) -> bool:
    if item.to_lower() == "nights_stay":
        return false
    match _dispo(item):
        "eat_here":
            return true
        "take_home":
            return false
    return eat_here


static func _same(a: String, b: String) -> bool:
    return a.to_lower() == b.to_lower()


# --- what goes on the wire ---------------------------------------------------

## Take a quote: its terms verbatim (the fast path matches them exactly), with
## the player's have-it-here choice for a choice-class good. An eat_here-class
## good always settles eaten here for a player, whatever the quote proposed;
## a service or an unknown class sends the quote's own consume_now.
func take_body(q: Dictionary) -> Dictionary:
    var item := str(q.get("item", ""))
    var consume_now := bool(q.get("consume_now", false))
    var lines = q.get("lines", [])
    var bundle: bool = typeof(lines) == TYPE_ARRAY and lines.size() > 1
    # A good still to be made cannot be had here and now; a have-it-here take
    # of it would be refused for want of stock.
    if bool(q.get("make_to_order", false)):
        consume_now = false
    elif not bundle:
        match _dispo(item):
            "choice":
                consume_now = eat_here
            "eat_here":
                consume_now = true
            "take_home":
                consume_now = false
    return {
        "seller": str(q.get("seller", "")),
        "item": item,
        "qty": int(q.get("qty", 1)),
        "amount": int(q.get("amount", 0)),
        "consume_now": consume_now,
        "quote_id": int(q.get("quote_id", 0)),
    }


## Answer a counter with all the seller asks, coins and goods. Still a slow-path
## offer: the seller answers it on a later tick.
func counter_body(c: Dictionary) -> Dictionary:
    var body := {
        "seller": str(c.get("seller", "")),
        "item": str(c.get("item", "")),
        "qty": int(c.get("qty", 1)),
        "amount": int(c.get("amount", 0)),
        "consume_now": bool(c.get("consume_now", true)),
        "in_response_to": int(c.get("ledger_id", 0)),
    }
    if not c.get("pay_items", []).is_empty():
        body["pay_items"] = c["pay_items"].duplicate(true)
    return body


## The player's own offer. A room is never consumed on the spot; an
## eat_here-class good always is; otherwise the have-it-here choice.
func offer_body() -> Dictionary:
    var body := {
        "seller": sel_seller,
        "item": sel_item,
        "qty": qty,
        "amount": amount,
        "consume_now": _default_consume_now(sel_item),
    }
    if sel_item.to_lower() == "nights_stay" and days_ahead > 0:
        body["ready_in_days"] = days_ahead
    if not pay_goods.is_empty():
        body["pay_items"] = pay_goods.duplicate(true)
    return body


# --- offers page ---------------------------------------------------------------

## The quotes and counters with a card now: seller still here, the
## counter not too old to answer.
func visible_quotes() -> Array:
    var here := recipients()
    var out: Array = []
    for q in quotes:
        if typeof(q) != TYPE_DICTIONARY:
            continue
        if not _has_name(here, str(q.get("seller", ""))):
            continue
        out.append(q)
    return out


func visible_counters() -> Array:
    var here := recipients()
    var now := Time.get_ticks_msec()
    var out: Array = []
    for id in counters.keys():
        var c: Dictionary = counters[id]
        # Too old to answer, or the seller has gone: the counter is over.
        if now - int(c.get("at_ms", 0)) > COUNTER_WINDOW_MS or not _has_name(here, str(c.get("seller", ""))):
            _drop_counter(id)
            continue
        out.append(c)
    return out


static func _has_name(names: Array, n: String) -> bool:
    for x in names:
        if _same(str(x), n):
            return true
    return false


static func _name_in(names: Array, n: String) -> String:
    for x in names:
        if _same(str(x), n):
            return str(x)
    return n


## Spoken goods per seller, leaving out any the seller has a quote card for.
func spoken_goods() -> Array:
    var quoted := {}
    for q in visible_quotes():
        for item in _quote_items(q):
            quoted["%s|%s" % [str(q.get("seller", "")).to_lower(), item.to_lower()]] = true
    var out: Array = []
    for seller in recipients():
        var goods: Array = []
        for item in _mentions_of(seller):
            if not quoted.has("%s|%s" % [seller.to_lower(), item.to_lower()]):
                goods.append(item)
        if not goods.is_empty():
            out.append({"seller": seller, "items": goods})
    return out


func _rebuild_offers() -> void:
    for child in offers_box.get_children():
        offers_box.remove_child(child)
        child.queue_free()
    words_label.text = words_text()
    words_label.visible = words_label.text != ""
    for c in visible_counters():
        offers_box.add_child(_counter_card(c))
    var any_choice := false
    var spoken := spoken_goods()
    for seller in recipients():
        var rows: Array = []
        for q in visible_quotes():
            if not _same(str(q.get("seller", "")), seller):
                continue
            rows.append(_quote_row(q))
            if _quote_items(q).size() == 1 and _dispo(str(q.get("item", ""))) == "choice":
                any_choice = true
        for g in spoken:
            if g["seller"] == seller:
                for item in g["items"]:
                    rows.append(_spoken_row(seller, str(item)))
        if rows.is_empty():
            continue
        offers_box.add_child(_label(seller, 17, COLOR_TITLE))
        for r in rows:
            offers_box.add_child(_rule())
            offers_box.add_child(r)
    if offers_box.get_child_count() == 0:
        var lines := empty_lines()
        for i in lines.size():
            offers_box.add_child(_label(lines[i], 16 if i == 0 else 15, COLOR_TEXT if i == 0 else COLOR_DIM))
    offers_dispo_row.visible = any_choice
    give_button.visible = not recipients().is_empty()
    _fit_scroll.call_deferred()


## What the box says when nothing is on offer: the main line first, then the
## help. When the player's own innkeeper is here, a quiet last line says the
## room is already paid (LLM-38: the keeper "offers" a room the player holds,
## and the player looks here for it). The inn is not named — the keeper is
## right there, and the bare structure name reads "at Tavern".
func empty_lines() -> Array:
    var here := recipients()
    if here.is_empty():
        return ["There is nobody here to pay."]
    var lines: Array = ["Nobody here has offered you anything yet.", "Ask them what they sell — what they name will show here."]
    if host != null and typeof(host.pc_lodging) == TYPE_DICTIONARY and not host.pc_lodging.is_empty():
        var keeper := str(host.pc_lodging.get("keeper_name", ""))
        if keeper != "" and _has_name(here, keeper):
            var until := str(host.pc_lodging.get("until_label", ""))
            lines.append("Your room is paid %s." % until if until != "" else "Your room is paid.")
    return lines


func _counter_card(c: Dictionary) -> Control:
    var id := int(c.get("ledger_id", 0))
    var card := _card()
    var vb: VBoxContainer = card.get_child(0)
    vb.add_child(_label("An answer to your offer", 17, COLOR_TEXT))
    vb.add_child(_label(counter_text(c), 15, COLOR_DIM))
    if str(c.get("message", "")) != "" and _words_of == "":
        vb.add_child(_label("“%s”" % str(c["message"]), 15, COLOR_DIM))
    var short := counter_short(c)
    if short != "":
        vb.add_child(_label(short, 15, COLOR_ERROR))
    var row := HBoxContainer.new()
    row.add_theme_constant_override("separation", 8)
    var give := _button(counter_button_text(c), _on_counter_pay.bind(id), true)
    give.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    give.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
    give.disabled = short != ""
    row.add_child(give)
    row.add_child(_button("Not now", _on_counter_dismiss.bind(id)))
    vb.add_child(row)
    return card


func counter_text(c: Dictionary) -> String:
    return "%s asks %s for %s. You offered %s." % [str(c.get("seller", "")), _words_for(c.get("pay_items", []), int(c.get("amount", 0))),
        goods_count(str(c.get("item", "")), int(c.get("qty", 1))), str(c.get("original_payment", ""))]


func counter_button_text(c: Dictionary) -> String:
    var verb := "Pay" if c.get("pay_items", []).is_empty() else "Give"
    return "%s %s" % [verb, _words_for(c.get("pay_items", []), int(c.get("amount", 0)))]


## What the player lacks of all a counter asks, or "".
func counter_short(c: Dictionary) -> String:
    var parts: Array = []
    for g in c.get("pay_items", []):
        var lack := int(g["qty"]) - tradeable(str(g["item"]))
        if lack > 0:
            parts.append(goods_count(str(g["item"]), lack))
    var coins_lack := int(c.get("amount", 0)) - _coins_held()
    if coins_lack > 0:
        parts.append(_coins(coins_lack))
    return "" if parts.is_empty() else "You still need %s." % _and(parts)


## A posted quote: Buy pays it as it stands, Haggle opens the deal page on it.
func _quote_row(q: Dictionary) -> Control:
    var buttons: Array = []
    if can_haggle(q):
        buttons.append(_button("Haggle", _on_haggle.bind(q)))
    buttons.append(_button(quote_button_text(q), _on_take.bind(q), true))
    return _row(quote_what(q), quote_sub(q), buttons)


## An own offer is for one good, had now: not a bundle, not a thing still to be
## made.
func can_haggle(q: Dictionary) -> bool:
    return _quote_items(q).size() == 1 and not bool(q.get("make_to_order", false))


func _spoken_row(seller: String, item: String) -> Control:
    return _row(item_label(item), "spoken of", [_button(spoken_button_text(seller, item), _on_spoken_pressed.bind(seller, item))])


func spoken_button_text(seller: String, item: String) -> String:
    var unit := unit_price(seller, item)
    return "%s each" % _coins(unit) if unit > 0 else "Make an offer"


func _row(title: String, sub: String, buttons: Array) -> Control:
    var row := HBoxContainer.new()
    row.add_theme_constant_override("separation", 8)
    var words := VBoxContainer.new()
    words.add_theme_constant_override("separation", 0)
    words.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    words.size_flags_vertical = Control.SIZE_SHRINK_CENTER
    for l in [_label(title, 17, COLOR_TEXT), _label(sub, 14, COLOR_DIM)]:
        l.custom_minimum_size = Vector2.ZERO
        words.add_child(l)
    row.add_child(words)
    for b in buttons:
        b.size_flags_vertical = Control.SIZE_SHRINK_CENTER
        row.add_child(b)
    return row


func _rule() -> Control:
    var line := ColorRect.new()
    line.color = Color(0.42, 0.32, 0.19, 0.6)
    line.custom_minimum_size = Vector2(0, 1)
    return line


## The goods of a quote — every line of a bundle (LLM-101).
func _quote_items(q: Dictionary) -> Array:
    var out: Array = []
    var lines = q.get("lines", [])
    if typeof(lines) == TYPE_ARRAY:
        for ln in lines:
            if typeof(ln) == TYPE_DICTIONARY and str(ln.get("item", "")) != "":
                out.append(str(ln.get("item", "")))
    if out.is_empty() and str(q.get("item", "")) != "":
        out.append(str(q.get("item", "")))
    return out


## "Stew", "2× bowl of stew", "2× Blueberries + 2× Raspberries".
func quote_what(q: Dictionary) -> String:
    var parts: Array = []
    var lines = q.get("lines", [])
    if typeof(lines) == TYPE_ARRAY:
        for ln in lines:
            if typeof(ln) != TYPE_DICTIONARY:
                continue
            var label := str(ln.get("display_label", ""))
            if label == "":
                label = item_label(str(ln.get("item", "")))
            parts.append(_qty_phrase(label, int(ln.get("qty", 1))))
    if parts.is_empty():
        var label := str(q.get("display_label", ""))
        if label == "":
            label = item_label(str(q.get("item", "")))
        parts.append(_qty_phrase(label, int(q.get("qty", 1))))
    return " + ".join(parts)


## "to eat here · for you", under the seller's name. A choice-class good carries
## no disposition — the have-it-here choice below the list governs it.
func quote_sub(q: Dictionary) -> String:
    var parts: Array = []
    var item := str(q.get("item", ""))
    var bundle := _quote_items(q).size() > 1
    var dispo := _dispo(item)
    if bundle:
        parts.append("to eat here" if bool(q.get("consume_now", false)) else "to take home")
    elif item.to_lower() == "nights_stay" or dispo == "tonight":
        parts.append("for tonight")
    elif dispo == "eat_here":
        parts.append("to eat here")
    elif dispo == "take_home":
        parts.append("to take home")
    elif dispo == "":
        parts.append("to eat here" if bool(q.get("consume_now", false)) else "to take home")
    # Said before the player pays: the coin goes now, the goods when made.
    if bool(q.get("make_to_order", false)):
        parts = ["made to order", "pay now, yours when ready"]
    if bool(q.get("targeted", false)):
        parts.append("for you")
    return " · ".join(parts)


func quote_button_text(q: Dictionary) -> String:
    var verb := "Book" if str(q.get("item", "")).to_lower() == "nights_stay" else "Buy"
    if bool(q.get("make_to_order", false)):
        verb = "Order"
    return "%s, %s" % [verb, _coins(int(q.get("amount", 0)))]


func _on_take(q: Dictionary) -> void:
    if _tap_too_soon():
        return
    if int(q.get("amount", 0)) > _coins_held():
        _set_status("You only have %s." % _coins(_coins_held()))
        return
    _busy_what = quote_what(q)
    _post_pay(take_body(q), "take", str(q.get("seller", "")), 0)


func _on_counter_pay(ledger_id: int) -> void:
    var c: Dictionary = counters.get(ledger_id, {})
    if c.is_empty() or _tap_too_soon():
        return
    var short := counter_short(c)
    if short != "":
        _set_status(short)
        return
    _post_pay(counter_body(c), "counter", str(c.get("seller", "")), ledger_id)


func _on_counter_dismiss(ledger_id: int) -> void:
    _drop_counter(ledger_id)
    _rebuild_offers()


func _on_spoken_pressed(seller: String, item: String) -> void:
    start_deal(seller, item)


func _on_haggle(q: Dictionary) -> void:
    start_deal(str(q.get("seller", "")), str(q.get("item", "")), int(q.get("qty", 1)), int(q.get("amount", 1)))


func _on_give_pressed() -> void:
    start_give("")


# --- deal page -----------------------------------------------------------------

## Open the deal page on one good of one seller. for_qty and for_amount start it
## at a quote's own terms; without them it is one at the price heard, or 1 coin.
func start_deal(seller: String, item: String, for_qty: int = 1, for_amount: int = 0) -> void:
    sel_seller = seller
    sel_item = item
    qty = maxi(for_qty, 1)
    var unit := unit_price(seller, item)
    amount = for_amount if for_amount > 0 else maxi(unit * qty, 1)
    days_ahead = 0
    pay_goods = []
    _goods_cut = false
    pack_flow.visible = false
    _set_status("")
    _show_page(Page.DEAL)


## The seller's price for one unit: a single-good quote's price per unit when
## it divides evenly, else the price heard in conversation, else 0 (unknown).
func unit_price(seller: String, item: String) -> int:
    for q in visible_quotes():
        if not _same(str(q.get("seller", "")), seller):
            continue
        var items := _quote_items(q)
        if items.size() != 1 or not _same(str(items[0]), item):
            continue
        var n := maxi(int(q.get("qty", 1)), 1)
        var total := int(q.get("amount", 0))
        if total > 0 and total % n == 0:
            return total / n
    return _heard_price(seller, item)


## Goods and coins in words, "1 bag of flour and 1 coin", or "" for nothing. Made
## from the very goods and coins that are sent, so a button never says less.
func _words_for(goods: Array, coins: int) -> String:
    var parts: Array = goods.map(func(g): return goods_count(str(g["item"]), int(g["qty"])))
    if coins > 0:
        parts.append(_coins(coins))
    return _and(parts)


func give_words() -> String:
    return _words_for(pay_goods, amount)


func send_text() -> String:
    var give := give_words()
    if give == "":
        return "Choose what you give"
    return "Offer %s for %s" % [give, goods_count(sel_item, qty)]


func price_hint_text() -> String:
    if amount > _coins_held():
        return "You only have %s." % _coins(_coins_held())
    var unit := unit_price(sel_seller, sel_item)
    if unit <= 0:
        return "They haven't named a price. They may say no, or ask for more."
    var ask := unit * qty
    if not pay_goods.is_empty():
        return "The asking price is %s. They may say no, or ask for more." % _coins(ask)
    if amount == ask:
        return "%s in all — the asking price." % _coins(amount)
    if amount < ask:
        return "Less than the asking price of %s. They may say no." % _coins(ask)
    return "More than the asking price of %s." % _coins(ask)


func _rebuild_deal_page() -> void:
    if not _seller_here():
        return
    title_label.text = "Deal with %s" % sel_seller
    get_label.text = item_label(sel_item)
    _keep_goods_held()
    _rebuild_goods()
    _sync_deal_values()


## The seller left: there is no deal to make. Back to the list, saying why.
func _seller_here() -> bool:
    if _has_name(recipients(), sel_seller):
        return true
    var gone := sel_seller
    _show_page(Page.OFFERS)
    _set_status("%s has gone." % gone)
    return false


## The pack changed: an offer holds no more of a good than can be given now. Says
## so, and holds the next send back: the button may change under the finger.
func _keep_goods_held() -> void:
    var before := pay_goods.duplicate(true)
    for g in pay_goods:
        g["qty"] = mini(int(g["qty"]), tradeable(str(g["item"])))
    pay_goods = pay_goods.filter(func(g): return int(g["qty"]) > 0)
    if pay_goods != before:
        _goods_cut = true
        _set_status(GOODS_CUT)


## A line per good given. The lines are rebuilt only when the goods or the most
## of one change, so a count being typed keeps its field.
func _rebuild_goods() -> void:
    var want := {}
    for g in pay_goods:
        want[str(g["item"])] = tradeable(str(g["item"]))
    var have := {}
    for item in goods_steppers:
        have[item] = goods_steppers[item]["hi"]
    if want.keys() != have.keys() or want != have:
        for child in goods_box.get_children():
            goods_box.remove_child(child)
            child.queue_free()
        goods_steppers = {}
        for g in pay_goods:
            var item := str(g["item"])
            var s := _stepper(0, want[item], _on_good_qty.bind(item))
            goods_steppers[item] = s
            goods_box.add_child(_counted(_pack_text(item), s))
    var left := pack_goods().filter(func(p): return not want.has(p["item"]))
    for child in pack_flow.get_children():
        pack_flow.remove_child(child)
        child.queue_free()
    for p in left:
        var b := _chip(_pack_text(p["item"]))
        b.toggle_mode = false
        b.pressed.connect(_on_add_good.bind(p["item"]))
        pack_flow.add_child(b)
    var room := pay_goods.size() < PAY_GOODS_MAX
    add_good_button.visible = not left.is_empty() and room and not pack_flow.visible
    if left.is_empty() or not room:
        pack_flow.visible = false


## "Flour (you have 2)", "Duck pendant (you are wearing it)".
func _pack_text(item: String) -> String:
    for p in pack_goods():
        if _same(p["item"], item):
            return "%s (%s)" % [item_label(item), "you are wearing it" if p["worn"] else "you have %d" % p["have"]]
    return item_label(item)


## The parts that change on every tap, without rebuilding the lines.
func _sync_deal_values() -> void:
    _set_stepper(qty_stepper, qty)
    _set_stepper(amount_stepper, amount)
    _set_stepper(night_stepper, days_ahead)
    for g in pay_goods:
        _set_stepper(goods_steppers.get(str(g["item"]), {}), int(g["qty"]))
    var booking := sel_item.to_lower() == "nights_stay"
    night_row.visible = booking
    offer_dispo_row.visible = not booking and not (_dispo(sel_item) in ["eat_here", "take_home"])
    price_hint.text = price_hint_text()
    price_hint.add_theme_color_override("font_color", COLOR_ERROR if amount > _coins_held() else COLOR_DIM)
    send_button.text = send_text()
    _fit_scroll.call_deferred()


func _on_open_pack() -> void:
    pack_flow.visible = true
    _rebuild_goods()
    _fit_scroll.call_deferred()


func _on_add_good(item: String) -> void:
    pay_goods.append({"item": item, "qty": 1})
    pack_flow.visible = false
    _rebuild_goods()
    _sync_deal_values()


func _on_good_qty(v: int, item: String) -> void:
    for g in pay_goods:
        if g["item"] == item:
            g["qty"] = v
    if v == 0:
        pay_goods = pay_goods.filter(func(g): return int(g["qty"]) > 0)
        _rebuild_goods()
    _sync_deal_values()


func _on_qty(v: int) -> void:
    qty = v
    var unit := unit_price(sel_seller, sel_item)
    # Goods are part of the price now, so the coins are the player's to set.
    if unit > 0 and pay_goods.is_empty():
        amount = clampi(unit * qty, 1, 999)
    _sync_deal_values()


func _on_amount(v: int) -> void:
    amount = v
    _sync_deal_values()


func _on_night(v: int) -> void:
    days_ahead = v
    _sync_deal_values()


func _on_send() -> void:
    if not _seller_here():
        return
    _keep_goods_held()
    if _goods_cut:
        # Changed under the player: show what is left, send nothing yet.
        _rebuild_deal_page()
        _goods_cut = false
        _set_status(GOODS_CUT)
        return
    if give_words() == "":
        _set_status("Offer some coins, some goods, or both.")
        return
    if amount > _coins_held():
        _set_status("You only have %s." % _coins(_coins_held()))
        return
    _post_pay(offer_body(), "offer", sel_seller, 0)


# --- give page -----------------------------------------------------------------

## Open the give page. An empty name keeps the last one if still here, else the
## first person here. The "what for" line starts empty on each open.
func start_give(to: String) -> void:
    var here := recipients()
    if to == "" or not _has_name(here, to):
        to = give_to if _has_name(here, give_to) else (str(here[0]) if not here.is_empty() else "")
    give_to = _name_in(here, to)
    give_amount = 1
    give_for_field.text = ""
    _set_status("")
    _show_page(Page.GIVE)


## {recipient, amount} plus "for" when the player wrote one.
func give_body() -> Dictionary:
    var body := {"recipient": give_to, "amount": give_amount}
    var why := " ".join(give_for_field.text.split(" ", false)).strip_edges()
    if why != "":
        body["for"] = why
    return body


func give_text() -> String:
    if give_to == "":
        return "Give coins"
    return "Give %s %s" % [give_to, _coins(give_amount)]


func _rebuild_give_page() -> void:
    var here := recipients()
    if not _has_name(here, give_to):
        give_to = str(here[0]) if not here.is_empty() else ""
    _fill_chips(give_who_flow, here, give_to, func(n: String) -> String: return n, _on_give_who)
    _sync_give_values()


func _sync_give_values() -> void:
    _set_stepper(give_amount_stepper, give_amount)
    var short := give_amount > _coins_held()
    give_hint.text = "You only have %s." % _coins(_coins_held()) if short else "They keep it. Nothing is bought."
    give_hint.add_theme_color_override("font_color", COLOR_ERROR if short else COLOR_DIM)
    give_send_button.text = give_text()


func _on_give_who(n: String) -> void:
    give_to = n
    _rebuild_give_page()


func _on_give_amount(v: int) -> void:
    give_amount = v
    _sync_give_values()


func _on_give_send() -> void:
    var chosen := give_to
    _rebuild_give_page()
    if give_to != chosen:
        _set_status("%s has gone. Check who you give to and send again." % chosen if chosen != "" else "There is nobody here to give to.")
        return
    if give_to == "":
        _set_status("There is nobody here to give to.")
        return
    if give_amount > _coins_held():
        _set_status("You only have %s." % _coins(_coins_held()))
        return
    if _busy:
        _set_status("Your last offer is still on its way.")
        return
    _busy = true
    _busy_kind = "give"
    _busy_seller = give_to
    _busy_counter = give_amount
    _busy_gen = _open_gen
    _set_status("Sending…")
    if not _send("give", give_body()):
        _busy = false
        _set_status("The coins could not be sent. Try again.")


# --- sending -------------------------------------------------------------------

func _post_pay(body: Dictionary, kind: String, seller: String, counter_id: int) -> void:
    if _busy:
        _set_status("Your last offer is still on its way.")
        return
    _busy = true
    _busy_kind = kind
    _busy_seller = seller
    _busy_counter = counter_id
    _busy_gen = _open_gen
    _set_status("Sending…")
    if not _send("pay", body):
        _busy = false
        _set_status("The offer could not be sent. Try again.")


func _send(route: String, body: Dictionary = {}) -> bool:
    if route == "quotes":
        _quotes_asked_ms = Time.get_ticks_msec()
    if send_hook.is_valid():
        send_hook.call(route, body)
        return true
    _ensure_http()
    match route:
        "pay":
            return _http_pay.request(Auth.api_base + "/api/village/pc/pay",
                Auth.auth_headers(), HTTPClient.METHOD_POST, JSON.stringify(body)) == OK
        "give":
            return _http_give.request(Auth.api_base + "/api/village/pc/give",
                Auth.auth_headers(), HTTPClient.METHOD_POST, JSON.stringify(body)) == OK
        "quotes":
            # An older answer must never fill a newer open's cards.
            if _http_quotes.get_http_client_status() != HTTPClient.STATUS_DISCONNECTED:
                _http_quotes.cancel_request()
            return _http_quotes.request(Auth.api_base + "/api/village/pc/quotes",
                Auth.auth_headers(false), HTTPClient.METHOD_GET) == OK
        "items":
            return _http_items.request(Auth.api_base + "/api/village/items",
                Auth.auth_headers(false), HTTPClient.METHOD_GET) == OK
    return false


func _ensure_http() -> void:
    if _http_pay != null:
        return
    _http_pay = HTTPRequest.new()
    _http_pay.timeout = 15.0
    add_child(_http_pay)
    _http_pay.request_completed.connect(_on_pay_response)
    _http_quotes = HTTPRequest.new()
    _http_quotes.timeout = 15.0
    add_child(_http_quotes)
    _http_quotes.request_completed.connect(_on_quotes_response)
    _http_items = HTTPRequest.new()
    _http_items.timeout = 15.0
    add_child(_http_items)
    _http_items.request_completed.connect(_on_items_response)
    _http_give = HTTPRequest.new()
    _http_give.timeout = 15.0
    add_child(_http_give)
    _http_give.request_completed.connect(_on_give_response)


## Fetched once: names, labels and disposition classes are boot-fixed server
## side. A failed fetch retries on the next open.
func _ensure_catalog() -> void:
    if _catalog_requested:
        return
    _catalog_requested = _send("items")


## A good that is not in the catalog has come since: somebody has brought it from another
## village (LLM-1683). So the catalog is asked for again, once for each such good while the box
## is open.
func _ask_for_name_of(item: String) -> void:
    var n := item.to_lower()
    if n == "" or catalog_labels.is_empty() or catalog_labels.has(n) or _asked_names.has(n):
        return
    if _send("items"): # not while another answer is on its way
        _asked_names[n] = true


## The body as JSON, or null. A JSON instance parses quietly; the static
## JSON.parse_string logs an engine error for an empty or broken body.
static func _parse(body: PackedByteArray) -> Variant:
    var json := JSON.new()
    if json.parse(body.get_string_from_utf8()) != OK:
        return null
    return json.data


func _on_pay_response(result: int, code: int, _h: PackedStringArray, body: PackedByteArray) -> void:
    # Only the pay this box sent; a late answer after a reset is dropped.
    if not _busy or _busy_kind == "give":
        return
    var kind := _busy_kind
    _busy = false
    _busy_kind = ""
    if result != HTTPRequest.RESULT_SUCCESS:
        _set_status("The offer did not reach them. Try again.")
        return
    var parsed = _parse(body)
    if code < 200 or code >= 300:
        var msg := "Something went wrong (%d)." % code
        if typeof(parsed) == TYPE_DICTIONARY and str(parsed.get("error", "")) != "":
            msg = _sentence(str(parsed.get("error", "")))
        _set_status(msg)
        # A refused take means the card went stale (taken, expired, moved on).
        if kind == "take":
            _send("quotes")
        return
    # pc/pay answers {ledger_id, state, fast_path}; without a state the
    # outcome is unknown, so the box stays open rather than claim a pay.
    var state := ""
    if typeof(parsed) == TYPE_DICTIONARY:
        var raw_state = parsed.get("state", null)
        if typeof(raw_state) == TYPE_STRING:
            state = raw_state.strip_edges()
    if state == "":
        _set_status("The answer was unclear. Check the talk log before you pay again.")
        return
    if kind == "counter":
        _drop_counter(_busy_counter)
    if state == "pending":
        offer_pending.emit(_busy_seller)
    # Only a quote take can settle as a commission; a counter answer is a
    # slow-path offer the seller accepts later.
    if kind == "take" and typeof(parsed) == TYPE_DICTIONARY and bool(parsed.get("commissioned", false)):
        commissioned.emit(_busy_seller, _busy_what)
    _busy_what = ""
    # The player may have closed the box and opened it again since; that
    # newer open stays.
    # A deal was made: nothing the box showed is turned down.
    if _busy_gen == _open_gen and visible:
        _hide()
    paid.emit()


## pc/give answers {recipient, amount, coins}. The gift is final on any 2xx —
## coins move at once, nothing waits on an answer.
func _on_give_response(result: int, code: int, _h: PackedStringArray, body: PackedByteArray) -> void:
    if not _busy or _busy_kind != "give":
        return
    var to := _busy_seller
    var amount_given := _busy_counter
    _busy = false
    _busy_kind = ""
    if result != HTTPRequest.RESULT_SUCCESS:
        # The engine may have moved the coins before the answer was lost: re-read
        # the purse so the count is right before the player tries again.
        _set_status("No answer came back. Check your coins and the talk log before you give again.")
        paid.emit()
        return
    if code < 200 or code >= 300:
        var parsed = _parse(body)
        var msg := "Something went wrong (%d)." % code
        if typeof(parsed) == TYPE_DICTIONARY and str(parsed.get("error", "")) != "":
            msg = _sentence(str(parsed.get("error", "")))
        _set_status(msg)
        return
    if _busy_gen == _open_gen:
        close()
    gave.emit(to, amount_given)
    paid.emit()


func _on_quotes_response(result: int, code: int, _h: PackedStringArray, body: PackedByteArray) -> void:
    var parsed = _parse(body) if result == HTTPRequest.RESULT_SUCCESS and code == 200 else null
    if typeof(parsed) != TYPE_DICTIONARY or typeof(parsed.get("quotes", null)) != TYPE_ARRAY:
        _auto_quotes_came(false)
        return
    quotes = parsed["quotes"]
    _sync_counters(parsed.get("counters", []))
    refresh()
    _auto_quotes_came(true)


func _on_items_response(result: int, code: int, _h: PackedStringArray, body: PackedByteArray) -> void:
    var parsed = _parse(body) if result == HTTPRequest.RESULT_SUCCESS and code == 200 else null
    if typeof(parsed) != TYPE_ARRAY:
        _catalog_requested = false
        return
    set_catalog(parsed)


func set_catalog(entries: Array) -> void:
    _catalog_requested = true
    catalog_labels.clear()
    catalog_dispo.clear()
    catalog_one.clear()
    catalog_many.clear()
    for e in entries:
        if typeof(e) != TYPE_DICTIONARY:
            continue
        var n := str(e.get("name", "")).strip_edges()
        if n == "":
            continue
        var label := str(e.get("display_label", "")).strip_edges()
        catalog_labels[n.to_lower()] = label if label != "" else n
        var d := str(e.get("disposition", "")).strip_edges()
        if d != "":
            catalog_dispo[n.to_lower()] = d
        for pair in [[catalog_one, "one"], [catalog_many, "many"]]:
            var noun := str(e.get(pair[1], "")).strip_edges()
            if noun != "":
                pair[0][n.to_lower()] = noun
    refresh()


# --- building ------------------------------------------------------------------

func _build_ui() -> void:
    root = Control.new()
    root.set_anchors_preset(Control.PRESET_FULL_RECT)
    root.mouse_filter = Control.MOUSE_FILTER_STOP
    add_child(root)

    backdrop = ColorRect.new()
    backdrop.set_anchors_preset(Control.PRESET_FULL_RECT)
    backdrop.mouse_filter = Control.MOUSE_FILTER_STOP
    root.add_child(backdrop)

    frame = MarginContainer.new()
    frame.set_anchors_preset(Control.PRESET_FULL_RECT)
    frame.mouse_filter = Control.MOUSE_FILTER_IGNORE
    root.add_child(frame)

    sheet = PanelContainer.new()
    sheet.theme = _build_theme()
    frame.add_child(sheet)

    var pad := MarginContainer.new()
    for side in ["margin_left", "margin_right"]:
        pad.add_theme_constant_override(side, 16)
    pad.add_theme_constant_override("margin_top", 14)
    pad.add_theme_constant_override("margin_bottom", 14)
    sheet.add_child(pad)

    var vb := VBoxContainer.new()
    vb.add_theme_constant_override("separation", 10)
    pad.add_child(vb)

    var header := HBoxContainer.new()
    title_label = _label("Pay", 22, COLOR_TITLE)
    title_label.autowrap_mode = TextServer.AUTOWRAP_OFF
    title_label.custom_minimum_size = Vector2.ZERO
    title_label.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    header.add_child(title_label)
    coins_label = _label("", 15, COLOR_DIM)
    coins_label.autowrap_mode = TextServer.AUTOWRAP_OFF
    coins_label.custom_minimum_size = Vector2.ZERO
    coins_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_RIGHT
    header.add_child(coins_label)
    vb.add_child(header)

    _build_offers_page(vb)
    _build_deal_page(vb)
    _build_give_page(vb)

    status_label = _label("", 15, COLOR_ERROR)
    vb.add_child(status_label)
    status_label.visible = false
    for box in [offers_page, deal_page, give_page]:
        box.size_flags_vertical = Control.SIZE_EXPAND_FILL
    get_viewport().size_changed.connect(func(): _layout.call_deferred())
    _layout()


# --- where the box stands -------------------------------------------------------

## On a phone held upright the box takes the talk panel's place: edge to edge,
## from under the room window to the bottom of the screen, so the room and the
## seller in it stay in view. With no room open it is as tall as its content.
## Anywhere else it stands in the middle over the dimmed screen.
func _layout() -> void:
    if sheet == null:
        return
    var docked := OrientationGuard.is_upright()
    var tall: float = get_viewport().get_visible_rect().size.y
    var keyboard := ceilf(_keyboard_covers * tall)
    # Over the phone's keyboard the box needs the room's height too.
    var top := _room_bottom() if docked and keyboard == 0.0 else 0.0
    frame.add_theme_constant_override("margin_top", int(top))
    frame.add_theme_constant_override("margin_bottom", int(keyboard))
    backdrop.color = Color(0, 0, 0, 0.0 if docked else 0.5)
    if docked:
        sheet.custom_minimum_size = Vector2.ZERO
        sheet.size_flags_horizontal = Control.SIZE_FILL
        sheet.size_flags_vertical = Control.SIZE_FILL if top > 0.0 else Control.SIZE_SHRINK_END
        var flat: StyleBoxFlat = sheet.theme.get_stylebox("panel", "PanelContainer").duplicate()
        flat.corner_radius_bottom_left = 0
        flat.corner_radius_bottom_right = 0
        flat.border_width_bottom = 0
        flat.shadow_size = 0
        # The talk is right behind it: none of it may show through.
        flat.bg_color.a = 1.0
        sheet.add_theme_stylebox_override("panel", flat)
    else:
        # Wide enough for a good's name beside its buttons, at the touch text size too.
        sheet.custom_minimum_size = Vector2(OrientationGuard.text_size(430), 0)
        sheet.size_flags_horizontal = Control.SIZE_SHRINK_CENTER
        sheet.size_flags_vertical = Control.SIZE_SHRINK_CENTER
        sheet.remove_theme_stylebox_override("panel")
    _fit_scroll.call_deferred()


## The y just under the room window, 0 with no room open.
func _room_bottom() -> float:
    return float(host.pay_box_top()) if host != null and host.has_method("pay_box_top") else 0.0


## Keep the box above the phone's keyboard while the player writes in it.
func _process(_delta: float) -> void:
    if not visible or not OrientationGuard.is_touch():
        return
    var covers := 0.0
    if give_for_field.has_focus():
        covers = float(host.keyboard_share.call()) if host != null and "keyboard_share" in host else PhoneKeyboard.share()
    if absf(covers - _keyboard_covers) > 0.002:
        _keyboard_covers = covers
        _layout()


## The status line takes no room while empty.
func _set_status(text: String) -> void:
    status_label.text = text
    status_label.visible = text != ""


func _build_offers_page(parent: Control) -> void:
    offers_page = VBoxContainer.new()
    offers_page.add_theme_constant_override("separation", 10)
    parent.add_child(offers_page)
    words_label = _label("", 16, COLOR_TEXT)
    offers_page.add_child(words_label)

    offers_scroll = ScrollContainer.new()
    offers_scroll.horizontal_scroll_mode = ScrollContainer.SCROLL_MODE_DISABLED
    offers_page.add_child(offers_scroll)
    offers_box = VBoxContainer.new()
    offers_box.add_theme_constant_override("separation", 8)
    offers_box.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    offers_scroll.add_child(_beside_bar(offers_box))
    offers_box.minimum_size_changed.connect(func(): _fit_scroll.call_deferred())

    offers_dispo_row = _dispo_row()
    offers_page.add_child(offers_dispo_row)

    var buttons := HBoxContainer.new()
    buttons.add_theme_constant_override("separation", 8)
    offers_page.add_child(buttons)
    give_button = _button("Give coins", _on_give_pressed)
    give_button.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    buttons.add_child(give_button)
    var close_button := _button("Close", close)
    close_button.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    buttons.add_child(close_button)


func _build_deal_page(parent: Control) -> void:
    deal_page = VBoxContainer.new()
    deal_page.add_theme_constant_override("separation", 8)
    parent.add_child(deal_page)

    deal_scroll = ScrollContainer.new()
    deal_scroll.horizontal_scroll_mode = ScrollContainer.SCROLL_MODE_DISABLED
    deal_page.add_child(deal_scroll)
    deal_box = VBoxContainer.new()
    deal_box.add_theme_constant_override("separation", 8)
    deal_box.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    deal_scroll.add_child(_beside_bar(deal_box))
    deal_box.minimum_size_changed.connect(func(): _fit_scroll.call_deferred())

    deal_box.add_child(_label("You get", 15, COLOR_DIM))
    qty_stepper = _stepper(1, 99, _on_qty)
    var get_row := _counted("", qty_stepper)
    get_label = get_row.get_child(0)
    deal_box.add_child(get_row)
    offer_dispo_row = _dispo_row()
    deal_box.add_child(offer_dispo_row)
    night_stepper = _stepper(0, 30, _on_night, func(v: int) -> String:
        return "Tonight" if v == 0 else ("In 1 day" if v == 1 else "In %d days" % v))
    night_row = _titled("Which night", night_stepper["row"])
    deal_box.add_child(night_row)

    deal_box.add_child(_rule())
    deal_box.add_child(_label("You give", 15, COLOR_DIM))
    amount_stepper = _stepper(0, 999, _on_amount)
    deal_box.add_child(_counted("Coins", amount_stepper))
    goods_box = VBoxContainer.new()
    goods_box.add_theme_constant_override("separation", 8)
    deal_box.add_child(goods_box)
    add_good_button = _button("Add something from your pack", _on_open_pack)
    deal_box.add_child(add_good_button)
    pack_flow = _flow()
    pack_flow.visible = false
    deal_box.add_child(pack_flow)

    price_hint = _label("", 15, COLOR_DIM)
    deal_page.add_child(price_hint)
    send_button = _button("Make an offer", _on_send, true)
    send_button.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
    deal_page.add_child(send_button)
    deal_page.add_child(_label("You can't take an offer back. It stands until they answer, or for 3 minutes.", 14, COLOR_DIM))
    var back := _button("Back", func(): _show_page(Page.OFFERS))
    deal_page.add_child(back)


## A line with a name on the left and its stepper on the right.
func _counted(text: String, stepper: Dictionary) -> Control:
    var row := HBoxContainer.new()
    row.add_theme_constant_override("separation", 8)
    var l := _label(text, 17, COLOR_TEXT)
    l.custom_minimum_size = Vector2.ZERO
    l.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    l.size_flags_vertical = Control.SIZE_SHRINK_CENTER
    row.add_child(l)
    row.add_child(stepper["row"])
    return row


func _build_give_page(parent: Control) -> void:
    give_page = VBoxContainer.new()
    give_page.add_theme_constant_override("separation", 8)
    parent.add_child(give_page)

    give_page.add_child(_label("Who", 15, COLOR_DIM))
    give_who_flow = _flow()
    give_page.add_child(give_who_flow)

    give_amount_stepper = _stepper(1, 999, _on_give_amount)
    give_page.add_child(_titled("How much (coins)", give_amount_stepper["row"]))

    give_for_field = LineEdit.new()
    give_for_field.max_length = GIVE_FOR_MAX
    give_for_field.placeholder_text = "A gift, a debt paid back…"
    give_for_field.custom_minimum_size = Vector2(0, TAP_H)
    give_page.add_child(_titled("What for? (if you like)", give_for_field))

    give_send_button = _button("Give coins", _on_give_send, true)
    give_send_button.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
    give_page.add_child(give_send_button)
    give_hint = _label("They keep it. Nothing is bought.", 14, COLOR_DIM)
    give_page.add_child(give_hint)

    var back := _button("Back", func(): _show_page(Page.OFFERS))
    back.size_flags_horizontal = Control.SIZE_SHRINK_CENTER
    give_page.add_child(back)


func _show_page(p: Page) -> void:
    page = p
    offers_page.visible = p == Page.OFFERS
    deal_page.visible = p == Page.DEAL
    give_page.visible = p == Page.GIVE
    match p:
        Page.OFFERS:
            title_label.text = "Pay"
        Page.DEAL:
            title_label.text = "Deal with %s" % sel_seller
        Page.GIVE:
            title_label.text = "Give coins"
    _sync_dispo_buttons()
    _rebuild_coins()
    match p:
        Page.OFFERS:
            _rebuild_offers()
        Page.DEAL:
            _rebuild_deal_page()
        Page.GIVE:
            _rebuild_give_page()


func _rebuild_coins() -> void:
    coins_label.text = "You have %s" % _coins(_coins_held())


## A list scrolls when it is taller than its share of the free height. Under a room
## window the box has its height already, and the list takes what the buttons leave.
func _fit_scroll() -> void:
    if offers_box == null or deal_box == null or not is_inside_tree():
        return
    var filled := sheet.size_flags_vertical == Control.SIZE_FILL
    var tall: float = get_viewport().get_visible_rect().size.y * (1.0 - _keyboard_covers)
    for part in [[offers_scroll, offers_box, 0.55], [deal_scroll, deal_box, 0.5]]:
        var scroll: ScrollContainer = part[0]
        var want: float = part[1].get_combined_minimum_size().y
        var cap := maxf(160.0, tall * float(part[2]))
        scroll.size_flags_vertical = Control.SIZE_EXPAND_FILL if filled else Control.SIZE_FILL
        scroll.custom_minimum_size.y = minf(want, 160.0 if filled else cap)
    # Known once the lists have their height.
    if not get_tree().process_frame.is_connected(_fit_gutters):
        get_tree().process_frame.connect(_fit_gutters, CONNECT_ONE_SHOT)


## Room between the buttons and the scroll bar, when there is one.
func _fit_gutters() -> void:
    for part in [[offers_scroll, offers_box], [deal_scroll, deal_box]]:
        var bar: bool = part[1].get_combined_minimum_size().y > part[0].size.y + 0.5
        part[1].get_parent().add_theme_constant_override("margin_right", 8 if bar else 0)


func _beside_bar(box: Control) -> MarginContainer:
    var m := MarginContainer.new()
    m.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    m.add_child(box)
    return m


## "Have it here, or take it home?" — one choice, shown on both pages.
func _dispo_row() -> Control:
    var vb := VBoxContainer.new()
    vb.add_theme_constant_override("separation", 4)
    vb.add_child(_label("Have it here, or take it home?", 15, COLOR_DIM))
    var row := HBoxContainer.new()
    row.add_theme_constant_override("separation", 0)
    var group := ButtonGroup.new()
    group.allow_unpress = false
    var here := _chip("Have it here")
    var home := _chip("Take it home")
    for b in [here, home]:
        b.button_group = group
        b.size_flags_horizontal = Control.SIZE_EXPAND_FILL
        row.add_child(b)
    here.pressed.connect(_set_eat_here.bind(true))
    home.pressed.connect(_set_eat_here.bind(false))
    vb.add_child(row)
    _dispo_buttons.append([here, home])
    return vb


func _set_eat_here(v: bool) -> void:
    eat_here = v
    _sync_dispo_buttons()


func _sync_dispo_buttons() -> void:
    for pair in _dispo_buttons:
        pair[0].set_pressed_no_signal(eat_here)
        pair[1].set_pressed_no_signal(not eat_here)


## One chip per name; the selected one shows pressed. Rebuilt on each change.
func _fill_chips(flow: HFlowContainer, names: Array, selected: String, text_of: Callable, on_pick: Callable) -> void:
    for child in flow.get_children():
        flow.remove_child(child)
        child.queue_free()
    var group := ButtonGroup.new()
    group.allow_unpress = false
    for n in names:
        var b := _chip(text_of.call(str(n)))
        b.button_group = group
        b.set_pressed_no_signal(_same(str(n), selected))
        b.pressed.connect(on_pick.bind(str(n)))
        flow.add_child(b)


func _stepper(lo: int, hi: int, on_change: Callable, fmt: Callable = Callable()) -> Dictionary:
    var row := HBoxContainer.new()
    row.add_theme_constant_override("separation", 4)
    # An en dash, not U+2212: IM Fell has no minus sign, and the web build
    # has no system font to fall back on (it drew a box).
    var minus := _button("–", Callable())
    var plus := _button("+", Callable())
    for b in [minus, plus]:
        b.custom_minimum_size = Vector2(TAP_H, TAP_H)
    var field := LineEdit.new()
    field.alignment = HORIZONTAL_ALIGNMENT_CENTER
    field.custom_minimum_size = Vector2(56, TAP_H)
    field.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    # On a touch screen a field that types would raise the keyboard over the box:
    # there the buttons count, and go on counting while they are held.
    field.editable = not fmt.is_valid() and not OrientationGuard.is_touch()
    if not field.editable:
        field.focus_mode = Control.FOCUS_NONE
        field.mouse_filter = Control.MOUSE_FILTER_IGNORE
    field.virtual_keyboard_type = LineEdit.KEYBOARD_TYPE_NUMBER
    row.add_child(minus)
    row.add_child(field)
    row.add_child(plus)
    var s := {"row": row, "field": field, "lo": lo, "hi": hi, "fmt": fmt, "value": lo}
    _hold_to_count(minus, func(): on_change.call(clampi(int(s["value"]) - 1, lo, hi)))
    _hold_to_count(plus, func(): on_change.call(clampi(int(s["value"]) + 1, lo, hi)))
    # Typed numbers apply as they are typed; a cleared field waits, and
    # leaving the field puts the current value back.
    field.text_changed.connect(func(t: String):
        if t.is_valid_int():
            var v := clampi(t.to_int(), lo, hi)
            s["value"] = v
            on_change.call(v))
    field.focus_exited.connect(func(): _set_stepper(s, int(s["value"])))
    return s


## One step a press; held down, a step every HOLD_STEP_S after HOLD_WAIT_S.
func _hold_to_count(b: Button, step: Callable) -> void:
    b.pressed.connect(func():
        if not b.get_meta("counted", false):
            step.call())
    var timer := Timer.new()
    b.add_child(timer)
    b.button_down.connect(func():
        b.set_meta("counted", false)
        timer.start(HOLD_WAIT_S))
    b.button_up.connect(timer.stop)
    # The box shut or the line gone under the finger: a button that is no longer
    # there reports no release.
    b.visibility_changed.connect(func():
        if not b.is_visible_in_tree():
            timer.stop())
    b.tree_exiting.connect(timer.stop)
    timer.timeout.connect(func():
        b.set_meta("counted", true)
        step.call()
        if b.is_visible_in_tree() and not timer.is_stopped():
            timer.start(HOLD_STEP_S))


func _set_stepper(s: Dictionary, v: int) -> void:
    if s.is_empty():
        return
    s["value"] = v
    var field: LineEdit = s["field"]
    var fmt: Callable = s["fmt"]
    var text := str(fmt.call(v)) if fmt.is_valid() else str(v)
    # Don't fight the player while they type: a focused field that holds the
    # same number is left alone, and so is any focused field during a
    # background refresh (it may be cleared mid-edit) — focus leaving puts the
    # value back. A tap (− / +, How many re-pricing) always shows its number.
    var editing := field.has_focus() and (_refreshing or (field.text.is_valid_int() and field.text.to_int() == v))
    if field.text != text and not editing:
        field.text = text


func _titled(text: String, control: Control) -> Control:
    var vb := VBoxContainer.new()
    vb.add_theme_constant_override("separation", 4)
    vb.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    var l := _label(text, 15, COLOR_DIM)
    l.custom_minimum_size = Vector2.ZERO
    vb.add_child(l)
    vb.add_child(control)
    return vb


func _flow() -> HFlowContainer:
    var f := HFlowContainer.new()
    f.add_theme_constant_override("h_separation", 6)
    f.add_theme_constant_override("v_separation", 6)
    return f


func _card() -> PanelContainer:
    var card := PanelContainer.new()
    var st := StyleBoxFlat.new()
    st.bg_color = Color(0.16, 0.12, 0.08, 1.0)
    st.border_color = Color(0.42, 0.32, 0.19, 1.0)
    st.set_border_width_all(1)
    st.set_corner_radius_all(6)
    st.content_margin_left = 10
    st.content_margin_right = 10
    st.content_margin_top = 8
    st.content_margin_bottom = 10
    card.add_theme_stylebox_override("panel", st)
    var vb := VBoxContainer.new()
    vb.add_theme_constant_override("separation", 4)
    card.add_child(vb)
    return card


func _label(text: String, size: int, color: Color) -> Label:
    var l := Label.new()
    l.text = text
    l.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
    l.custom_minimum_size = Vector2(300, 0)
    l.add_theme_font_size_override("font_size", OrientationGuard.text_size(size))
    l.add_theme_color_override("font_color", color)
    return l


func _button(text: String, cb: Callable, primary: bool = false) -> Button:
    var b := PeriodTheme.button(text, OrientationGuard.text_size(PeriodTheme.BUTTON_TEXT))
    if primary:
        PeriodTheme.make_primary(b)
    if cb.is_valid():
        b.pressed.connect(cb)
    return b


func _chip(text: String) -> Button:
    var b := Button.new()
    b.text = text
    b.toggle_mode = true
    b.focus_mode = Control.FOCUS_NONE
    b.custom_minimum_size = Vector2(0, 38)
    b.add_theme_font_size_override("font_size", OrientationGuard.text_size(16))
    var on := _box(Color(0.30, 0.21, 0.10), Color(0.77, 0.60, 0.33))
    b.add_theme_stylebox_override("pressed", on)
    b.add_theme_stylebox_override("hover_pressed", on)
    b.add_theme_color_override("font_pressed_color", Color(1.0, 0.95, 0.85))
    b.add_theme_color_override("font_hover_pressed_color", Color(1.0, 0.95, 0.85))
    return b


static func _box(fill: Color, stroke: Color) -> StyleBoxFlat:
    return PeriodTheme.box(fill, stroke)


## Brown period theme (PeriodTheme) — the repair and notice panels' palette,
## IM Fell for all text, so the modals match.
func _build_theme() -> Theme:
    return PeriodTheme.build(_font, OrientationGuard.text_size(16))


func _unhandled_input(event: InputEvent) -> void:
    if not visible or not event.is_action_pressed("ui_cancel"):
        return
    get_viewport().set_input_as_handled()
    if page != Page.OFFERS:
        _show_page(Page.OFFERS)
    else:
        close()


# --- words ---------------------------------------------------------------------

static func _coins(n: int) -> String:
    return "1 coin" if n == 1 else "%d coins" % n


## "1 bag of flour", "2 bags of flour", with the catalog's own words. Without them
## (an older server) "2× Flour".
func goods_count(item: String, n: int) -> String:
    _ask_for_name_of(item)
    var noun := str((catalog_one if n == 1 else catalog_many).get(item.to_lower(), ""))
    return "%d %s" % [n, noun] if noun != "" else _qty_phrase(item_label(item), n)


## Goods and coins together as the engine words them ("1 bar of iron and 4
## coins"); the coins alone when a frame has no words.
static func payment_text(data: Dictionary, words_key: String, coins_key: String) -> String:
    var words := str(data.get(words_key, ""))
    return words if words != "" else _coins(int(data.get(coins_key, 0)))


## A frame's goods as [{item, qty}]; absent for coins alone.
static func _goods_list(raw: Variant) -> Array:
    var out: Array = []
    if typeof(raw) == TYPE_ARRAY:
        for g in raw:
            if typeof(g) == TYPE_DICTIONARY and str(g.get("item", "")) != "":
                out.append({"item": str(g["item"]), "qty": int(g.get("qty", 1))})
    return out


## "a", "a and b", "a, b and c".
static func _and(parts: Array) -> String:
    if parts.size() < 2:
        return "" if parts.is_empty() else str(parts[0])
    return "%s and %s" % [", ".join(parts.slice(0, -1)), parts[-1]]


static func _qty_phrase(label: String, n: int) -> String:
    if n > 1:
        return "%d× %s" % [n, _strip_article(label)]
    return label


## "2× bowl of stew", not "2× a bowl of stew".
static func _strip_article(label: String) -> String:
    var lower := label.to_lower()
    for a in ["a ", "an ", "the "]:
        if lower.begins_with(a):
            return label.substr(a.length())
    return label


## Engine refusal text arrives lower-case and sometimes without a stop.
static func _sentence(s: String) -> String:
    s = s.strip_edges()
    if s == "":
        return s
    s = s[0].to_upper() + s.substr(1)
    if not (s.ends_with(".") or s.ends_with("!") or s.ends_with("?")):
        s += "."
    return s
