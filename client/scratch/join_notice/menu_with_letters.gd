extends RefCounted
## SCRATCH, LLM-1638: the game menu (scripts/game_menu.gd) with "Your letters", and with
## what is wanted least often one step deeper, in "Settings": sound, credits, the editor
## and Config of an admin, and Logout. Its rows take the place of the others, so the menu
## never gets taller than now.

const JoinLook := preload("res://scratch/join_notice/join_look.gd")
const CHEVRON_RIGHT := 0xE06F
const CHEVRON_LEFT := 0xE06E


static func dress(menu: Control, unread: int, waits: int, settings_open: bool) -> void:
    var column: VBoxContainer = menu._panel.get_child(0)
    var height: float = menu.credits_row.custom_minimum_size.y
    var letters: Button = _row(menu, JoinLook.ICON_MAIL, "Your letters", height)
    if unread + waits > 0:
        _at_right(menu, letters, _count(menu, unread, waits), JoinLook.BRIGHT_GOLD, menu._font)
    var settings: Button = _row(menu, menu.ICON_CONFIG, "Settings", height)
    _at_right(menu, settings, String.chr(CHEVRON_RIGHT), menu.COLOR_DIM, menu._icon_font)
    var back: Button = _row(menu, CHEVRON_LEFT, "Settings", height)
    column.add_child(letters)
    column.add_child(settings)
    column.add_child(back)
    var apart: Control = column.get_child(menu.logout_row.get_index() - 1)
    var first: Array = [column.get_child(0), menu.story_row, letters, menu.clothes_row, menu.night_watch_row, settings]
    var second: Array = [back, menu.sound_row, menu.credits_row, menu.edit_row, menu.config_row, apart, menu.logout_row]
    var place := 0
    for part in first + second:
        column.move_child(part, place)
        place += 1
        var hide: bool = first.has(part) == settings_open
        if hide:
            part.visible = false
    menu._shrink.call_deferred()


static func _count(_menu: Control, unread: int, waits: int) -> String:
    if waits > 0 and unread == 0:
        return "%d waits" % waits
    return "%d new" % (unread + waits)


static func _row(menu: Control, icon: int, text: String, height: float) -> Button:
    var row: Button = menu._row(icon, text, func(): pass)
    row.custom_minimum_size.y = height
    return row


static func _at_right(menu: Control, row: Button, text: String, color: Color, font: Font) -> void:
    var box: HBoxContainer = row.get_child(0)
    box.offset_right = -box.offset_left
    box.add_child(menu._spacer())
    box.add_child(menu._label(text, 16, color, font))
