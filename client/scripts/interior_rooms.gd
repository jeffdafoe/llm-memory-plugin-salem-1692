class_name InteriorRooms
## Building interiors (LLM-750): the room a player sees when their character
## is inside a structure that has one. A room is drawn one 16 px art tile to a
## map tile: at the building's own size (its footprint), but for the Tavern's,
## which is wider than the building (LLM-1213). This holds the art; where people stand is the engine's (LLM-768): each
## room's floor plan (Catalog.rooms, from /api/village/rooms) — a grid of
## squares, the door, the keeper's place and the stations — and each person's
## square (container meta `room_square`). with_layout() merges the plan into
## the art as the spots the window draws at.
##
## Keyed by structure id, or for homes by the plan's art (LLM-782). The art is
## painted by tools/interior-art/, packed into the client
## (res://assets/interiors/) and drawn at `density` art pixels per room pixel (2: twice the detail at
## the same size). Every rect, line and position here is in room pixels
## whatever the density; the window scales the sheets.
##
## `sheet` is the room without its furniture (walls, floor, rug). The
## furniture is `pieces` (LLM-767): each a rect {x, y, w, h} of `pieces_sheet`,
## which holds every piece where it stands in the room, drawn among the people
## and sorted by its `sort_y` — whoever's feet are above that line is drawn
## behind the piece, anyone below it in front. A rect's `piece` is the id of
## the engine's piece it draws (LLM-1385: the plan's `pieces`, which say
## where furniture stands and whether people walk over it); a rect with none
## is built in (a bed, the stairs) or not in anybody's way (the fiddle on its
## peg). `seats` are the chairs and benches, each a SEATS kind, `west`
## mirrored: a chair is drawn where its plan's seat station (`seat`, by id)
## puts the sitter's feet, so it is drawn once the plan is merged in
## (with_layout); a bench (`piece`, by id) at its own x/y, its middle, for it
## holds more than one sitter. A seat station on a piece the room draws (the
## Workshop's shaving horse, the Meeting House's benches) has no chair. `anims` are strips of `frames`
## equal frames side by side, top-left at x/y, played at `fps`; with a
## `sort_y` they sort like a piece, without one they are part of the wall. One
## with `"kind": "fire"` is a hearth fire (HearthFire, LLM-1262): its `frames`
## are the fire's layers (back, embers, front), its flames drawn between them
## by hearth_fire.gdshader and its light on the room; `fps` is not used. In a room
## with `fire_goes_out` it is out while its hearth has no wood, and not only low.
## A room with a window has a `daylight` sheet (LLM-1212): the light in its
## panes and on its floor, alone. Its `sheet` is the room at night, and the
## window draws the daylight over it as bright as the day outside.
## A room with `wear` is painted again for its building's wear (LLM-1263):
## by the engine's condition ("worn", "badly_worn") the sheet, pieces_sheet
## and daylight to draw instead, with every piece where it stands.
## `bar` is where a sale is set down (the good's bottom middle) and `reach`
## where the keeper steps to set it there.

## The seats (LLM-1067, tools/interior-art/seats.py), each in two pictures of
## SEATS_SHEET: what is behind its sitter, at `rect`, and right of it what is in
## front of them. `offset` is the pictures' top-left from the sitter's feet. All
## in the sheet's pixels, SEATS_DENSITY to a room pixel.
const SEATS_SHEET := "res://assets/interiors/seats.png"
const SEATS_DENSITY := 2
const SEATS := {
    "ladder": {"rect": Rect2(0, 0, 40, 72), "offset": Vector2(-20, -62)},
    "great": {"rect": Rect2(80, 0, 40, 72), "offset": Vector2(-20, -62)},
    "stool": {"rect": Rect2(160, 0, 40, 72), "offset": Vector2(-20, -62)},
    "bench": {"rect": Rect2(0, 72, 96, 30), "offset": Vector2(-48, -16)},
}

## A room with `near_door` has a door in its near wall (LLM-1233): the room's
## sheet carries the wall's sill beam along the bottom with the doorway cut in
## it, and the window draws this door in the gap, centred on the plan's door,
## swinging it as people go through (tools/interior-art/near_door.py paints it
## and NEAR_DOOR_SHADE, its see-through floor shadow, NEAR_DOOR_FRAMES frames
## of NEAR_DOOR_FRAME room px: shut, half, open).
const NEAR_DOOR_SHADE := "res://assets/interiors/near_door_shade.png"
const NEAR_DOOR_FRAMES := 3
## The frames of a bar's flap (a room's `flap_sheet`, LLM-1480), side by side:
## shut, half, open. The keeper goes through it on the room's `flap_square`.
const FLAP_FRAMES := 3
## The pictures of the Magistrate's door, shut to open (a room's court_art, LLM-1326).
const COURT_DOOR_FRAMES := 3
const NEAR_DOOR_FRAME := Vector2i(32, 24)

## The tapped keg that a place shows which draws cider from one (LLM-1713,
## tools/interior-art/tapped_keg.py), two frames: with the keg, and the empty stand. Where
## it stands is a room's `tapped_keg`, room px, and StallScenes.TAPPED_KEG at a stall.
const TAPPED_KEG := "res://assets/interiors/tapped_keg.png"
## Where the cider press's bar is on each frame of its pressing, room px from the first
## (tools/interior-art/cider_mill.py; its --check holds this).
const CIDER_PRESS_HOLD := [Vector2(0.0, 0.0), Vector2(0.0, 0.5), Vector2(-1.0, 2.0), Vector2(-2.0, 4.0), Vector2(-4.0, 5.5), Vector2(-5.5, 6.5), Vector2(-6.0, 7.0), Vector2(-3.0, 5.0), Vector2(-1.0, 2.5), Vector2(0.0, 1.0), Vector2(0.0, 1.0), Vector2(-0.5, 2.0), Vector2(-1.5, 4.0), Vector2(-3.0, 5.5), Vector2(-5.0, 7.0), Vector2(-6.0, 8.0), Vector2(-4.0, 7.0), Vector2(-1.5, 5.0), Vector2(0.0, 2.5), Vector2(0.0, 2.0), Vector2(0.0, 2.5), Vector2(-1.0, 4.0), Vector2(-2.0, 6.0), Vector2(-4.0, 7.5), Vector2(-5.5, 8.5), Vector2(-6.0, 9.0), Vector2(-3.0, 7.0), Vector2(-1.0, 4.5), Vector2(0.0, 3.0), Vector2(0.0, 3.0), Vector2(-0.5, 4.0), Vector2(-1.5, 6.0), Vector2(-3.0, 7.5), Vector2(-5.0, 9.0), Vector2(-6.0, 10.0), Vector2(-4.0, 9.0), Vector2(-1.5, 6.5), Vector2(0.0, 4.5), Vector2(0.0, 4.0), Vector2(0.0, 4.5), Vector2(-1.0, 6.0), Vector2(-2.0, 7.5), Vector2(-4.0, 9.5), Vector2(-5.5, 10.5), Vector2(-6.0, 11.0), Vector2(-3.0, 9.0), Vector2(-1.0, 6.5), Vector2(0.0, 5.0)]

const ROOMS := {
    # The Tavern ("Black House (Medium)"): 18 x 7 tiles. The keeper stands in
    # the gap inside the C bar: its back arm sorts behind them, its front arm
    # in front. The stairs up climb through the back wall; the keeper comes and
    # goes by them (the plan's keeper_door). West of them are the long table
    # and, in the corner, the fiddler's stage.
    "019dbcd2-c0b1-7bf9-98c2-0610cfb7f5e9": {
        "title": "Tavern",
        # Painted (LLM-969): tools/interior-art/tavern.py, at twice the
        # room's pixels.
        "sheet": "res://assets/interiors/tavern_common.png",
        "pieces_sheet": "res://assets/interiors/tavern_pieces.png",
        "daylight": "res://assets/interiors/tavern_daylight.png",
        "near_door": "res://assets/interiors/near_door.png",
        # Worn by use and neglect (LLM-1263): the room's sheets in each of the
        # engine's conditions of wear (in_condition).
        "wear": {
            "worn": {"sheet": "res://assets/interiors/tavern_common_worn.png", "pieces_sheet": "res://assets/interiors/tavern_pieces_worn.png", "daylight": "res://assets/interiors/tavern_daylight_worn.png", "flap_sheet": "res://assets/interiors/tavern_flap_worn.png"},
            "badly_worn": {"sheet": "res://assets/interiors/tavern_common_badly_worn.png", "pieces_sheet": "res://assets/interiors/tavern_pieces_badly_worn.png", "daylight": "res://assets/interiors/tavern_daylight_badly_worn.png", "flap_sheet": "res://assets/interiors/tavern_flap_badly_worn.png"},
        },
        "density": 2,
        "size": Vector2i(288, 120),
        # A sale is set on the bar's front arm (LLM-757).
        "bar": {"x": 250, "y": 94},
        "reach": {"x": 262, "y": 80},
        # The bar's flap (LLM-1480), the keeper's only way in and out: a piece
        # with a sheet of its own, FLAP_FRAMES side by side (shut, half, open),
        # drawn over the gap the bar leaves at the wall.
        "flap_sheet": "res://assets/interiors/tavern_flap.png",
        "flap": {"x": 268, "y": 64, "sort_y": 99},
        # The tapped keg of cider (LLM-1713, TAPPED_KEG), on the corner of the bar.
        "tapped_keg": {"x": 240, "y": 40, "sort_y": 78},
        "flap_square": Vector2i(17, 6),
        # Where feet go on these squares, in place of their middles: the
        # keeper's own place, and through the gap clear of the lifted leaf.
        "feet": {Vector2i(17, 5): Vector2(272, 80), Vector2i(17, 6): Vector2(275, 104), Vector2i(17, 7): Vector2(275, 115)},
        "pieces": [
            {"x": 242, "y": 50, "w": 48, "h": 30, "sort_y": 77, "piece": "bar"},
            {"x": 242, "y": 80, "w": 48, "h": 30, "sort_y": 99, "piece": "bar"},
            {"x": 182, "y": 72, "w": 28, "h": 32, "sort_y": 96, "piece": "round_table"},
            # West of the stairs: the long table, and by the stage the fiddle on
            # its peg and the hat for coins. `when`: shown in silence, or while
            # somebody plays.
            {"x": 50, "y": 74, "w": 100, "h": 26, "sort_y": 101, "piece": "long_table"},
            {"x": 44, "y": 17, "w": 13, "h": 27, "sort_y": 1, "when": "silence"},
            {"x": 21, "y": 73, "w": 16, "h": 15, "sort_y": 85, "when": "music"},
        ],
        "anims": [
            {"sheet": "res://assets/interiors/tavern_fire.png", "frames": 3, "fps": 8.0, "x": 200, "y": 46, "kind": "fire"},
        ],
        # The old blanket behind the stage (LLM-1702, stage_blanket.gd), over the curtain that
        # is on the room's sheet: the way it hangs before, and the doorway it leaves when it is
        # drawn aside. Nothing says that it is a way: no tag, and no door to see.
        "blanket": {"leads": "store",
            "sheet": "res://assets/interiors/tavern_blanket.png", "at": Vector2(0, 7),
            "light": "res://assets/interiors/tavern_blanket_light.png", "light_at": Vector2(0, 58),
            "opening": Rect2(13, 16, 11, 42)},
        "seats": [
            {"kind": "ladder", "seat": "seat_west"},
            {"kind": "ladder", "seat": "seat_east", "west": true},
            {"kind": "ladder", "seat": "end_west"},
            {"kind": "ladder", "seat": "end_east", "west": true},
            # The far side's benches: the table stands before them.
            {"kind": "bench", "x": 75, "y": 78, "piece": "far_bench_west", "far": true},
            {"kind": "bench", "x": 125, "y": 78, "piece": "far_bench_east", "far": true},
            {"kind": "bench", "x": 75, "y": 105, "piece": "near_bench_west"},
            {"kind": "bench", "x": 125, "y": 105, "piece": "near_bench_east"},
        ],
    },
    # The Inn ("Blue House (Medium)", footprint 8 x 7 tiles): an entry hall.
    # The keeper stands behind the desk at the foot of the stairs and comes
    # and goes by the stairs (the plan's keeper_door). The bench seats face the
    # table, backs to us.
    # Painted (LLM-969): tools/interior-art/inn.py, at twice the room's
    # pixels, as are the hall and the guest room upstairs.
    "019d98af-ac9b-7833-8e03-5a7015bb5b0c": {
        "title": "Inn",
        "sheet": "res://assets/interiors/inn_common.png",
        "pieces_sheet": "res://assets/interiors/inn_pieces.png",
        "daylight": "res://assets/interiors/inn_daylight.png",
        "near_door": "res://assets/interiors/near_door.png",
        # Worn by use and neglect (LLM-1263): the room's sheets in each of the
        # engine's conditions of wear (in_condition).
        "wear": {
            "worn": {"sheet": "res://assets/interiors/inn_common_worn.png", "pieces_sheet": "res://assets/interiors/inn_pieces_worn.png", "daylight": "res://assets/interiors/inn_daylight_worn.png"},
            "badly_worn": {"sheet": "res://assets/interiors/inn_common_badly_worn.png", "pieces_sheet": "res://assets/interiors/inn_pieces_badly_worn.png", "daylight": "res://assets/interiors/inn_daylight_badly_worn.png"},
        },
        "density": 2,
        "size": Vector2i(128, 112),
        "bar": {"x": 50, "y": 70},
        "reach": {"x": 48, "y": 66},
        # The keeper's way out along the back of the desk: level with their
        # place, where the square's middle is inside the desk.
        "feet": {Vector2i(3, 4): Vector2(60, 66)},
        # The tapped keg of cider (LLM-1713), on the far end of the guests' table.
        "tapped_keg": {"x": 101, "y": 58, "sort_y": 103},
        "pieces": [
            # The desk; the keeper stands behind it.
            {"x": 20, "y": 54, "w": 48, "h": 36, "sort_y": 89, "piece": "desk"},
            # The table the bench stands at.
            {"x": 74, "y": 74, "w": 48, "h": 24, "sort_y": 103, "piece": "table"},
            # The work basket.
            {"x": 26, "y": 90, "w": 16, "h": 22, "sort_y": 111},
        ],
        "anims": [
            {"sheet": "res://assets/interiors/inn_fire.png", "frames": 3, "fps": 8.0, "x": 96, "y": 38, "kind": "fire"},
            {"sheet": "res://assets/interiors/inn_pot.png", "frames": 4, "fps": 5.0, "x": 57, "y": 25, "sort_y": 56},
            {"sheet": "res://assets/interiors/inn_candle.png", "frames": 4, "fps": 6.0, "x": 24, "y": 44, "sort_y": 90},
        ],
        "seats": [
            {"kind": "great", "seat": "rocking_chair"},
            {"kind": "bench", "x": 98, "y": 105, "piece": "bench"},
        ],
    },
    # Lewis's Workshop (LLM-1246), the wright's shop: 7 x 7 tiles, its own
    # room (tools/interior-art/workshop.py) where it borrowed the small red
    # house's. The bench under the window against the back wall, Lewis's place
    # before it; the grindstone at the right, cranked from its west side; a
    # wheel half spoked on its stool; the shaving horse (a seat station); a
    # keg of nails.
    "019e0e3c-56fb-71a2-96b3-0f0740b6077b": {
        "title": "Workshop",
        "sheet": "res://assets/interiors/workshop_common.png",
        "pieces_sheet": "res://assets/interiors/workshop_pieces.png",
        "daylight": "res://assets/interiors/workshop_daylight.png",
        "near_door": "res://assets/interiors/near_door.png",
        # Worn by use and neglect (LLM-1265): the room's sheets in each of the
        # engine's conditions of wear (in_condition).
        "wear": {
            "worn": {"sheet": "res://assets/interiors/workshop_common_worn.png", "pieces_sheet": "res://assets/interiors/workshop_pieces_worn.png", "daylight": "res://assets/interiors/workshop_daylight_worn.png"},
            "badly_worn": {"sheet": "res://assets/interiors/workshop_common_badly_worn.png", "pieces_sheet": "res://assets/interiors/workshop_pieces_badly_worn.png", "daylight": "res://assets/interiors/workshop_daylight_badly_worn.png"},
        },
        "density": 2,
        "size": Vector2i(112, 112),
        "pieces": [
            # The bench against the back wall; Lewis stands before it.
            {"x": 2, "y": 38, "w": 62, "h": 26, "sort_y": 63, "piece": "workbench"},
            # The grindstone.
            {"x": 80, "y": 46, "w": 30, "h": 32, "sort_y": 77, "piece": "grindstone"},
            # The wheel on its stool.
            {"x": 64, "y": 78, "w": 34, "h": 20, "sort_y": 95, "piece": "wheel"},
            # The shaving horse; its sitter is drawn on it.
            {"x": 4, "y": 82, "w": 30, "h": 18, "sort_y": 93, "piece": "shaving_horse"},
            # The keg of nails.
            {"x": 98, "y": 82, "w": 12, "h": 16, "sort_y": 97, "piece": "keg"},
        ],
        "anims": [],
    },
    # The cider mill (LLM-1561), Reuben Winslade's: 10 x 8 tiles, its own room
    # (tools/interior-art/cider_mill.py). The keg rack along the back wall, one
    # keg drawn for each three he has; the press in the middle, moving as he pulls the bar; the
    # tapping bench at the right; a cask with two stools; the apple baskets by the door.
    "019d98b1-5e4d-73fa-9fd3-21b119c37965": {
        "title": "Cider Mill",
        "sheet": "res://assets/interiors/cider_common.png",
        "pieces_sheet": "res://assets/interiors/cider_pieces.png",
        "daylight": "res://assets/interiors/cider_daylight.png",
        "near_door": "res://assets/interiors/near_door.png",
        "density": 2,
        "size": Vector2i(160, 128),
        "pieces": [
            {"x": 113, "y": 47, "w": 46, "h": 42, "sort_y": 88, "piece": "bench"},
            {"x": 18, "y": 78, "w": 21, "h": 32, "sort_y": 109, "piece": "cask"},
            {"x": 114, "y": 97, "w": 43, "h": 25, "sort_y": 121, "piece": "baskets"},
        ],
        "anims": [
            {"sheet": "res://assets/interiors/cider_rack.png", "frames": 15, "kegs_each": 3, "x": 13, "y": 23, "sort_y": 58, "piece": "rack"},
            {"sheet": "res://assets/interiors/cider_press.png", "frames": 48, "across": 12, "fps": 3.0, "x": 26, "y": 44, "sort_y": 98, "worked_at": "press_apples", "hold": CIDER_PRESS_HOLD, "piece": "press"},
        ],
        "seats": [
            {"kind": "stool", "seat": "stool_west"},
            {"kind": "stool", "seat": "stool_east", "west": true},
        ],
    },
    # Joseph's Mill (LLM-1258), the stone floor: 10 x 9 tiles, its own room
    # (tools/interior-art/mill.py). The stage (the hurst) across the back
    # carries two pairs of stones; under it the gear train turns with the
    # wheel outside (the anim `turns_with` the building's wheel,
    # building_doors.gd): the pit wheel, the wallower, the great spur wheel
    # and a stone nut under each pair. The meal ark under the west spout,
    # Joseph's place at its west end; a sack filling under the east spout;
    # steps up to the stage with the sack rope; a spare runner stone on the
    # floor for dressing.
    "b6f5fdfb-ca48-492d-978e-55239b8e53a1": {
        "title": "Mill",
        "sheet": "res://assets/interiors/mill_common.png",
        "pieces_sheet": "res://assets/interiors/mill_pieces.png",
        "daylight": "res://assets/interiors/mill_daylight.png",
        "near_door": "res://assets/interiors/near_door.png",
        # Worn by use and neglect (LLM-1265): the room's sheets in each of the
        # engine's conditions of wear (in_condition); the stage and the rest look the same worn.
        "wear": {
            "worn": {"sheet": "res://assets/interiors/mill_common_worn.png", "daylight": "res://assets/interiors/mill_daylight_worn.png"},
            "badly_worn": {"sheet": "res://assets/interiors/mill_common_badly_worn.png", "daylight": "res://assets/interiors/mill_daylight_badly_worn.png"},
        },
        "density": 2,
        "size": Vector2i(160, 144),
        "pieces": [
            # The stage: the stones, hoppers, crane and the gear train under it.
            {"x": 0, "y": 0, "w": 136, "h": 80, "sort_y": 79},
            # The meal ark under the west spout.
            {"x": 22, "y": 80, "w": 42, "h": 20, "sort_y": 99, "piece": "meal_ark"},
            # A sack filling under the east spout, two full ones by it.
            {"x": 96, "y": 80, "w": 30, "h": 22, "sort_y": 101, "piece": "sacks"},
            # The steps up to the stage and the sack rope.
            {"x": 136, "y": 18, "w": 24, "h": 94, "sort_y": 111},
            # The spare runner stone on its blocks.
            {"x": 40, "y": 104, "w": 32, "h": 22, "sort_y": 124, "piece": "spare_stone"},
        ],
        "anims": [
            {"sheet": "res://assets/interiors/mill_gear.png", "frames": 48, "fps": 0.0, "x": 4, "y": 46, "sort_y": 80, "turns_with": "wheel"},
        ],
    },
    # The Meeting House (LLM-1304), Constable Gideon Marsh's post: 11 x 10
    # tiles, the building's footprint (tools/interior-art/meeting_house.py).
    # A Puritan meetinghouse of the 1680s after the Old Ship at Hingham, as
    # the building outside: the high pulpit on the back wall with its
    # sounding board, the tie beam on curved braces overhead, galleries on
    # posts down both sides; the deacons' settle under the pulpit facing the
    # room, the communion table before it; plain benches in rows, the men's
    # side on the left and the women's on the right; the constable's table
    # by the door on the right, where Gideon stands at his post. The back wall is
    # in scale with the people at it (LLM-1342): they fit its doors, and walk
    # under its galleries.
    "019d9dd0-27db-728f-843a-5c9276b340d1": {
        "title": "Meeting House",
        "sheet": "res://assets/interiors/meeting_house_common.png",
        "pieces_sheet": "res://assets/interiors/meeting_house_pieces.png",
        "daylight": "res://assets/interiors/meeting_house_daylight.png",
        "near_door": "res://assets/interiors/near_door.png",
        "density": 2,
        "size": Vector2i(176, 160),
        "pieces": [
            # The front of the pulpit, over whoever stands in it, the Bible on its
            # cushion; on a court day court_art's papers lie there instead.
            {"x": 73, "y": 30, "w": 30, "h": 29, "sort_y": 60, "when": "no_court"},
            # The deacons' settle under the pulpit; its two sitters face the room.
            {"x": 62, "y": 64, "w": 52, "h": 22, "sort_y": 78, "piece": "settle"},
            # The communion table before it.
            {"x": 78, "y": 86, "w": 20, "h": 16, "sort_y": 98, "piece": "communion_table"},
            # A bench on the men's side, west, row 1.
            {"x": 22, "y": 97, "w": 56, "h": 14, "sort_y": 104, "piece": "bench_west_1"},
            # A bench on the men's side, west, row 2.
            {"x": 22, "y": 113, "w": 56, "h": 14, "sort_y": 120, "piece": "bench_west_2"},
            # A bench on the men's side, west, row 3.
            {"x": 22, "y": 129, "w": 56, "h": 14, "sort_y": 136, "piece": "bench_west_3"},
            # A bench on the women's side, east, row 1.
            {"x": 98, "y": 97, "w": 56, "h": 14, "sort_y": 104, "piece": "bench_east_1"},
            # A bench on the women's side, east, row 2.
            {"x": 98, "y": 113, "w": 56, "h": 14, "sort_y": 120, "piece": "bench_east_2"},
            # The constable's table: the town chest, the lantern, the warrants,
            # the watch staff; Gideon stands behind it.
            {"x": 120, "y": 130, "w": 36, "h": 24, "sort_y": 146, "piece": "constable_table"},
        ],
        "anims": [
            # The fire under the right gallery (LLM-1580), fed from the town's wood.
            {"sheet": "res://assets/interiors/meeting_house_fire.png", "frames": 3, "fps": 8.0, "x": 139, "y": 56, "kind": "fire"},
        ],
        "fire_goes_out": true,
        # The Magistrate's (LLM-1326): his door in the back wall, COURT_DOOR_FRAMES
        # pictures of it side by side from shut to open, its top left at door_at;
        # `opening` its doorway in room px, and `leaf` how far right the door
        # covers it in each picture; the pulpit's front with the court's papers
        # on it, shown in the place of the piece at papers_at while he stands
        # there; and the rail of the pulpit's stair, always there, over him as he
        # climbs behind it (LLM-1534).
        "court_art": {"door": "res://assets/interiors/court_door.png", "door_at": Vector2i(20, 36),
            "opening": Rect2(24, 37, 13, 35), "leaf": [37, 32, 24],
            "papers": "res://assets/interiors/court_papers.png", "papers_at": Vector2i(73, 30), "papers_sort": 60,
            "rail": "res://assets/interiors/court_stair_rail.png", "rail_at": Vector2i(49, 32), "rail_sort": 74},
    },
    # Homes (LLM-782): one room per house type, keyed by the plan's `art` — every
    # home placed as that type shares it; the title is the home's name. Built
    # by build_rooms.gd's HOMES, which prints these. `covers` is each bed's
    # cover on pieces_sheet (by the plan's bed id), drawn again over its sleeper
    # up to the chin.
    "home_red_medium": {
        "sheet": "res://assets/interiors/home_red_medium_common.png",
        "pieces_sheet": "res://assets/interiors/home_red_medium_pieces.png",
        "daylight": "res://assets/interiors/home_red_medium_daylight.png",
        "near_door": "res://assets/interiors/near_door.png",
        "density": 2,
        "size": Vector2i(112, 112),
        "pieces": [
            {"x": 32, "y": 28, "w": 16, "h": 37, "sort_y": 65},
            {"x": 0, "y": 44, "w": 32, "h": 44, "sort_y": 71},
            {"x": 80, "y": 62, "w": 32, "h": 48, "sort_y": 88},
            {"x": 32, "y": 70, "w": 32, "h": 25, "sort_y": 88, "piece": "table"},
            {"x": 0, "y": 96, "w": 32, "h": 16, "sort_y": 111, "piece": "chest"},
        ],
        "covers": {
            "bed": {"x": 0, "y": 56, "w": 32, "h": 32},
            "pallet": {"x": 80, "y": 74, "w": 32, "h": 36},
        },
        "anims": [
            {"sheet": "res://assets/interiors/home_fire.png", "frames": 3, "fps": 8.0, "x": 80, "y": 36, "kind": "fire"},
        ],
        "seats": [
            {"kind": "ladder", "seat": "chair_east", "west": true},
        ],
    },
    "home_red_small": {
        "sheet": "res://assets/interiors/home_red_small_common.png",
        "pieces_sheet": "res://assets/interiors/home_red_small_pieces.png",
        "daylight": "res://assets/interiors/home_red_small_daylight.png",
        "near_door": "res://assets/interiors/near_door.png",
        "density": 2,
        "size": Vector2i(96, 144),
        "pieces": [
            {"x": 80, "y": 28, "w": 16, "h": 34, "sort_y": 65},
            {"x": 64, "y": 62, "w": 32, "h": 44, "sort_y": 89},
            {"x": 0, "y": 60, "w": 32, "h": 48, "sort_y": 86},
            {"x": 0, "y": 114, "w": 29, "h": 25, "sort_y": 132, "piece": "table"},
            {"x": 64, "y": 112, "w": 32, "h": 10, "sort_y": 127, "piece": "chest"},
            {"x": 68, "y": 122, "w": 12, "h": 17, "sort_y": 139, "piece": "sacks"},
            {"x": 80, "y": 122, "w": 16, "h": 21, "sort_y": 143, "piece": "sacks"},
        ],
        "covers": {
            "bed": {"x": 64, "y": 74, "w": 32, "h": 32},
            "pallet": {"x": 0, "y": 72, "w": 32, "h": 36},
        },
        "anims": [
            {"sheet": "res://assets/interiors/home_fire.png", "frames": 3, "fps": 8.0, "x": 12, "y": 36, "kind": "fire"},
        ],
        "seats": [
            {"kind": "ladder", "seat": "chair_east", "west": true},
        ],
    },
    # Painted (LLM-969): tools/interior-art/homes.py, at twice the room's
    # pixels.
    "home_red_tiny": {
        "sheet": "res://assets/interiors/home_red_tiny_common.png",
        "pieces_sheet": "res://assets/interiors/home_red_tiny_pieces.png",
        "daylight": "res://assets/interiors/home_red_tiny_daylight.png",
        "near_door": "res://assets/interiors/near_door.png",
        "density": 2,
        "size": Vector2i(112, 144),
        "pieces": [
            {"x": 0, "y": 44, "w": 32, "h": 44, "sort_y": 71},
            {"x": 0, "y": 98, "w": 32, "h": 44, "sort_y": 125},
            {"x": 51, "y": 70, "w": 29, "h": 25, "sort_y": 88, "piece": "table"},
            {"x": 96, "y": 96, "w": 16, "h": 48, "sort_y": 143, "piece": "cupboard"},
            {"x": 64, "y": 128, "w": 32, "h": 16, "sort_y": 143, "piece": "chest"},
        ],
        "covers": {
            "bed_north": {"x": 0, "y": 56, "w": 32, "h": 32},
            "bed_south": {"x": 0, "y": 110, "w": 32, "h": 32},
        },
        "anims": [
            {"sheet": "res://assets/interiors/home_fire.png", "frames": 3, "fps": 8.0, "x": 80, "y": 36, "kind": "fire"},
        ],
        "seats": [
            {"kind": "ladder", "seat": "chair_west"},
            {"kind": "ladder", "seat": "chair_east", "west": true},
        ],
    },
    "home_blue_tiny": {
        "sheet": "res://assets/interiors/home_blue_tiny_common.png",
        "pieces_sheet": "res://assets/interiors/home_blue_tiny_pieces.png",
        "daylight": "res://assets/interiors/home_blue_tiny_daylight.png",
        "near_door": "res://assets/interiors/near_door.png",
        "density": 2,
        "size": Vector2i(112, 144),
        "pieces": [
            {"x": 80, "y": 44, "w": 32, "h": 44, "sort_y": 71},
            {"x": 80, "y": 98, "w": 32, "h": 44, "sort_y": 125},
            {"x": 32, "y": 70, "w": 29, "h": 25, "sort_y": 88, "piece": "table"},
            {"x": 0, "y": 96, "w": 16, "h": 48, "sort_y": 143, "piece": "cupboard"},
            {"x": 16, "y": 128, "w": 32, "h": 16, "sort_y": 143, "piece": "chest"},
        ],
        "covers": {
            "bed_north": {"x": 80, "y": 56, "w": 32, "h": 32},
            "bed_south": {"x": 80, "y": 110, "w": 32, "h": 32},
        },
        "anims": [
            {"sheet": "res://assets/interiors/home_fire_kettle.png", "frames": 3, "fps": 8.0, "x": 12, "y": 36, "kind": "fire"},
        ],
        "seats": [
            {"kind": "ladder", "seat": "chair_west"},
            {"kind": "ladder", "seat": "chair_east", "west": true},
        ],
    },
    # The Ironmaster's Cottage (LLM-1301), Malcolm Reid's one room: the
    # hearth at the east end under the cottage's outside chimney.
    "home_ironmaster": {
        "sheet": "res://assets/interiors/home_ironmaster_common.png",
        "pieces_sheet": "res://assets/interiors/home_ironmaster_pieces.png",
        "daylight": "res://assets/interiors/home_ironmaster_daylight.png",
        "near_door": "res://assets/interiors/near_door.png",
        "density": 2,
        "size": Vector2i(96, 96),
        "pieces": [
            {"x": 0, "y": 44, "w": 32, "h": 44, "sort_y": 71},
            {"x": 49, "y": 70, "w": 22, "h": 22, "sort_y": 88, "piece": "table"},
        ],
        "covers": {
            "bed": {"x": 0, "y": 56, "w": 32, "h": 32},
        },
        "anims": [
            {"sheet": "res://assets/interiors/home_fire.png", "frames": 3, "fps": 8.0, "x": 66, "y": 36, "kind": "fire"},
        ],
        "seats": [
            {"kind": "stool", "seat": "stool", "west": true},
        ],
    },
    # The Inn upstairs (LLM-801), keyed by the room plans' `art`. The hall is
    # seen head-on: five doors in a row, a walkway behind the banister (a
    # piece, so people on the walkway stand behind it), the stairs down below.
    # A vacant room's door stands open: `door_open` is drawn over the closed
    # door at its way's tap rect, 2 px in (32 x 32 room px). The Inn's are
    # painted by inn.py; the Tavern's built by build_rooms.gd.
    "inn_hall": {
        "title": "Upstairs",
        "sheet": "res://assets/interiors/inn_hall_common.png",
        "pieces_sheet": "res://assets/interiors/inn_hall_pieces.png",
        "door_open": "res://assets/interiors/inn_hall_door_open.png",
        # Worn by use and neglect (LLM-1265): the room's sheets in each of the
        # engine's conditions of wear (in_condition); its banisters look the same worn.
        "wear": {
            "worn": {"sheet": "res://assets/interiors/inn_hall_common_worn.png"},
            "badly_worn": {"sheet": "res://assets/interiors/inn_hall_common_badly_worn.png"},
        },
        "density": 2,
        "size": Vector2i(256, 128),
        "pieces": [
            {"x": 0, "y": 63, "w": 115, "h": 19, "sort_y": 80},
            {"x": 141, "y": 63, "w": 115, "h": 19, "sort_y": 80},
        ],
    },
    # A guest room, overhead — one for all four. A tap on the bed puts the
    # player's character to bed in it.
    "inn_guest": {
        "title": "Your room",
        "sheet": "res://assets/interiors/inn_guest_common.png",
        "pieces_sheet": "res://assets/interiors/inn_guest_pieces.png",
        "daylight": "res://assets/interiors/inn_guest_daylight.png",
        "near_door": "res://assets/interiors/near_door.png",
        # Worn by use and neglect (LLM-1265): the room's sheets in each of the
        # engine's conditions of wear (in_condition); its furniture looks the same worn.
        "wear": {
            "worn": {"sheet": "res://assets/interiors/inn_guest_common_worn.png", "daylight": "res://assets/interiors/inn_guest_daylight_worn.png"},
            "badly_worn": {"sheet": "res://assets/interiors/inn_guest_common_badly_worn.png", "daylight": "res://assets/interiors/inn_guest_daylight_badly_worn.png"},
        },
        "density": 2,
        "size": Vector2i(112, 128),
        "pieces": [
            {"x": 16, "y": 44, "w": 32, "h": 44, "sort_y": 71},
            {"x": 16, "y": 102, "w": 32, "h": 16, "sort_y": 117, "piece": "chest"},
            {"x": 48, "y": 32, "w": 16, "h": 36, "sort_y": 67, "piece": "nightstand"},
            {"x": 96, "y": 24, "w": 16, "h": 48, "sort_y": 71, "piece": "dresser"},
        ],
        "covers": {
            "bed": {"x": 16, "y": 56, "w": 32, "h": 32},
        },
        "seats": [
            {"kind": "ladder", "seat": "chair", "west": true},
        ],
    },
    # The Tavern upstairs (LLM-807): the Inn's plans in the Tavern's stone and
    # logs, the stairs straight down from the gap, and a shabbier guest room.
    "tavern_hall": {
        "title": "Upstairs",
        "sheet": "res://assets/interiors/tavern_hall_common.png",
        "pieces_sheet": "res://assets/interiors/tavern_hall_pieces.png",
        "door_open": "res://assets/interiors/tavern_hall_door_open.png",
        # Worn by use and neglect (LLM-1265): the room's sheets in each of the
        # engine's conditions of wear (in_condition); its banisters look the same worn.
        "wear": {
            "worn": {"sheet": "res://assets/interiors/tavern_hall_common_worn.png"},
            "badly_worn": {"sheet": "res://assets/interiors/tavern_hall_common_badly_worn.png"},
        },
        "density": 2,
        "size": Vector2i(256, 128),
        "pieces": [
            {"x": 0, "y": 63, "w": 115, "h": 19, "sort_y": 80},
            {"x": 141, "y": 63, "w": 115, "h": 19, "sort_y": 80},
        ],
    },
    "tavern_guest": {
        "title": "Your room",
        "sheet": "res://assets/interiors/tavern_guest_common.png",
        "pieces_sheet": "res://assets/interiors/tavern_guest_pieces.png",
        "daylight": "res://assets/interiors/tavern_guest_daylight.png",
        "near_door": "res://assets/interiors/near_door.png",
        # Worn by use and neglect (LLM-1265): the room's sheets in each of the
        # engine's conditions of wear (in_condition); its furniture looks the same worn.
        "wear": {
            "worn": {"sheet": "res://assets/interiors/tavern_guest_common_worn.png", "daylight": "res://assets/interiors/tavern_guest_daylight_worn.png"},
            "badly_worn": {"sheet": "res://assets/interiors/tavern_guest_common_badly_worn.png", "daylight": "res://assets/interiors/tavern_guest_daylight_badly_worn.png"},
        },
        "density": 2,
        "size": Vector2i(112, 128),
        "pieces": [
            {"x": 16, "y": 44, "w": 32, "h": 44, "sort_y": 71},
            {"x": 16, "y": 88, "w": 32, "h": 32, "sort_y": 119, "piece": "chest"},
            {"x": 48, "y": 25, "w": 16, "h": 45, "sort_y": 69, "piece": "nightstand"},
            {"x": 96, "y": 30, "w": 16, "h": 50, "sort_y": 79, "piece": "dresser"},
            {"x": 3, "y": 100, "w": 13, "h": 16, "sort_y": 115},
        ],
        "covers": {
            "bed": {"x": 16, "y": 56, "w": 32, "h": 32},
        },
        "seats": [
            {"kind": "stool", "seat": "chair", "west": true},
        ],
    },
    # The Tavern's store room, behind the blanket on the stage (LLM-1702), painted with its
    # furniture in it: tools/interior-art/tavern_store.py cuts that out again as the pieces.
    # It has no light but the candle on the table (`candle`, where it stands on the floor, and
    # its flame): whoever is in the room is lit by it.
    "tavern_store": {
        "title": "Behind the blanket",
        "sheet": "res://assets/interiors/tavern_store_common.png",
        "pieces_sheet": "res://assets/interiors/tavern_store_pieces.png",
        "density": 2,
        "size": Vector2i(128, 102),
        "pieces": [
            {"x": 86, "y": 33, "w": 31, "h": 14, "sort_y": 41, "piece": "bench"},
            {"x": 62, "y": 57, "w": 10, "h": 14, "sort_y": 69, "piece": "stool_west"},
            {"x": 97, "y": 57, "w": 11, "h": 14, "sort_y": 69, "piece": "stool_east"},
            {"x": 69, "y": 47, "w": 30, "h": 34, "sort_y": 68, "piece": "table"},
            {"x": 90, "y": 70, "w": 11, "h": 15, "sort_y": 83, "piece": "stool_near"},
            {"x": 92, "y": 75, "w": 35, "h": 23, "sort_y": 96, "piece": "crates"},
        ],
        "candle": {"at": Vector2(89, 56), "flame": Vector2(89, 50)},
        # A game lies on the table while somebody of the village sits at it. A tap on the table
        # takes the player to a seat at it, the first that is free.
        "tray": {"x": 71, "y": 51, "w": 25, "h": 15, "sort_y": 68, "sheet": "res://assets/interiors/tavern_store_tray.png",
            "tap": Rect2(69, 47, 30, 20), "seats": [Vector2i(6, 4), Vector2i(5, 5)]},
    },
    # The player's tent (LLM-798): the Traveler's Camp interior, the bedroll
    # along the left (its front layer the sleeper's cover) and a small pack.
    # Built by build_rooms.gd's _tent(), which prints these.
    "tent": {
        "sheet": "res://assets/interiors/tent_common.png",
        "pieces_sheet": "res://assets/interiors/tent_pieces.png",
        "daylight": "res://assets/interiors/tent_daylight.png",
        "density": 2,
        "size": Vector2i(96, 112),
        "pieces": [
            {"x": 12, "y": 58, "w": 32, "h": 44, "sort_y": 89},
            {"x": 66, "y": 84, "w": 16, "h": 16, "sort_y": 99, "piece": "pack"},
        ],
        "covers": {
            "bedroll": {"x": 12, "y": 70, "w": 32, "h": 32},
        },
        "anims": [],
    },
}

## One art square: the room art is drawn one 16 px tile per footprint tile.
const SQUARE_PX := 16
## The two sides of a couple who dance (LLM-1355), as the engine sends them in
## `room_chore`, and the way each looks: at the other one. Not in a plan's chores,
## as people dance on any floor.
const DANCE_FACING := {"dance_west": "east", "dance_east": "west"}
## On a last row the room's picture cuts part way (middle, LLM-1356): the feet
## this far above the room's bottom edge, just over the near wall's beam.
const CUT_ROW_FEET := 5

## Around a station's point (where the feet go): the box a tap on it falls in.
const STATION_BOX := Rect2(-8, -24, 16, 26)
## How far (room art px, to where the feet go) a tap on furniture looks for a
## place to stand: about two and a half squares.
const TAP_REACH := 40.0
## What a room's front door leads to (LLM-1226): out of the building. The client
## leaves by it itself; the engine is never asked to go to a room of that name.
const OUTSIDE := "outside"
## A front door's tap rect around where the feet go (room art px), when the plan
## gives it none — the size of the guest room's door to the hall, on the room's
## bottom edge.
const OUT_TAP := Rect2(-12, -16, 24, 20)

## The room's art: by the structure's id (the Tavern, the Inn), else by its
## plan's `art` (a home, LLM-782), titled with the plan's name — the home's.
## {} when it has neither. `plan` is the structure's Catalog.rooms entry — or,
## for a room upstairs (LLM-801), that room's plan, whose `art` names it and
## whose art carries its own title.
static func room_for(structure_id: String, plan := {}) -> Dictionary:
    if structure_id == "":
        return {}
    if str(plan.get("room", "")) != "":
        return ROOMS.get(str(plan.get("art", "")), {})
    if ROOMS.has(structure_id):
        return ROOMS[structure_id]
    var art := str(plan.get("art", ""))
    if art == "" or not ROOMS.has(art):
        return {}
    var room: Dictionary = ROOMS[art].duplicate()
    room["title"] = str(plan.get("name", ""))
    return room

## The room as worn as its building (LLM-1263): `condition` is the engine's
## (sim.BusinessCondition, the structure's `condition` meta): "" sound, "worn"
## or "badly_worn". A room painted in that condition (`wear`) takes its sheets
## for it; any other room, or a condition it has no sheets for, is as it is.
static func in_condition(room: Dictionary, condition: String) -> Dictionary:
    var sheets: Dictionary = room.get("wear", {}).get(condition, {})
    if sheets.is_empty():
        return room
    var worn := room.duplicate()
    worn.merge(sheets, true)
    return worn

static func has_room(structure_id: String, plan := {}) -> bool:
    return not room_for(structure_id, plan).is_empty()

## The room's art with the engine's floor plan merged in as spots — `door`,
## `keeper`, `keeper_door` (when the plan has one) and `spots` (the stations) —
## each {x, y, facing, pose, square[, serve {x, y}][, use]}: x/y where the feet go in
## room art pixels, square the plan's [x, y]. Without a plan the art comes
## back as it is, with no spots: nobody is drawn until the plan lands.
static func with_layout(art: Dictionary, plan: Dictionary) -> Dictionary:
    var room := art.duplicate()
    if plan.is_empty():
        return room
    room["door"] = _spot(plan.get("door", {}))
    # A ground-floor room's front door leads nowhere on the plan: it is the way
    # out to the village (LLM-1226). A room has no × to leave by, so a tap on
    # its foot is how the player goes out.
    var door: Dictionary = room["door"]
    if str(door.get("leads", "")) == "" and door.get("square", Vector2i(-1, -1)) != Vector2i(-1, -1):
        door["leads"] = OUTSIDE
        if not door.has("tap"):
            door["tap"] = Rect2(int(door["x"]) + OUT_TAP.position.x, int(door["y"]) + OUT_TAP.position.y,
                OUT_TAP.size.x, OUT_TAP.size.y)
    room["keeper"] = _spot(plan.get("keeper", {}))
    if plan.get("keeper_door", null) is Dictionary:
        room["keeper_door"] = _spot(plan["keeper_door"])
    var spots: Array = []
    for st in plan.get("stations", []):
        spots.append(_spot(st))
    room["spots"] = spots
    room["grid"] = plan.get("grid", [])
    room["chores"] = plan.get("chores", [])
    # The furniture (LLM-1385): each square a piece stands on -> {id, kind, walk}.
    # A piece people walk over (walk: a chair, a bench) is crossed only when
    # there is no way round; any other piece is not walked on.
    var piece_at := {}
    for p in plan.get("pieces", []):
        for sq in p.get("squares", []):
            piece_at[square_of(sq)] = {"id": str(p.get("id", "")), "kind": str(p.get("kind", "")), "walk": bool(p.get("walk", false))}
    room["piece_at"] = piece_at
    room["seats"] = _seats_at_stations(art.get("seats", []), spots)
    _check_piece_ids(art, plan)
    # The Magistrate's place (LLM-1326), with his door and the points of his way
    # from it: nobody else is ever on its square, and no tap means it.
    var court = plan.get("court", null)
    if court is Dictionary:
        room["court"] = _spot(court)
        room["court"]["door"] = Vector2(square_of(court.get("door", null)))
        room["court"]["way"] = (court.get("way", []) as Array).map(func(p): return Vector2(square_of(p)))
    return room

## The art's `seats` with each chair at its station (LLM-1385): a chair names
## its seat station, and is drawn where that station puts the sitter's feet. A
## bench keeps its own x/y. A chair whose station the plan has not is left
## without a place, so it is not drawn (with_layout's check reports it).
static func _seats_at_stations(seats: Array, spots: Array) -> Array:
    var at := {}
    for spot in spots:
        if spot.has("id"):
            at[spot["id"]] = spot
    var out: Array = []
    for seat in seats:
        var s: Dictionary = seat.duplicate()
        if s.has("seat") and at.has(str(s["seat"])):
            s["x"] = int(at[str(s["seat"])]["x"])
            s["y"] = int(at[str(s["seat"])]["y"])
        out.append(s)
    return out

## Every piece and seat id the room's art names is the plan's (LLM-1385): a
## rect's or a bench's `piece` one of its pieces, a chair's `seat` one of its
## seat stations. An id that is not means the art and the plan have drifted
## apart: push_error, as a seed the engine refuses would fail its start.
static func _check_piece_ids(art: Dictionary, plan: Dictionary) -> void:
    var pieces := {}
    for p in plan.get("pieces", []):
        pieces[str(p.get("id", ""))] = true
    var seats := {}
    for st in plan.get("stations", []):
        if str(st.get("kind", "")) == "seat":
            seats[str(st.get("id", ""))] = true
    for p in art.get("pieces", []) + art.get("seats", []):
        if p.has("piece") and not pieces.has(str(p["piece"])):
            push_error("%s: the art's piece %s is not in the room's plan" % [art.get("sheet", ""), p["piece"]])
        if p.has("seat") and not seats.has(str(p["seat"])):
            push_error("%s: the art's chair at seat %s is no seat of the room's plan" % [art.get("sheet", ""), p["seat"]])

## Whether `square` is a piece's square with no station on it (LLM-1385): a
## bench between its sitters. It may be walked over, but nobody stops there.
static func piece_only(room: Dictionary, square: Vector2i) -> bool:
    if not room.get("piece_at", {}).has(square):
        return false
    for spot in room.get("spots", []):
        if spot.get("square", Vector2i(-1, -1)) == square:
            return false
    return true

## Whether `square` is a square of a piece people walk over (a chair, a bench):
## the seat the engine's path goes round whenever it can.
static func _seat_square(room: Dictionary, square: Vector2i) -> bool:
    return bool(room.get("piece_at", {}).get(square, {}).get("walk", false))

## Where someone at the work `chore` on `square` is drawn (LLM-1208): the spot
## there with `do`, the motion of the work ("wipe", "stir", "sweep"). The plan's
## chore says which way they face and may say where their feet go. {} for work
## the plan does not have.
static func chore_spot(room: Dictionary, chore: String, square: Vector2i) -> Dictionary:
    var spot := spot_at(room, square).duplicate()
    if spot.is_empty():
        return {}
    spot["pose"] = "stand"
    if DANCE_FACING.has(chore):
        spot["dance"] = chore
        spot["facing"] = DANCE_FACING[chore]
        return spot
    for c in room.get("chores", []):
        if str(c.get("id", "")) != chore:
            continue
        spot["do"] = str(c.get("do", ""))
        spot["facing"] = str(c.get("facing", "south"))
        spot["piece"] = str(c.get("piece", ""))
        if c.get("at", null) is Array:
            spot["x"] = int(c["at"][0])
            spot["y"] = int(c["at"][1])
        return spot
    return {}

## Where someone on `square` is drawn: the door, the keeper's place, the
## keeper's way in or a station on that square, else the square's own floor —
## its middle, feet near its bottom, facing south, standing (`open_floor`: no place
## has a say in which way they look). {} for a room with
## no plan merged or a square off its grid.
static func spot_at(room: Dictionary, square: Vector2i) -> Dictionary:
    if not room.has("door"):
        return {}
    var size: Vector2i = room.get("size", Vector2i(128, 112))
    if square.x < 0 or square.y < 0 or square.x * SQUARE_PX >= size.x or square.y * SQUARE_PX >= size.y:
        return {}
    var candidates: Array = [room["door"], room["keeper"]] + room.get("spots", [])
    if room.has("keeper_door"):
        candidates.append(room["keeper_door"])
    if room.has("court"):
        candidates.append(room["court"])
    for spot in candidates:
        if spot.get("square", Vector2i(-1, -1)) == square:
            return spot
    var feet := middle(room, square)
    return {"x": int(feet.x), "y": int(feet.y), "facing": "south", "pose": "stand", "square": square, "open_floor": true}

## The opposite of each facing.
const TURNED := {"north": "south", "south": "north", "east": "west", "west": "east"}

## `spot` for someone who walked up to it. A door or the stairs has the facing
## of someone who came through it, into the room; whoever walks up to go
## through faces it instead (LLM-1481). Any other spot is as it was.
static func facing_way(spot: Dictionary) -> Dictionary:
    if str(spot.get("leads", "")) == "":
        return spot
    return spot.merged({"facing": TURNED[str(spot["facing"])]}, true)

## Whether a player may walk on or to `square` (LLM-768): open floor on the
## plan's grid, with no piece on it but a seat (LLM-1385), that is not the
## keeper's place or the keeper's way in — the engine's rule, so a tap the
## engine would refuse is not sent.
static func walkable(room: Dictionary, square: Vector2i) -> bool:
    var grid: Array = room.get("grid", [])
    if square.y < 0 or square.y >= grid.size() or square.x < 0 or square.x >= str(grid[square.y]).length():
        return false
    if str(grid[square.y])[square.x] != ".":
        return false
    var piece: Dictionary = room.get("piece_at", {}).get(square, {})
    if not piece.is_empty() and not bool(piece.get("walk", false)):
        return false
    if square == room.get("keeper", {}).get("square", Vector2i(-1, -1)):
        return false
    return not room.has("keeper_door") or square != room["keeper_door"].get("square", Vector2i(-1, -1))

## Whether `spot` is the Magistrate's place in this room (LLM-1326).
static func is_court(room: Dictionary, spot: Dictionary) -> bool:
    return room.has("court") and spot.get("square", Vector2i(-1, -1)) == room["court"]["square"]

## The square a tap at `art` (room art px) asks for: a seat or standing place
## whose person-sized box around its point holds the tap (so a tap on a chair
## is its seat), else the floor square under the tap, else — a tap on furniture
## (the bar counter, the table) — the nearest free place to stand within
## TAP_REACH of it, `held` being the squares others stand on; (-1, -1) when
## there is none (a tap high on the wall).
static func square_at(room: Dictionary, art: Vector2, held := {}) -> Vector2i:
    var marked := _marked_spots(room)
    for spot in marked:
        var at := Vector2(int(spot.get("x", -999)), int(spot.get("y", -999)))
        if Rect2(at + STATION_BOX.position, STATION_BOX.size).has_point(art):
            return spot.get("square", Vector2i(-1, -1))
    var square := Vector2i(floori(art.x / SQUARE_PX), floori(art.y / SQUARE_PX))
    if walkable(room, square) and not piece_only(room, square) and not held.has(square):
        return square
    # Seats and standing places first (a tap on the table is a chair), plain
    # floor only when none is in reach.
    var places: Array = []
    for spot in marked:
        places.append(spot.get("square", Vector2i(-1, -1)))
    var best := _nearest_free(room, art, places, held)
    if best != Vector2i(-1, -1):
        return best
    var floor: Array = []
    var grid: Array = room.get("grid", [])
    for y in grid.size():
        for x in str(grid[y]).length():
            floor.append(Vector2i(x, y))
    return _nearest_free(room, art, floor, held)

## The door, and the seats and standing places with a picture of their own. The
## dance floor (LLM-1217) is open floor, tapped as such.
static func _marked_spots(room: Dictionary) -> Array:
    var spots: Array = (room.get("spots", []) as Array).filter(func(s): return not (s.get("use", []) as Array).has("dance"))
    return [room.get("door", {})] + spots

## Of `squares`, the walkable one not in `held` drawn nearest `art` within
## TAP_REACH, or (-1, -1). Never a bench between its sitters.
static func _nearest_free(room: Dictionary, art: Vector2, squares: Array, held: Dictionary) -> Vector2i:
    var best := Vector2i(-1, -1)
    var best_d := TAP_REACH
    for sq in squares:
        if held.has(sq) or not walkable(room, sq) or piece_only(room, sq):
            continue
        var spot := spot_at(room, sq)
        var d := art.distance_to(Vector2(int(spot.get("x", 0)), int(spot.get("y", 0))))
        if d <= best_d:
            best = sq
            best_d = d
    return best

## The points a person walks through for a walked `path` (wire squares, from
## where they stood to where they stop): each square's middle on the way, then
## where they are drawn on the last.
static func route(room: Dictionary, path: Array) -> Array:
    var points: Array = []
    for i in range(1, path.size()):
        var square := square_of(path[i])
        if i == path.size() - 1:
            var spot := spot_at(room, square)
            points.append(Vector2(int(spot.get("x", 0)), int(spot.get("y", 0))))
        else:
            points.append(middle(room, square))
    return points

## A square from the wire ([x, y]), or (-1, -1) for none.
static func square_of(value) -> Vector2i:
    if value is Array and value.size() == 2:
        return Vector2i(int(value[0]), int(value[1]))
    return Vector2i(-1, -1)

## Whether the room's keeper may walk on `square` (LLM-769): what a player may,
## the keeper's own place, and the way out from behind their counter ('k' on
## the grid, the keeper's alone) — the engine's KeeperPath rule.
static func keeper_walkable(room: Dictionary, square: Vector2i) -> bool:
    return walkable(room, square) or square == room.get("keeper", {}).get("square", Vector2i(-1, -1)) \
        or _keeper_way(room, square)

## Whether `square` is behind the keeper's counter: their place, their way out
## from it, or a square the counter itself is on.
static func behind_counter(room: Dictionary, square: Vector2i) -> bool:
    return square == room.get("keeper", {}).get("square", Vector2i(-1, -1)) or _keeper_way(room, square) \
        or str(room.get("piece_at", {}).get(square, {}).get("kind", "")) == "counter"

## Whether `square` is the keeper's way out from behind their counter ('k').
static func _keeper_way(room: Dictionary, square: Vector2i) -> bool:
    var grid: Array = room.get("grid", [])
    return square.y >= 0 and square.y < grid.size() and square.x >= 0 and square.x < str(grid[square.y]).length() \
        and str(grid[square.y])[square.x] == "k"

## The squares the keeper walks from `from` to `to`, both ends included,
## stepping up, down, left and right over keeper_walkable squares; [] when `to`
## is not one or cannot be reached. `from` may be any square (where they are
## drawn mid-walk). In a room with a keeper's way they leave and come back to
## their place only by it, never through the counter, nor down through its front
## from a square of that way level with their place (the engine's keeperStep).
## Like the engine's path (LLM-1357), a seat crossed on the way costs as much as
## every square of the room together, so they go round chairs and benches
## whenever there is a way round; among ways that cost the same, the one found
## first, in the engine's order. A seat is a square of a chair or a bench, as
## the plan's pieces say (LLM-1385); a bench between its sitters is never `to`.
static func keeper_path(room: Dictionary, from: Vector2i, to: Vector2i) -> Array:
    if not keeper_walkable(room, to) or piece_only(room, to):
        return []
    if from == to:
        return [from]
    var home: Vector2i = room.get("keeper", {}).get("square", Vector2i(-1, -1))
    var grid: Array = room.get("grid", [])
    var has_way := false
    for row in grid:
        has_way = has_way or str(row).contains("k")
    var cross_seat := grid.size() * (str(grid[0]).length() if not grid.is_empty() else 0)
    var prev := {from: from}
    var cost := {from: 0}
    var settled := {}
    # The squares waiting, by what reaching them costs, each cost's in the
    # order they were queued: the cheapest taken first, the earliest among
    # equals, as the engine's heap does.
    var waiting := {0: [from]}
    var at_cost := 0
    var left := 1
    while left > 0:
        while not waiting.has(at_cost) or waiting[at_cost].is_empty():
            at_cost += 1
        var at: Vector2i = waiting[at_cost].pop_front()
        left -= 1
        if settled.has(at):
            continue
        settled[at] = true
        if at == to:
            var path: Array = [to]
            while path.front() != from:
                path.push_front(prev[path.front()])
            return path
        for d in [Vector2i(0, -1), Vector2i(1, 0), Vector2i(0, 1), Vector2i(-1, 0)]:
            var next: Vector2i = at + d
            if settled.has(next) or not keeper_walkable(room, next):
                continue
            if has_way and (at == home or next == home) and not _keeper_way(room, next if at == home else at):
                continue
            var upper: Vector2i = at if at.y < next.y else next
            if at.x == next.x and upper.y == home.y and _keeper_way(room, upper):
                continue
            var c: int = cost[at] + 1 + (cross_seat if _seat_square(room, next) and next != to else 0)
            if cost.has(next) and cost[next] <= c:
                continue
            cost[next] = c
            prev[next] = at
            if not waiting.has(c):
                waiting[c] = []
            waiting[c].append(next)
            left += 1
    return []

## The square under a point in room art px.
static func square_under(at: Vector2) -> Vector2i:
    return Vector2i(floori(at.x / SQUARE_PX), floori(at.y / SQUARE_PX))

## A square's middle, where someone standing on it or walking through it puts
## their feet. A room may end part way into its last row (the Tavern's strip in
## front of the near benches, LLM-1356): feet there stand just above the near wall.
## A room's `feet` puts them elsewhere on a square where the middle is in its
## furniture (LLM-1480).
static func middle(room: Dictionary, square: Vector2i) -> Vector2:
    var feet: Dictionary = room.get("feet", {})
    if feet.has(square):
        return feet[square]
    var size: Vector2i = room.get("size", Vector2i(128, 112))
    var feet_y := square.y * SQUARE_PX + SQUARE_PX - 2
    if (square.y + 1) * SQUARE_PX > size.y:
        feet_y = size.y - CUT_ROW_FEET
    return Vector2(square.x * SQUARE_PX + SQUARE_PX / 2, feet_y)

## Where the keeper stands to set a good down at `toward` (room art px — a
## seat's serve point on the table, or where a standing buyer is): the open
## floor square nearest it that the keeper can walk to from their place, never
## a chair or a bench nor one somebody holds (`taken`: square -> true). (-1, -1)
## when there is none — every such square is held, or the room has no way out
## from behind its counter.
static func serve_square(room: Dictionary, toward: Vector2, taken: Dictionary) -> Vector2i:
    var home: Vector2i = room.get("keeper", {}).get("square", Vector2i(-1, -1))
    var seats: Dictionary = room.get("piece_at", {})
    var best := Vector2i(-1, -1)
    var best_cost := INF
    var grid: Array = room.get("grid", [])
    for y in grid.size():
        for x in str(grid[y]).length():
            var sq := Vector2i(x, y)
            if seats.has(sq) or taken.has(sq) or not walkable(room, sq) or keeper_path(room, home, sq).is_empty():
                continue
            var spot := spot_at(room, sq)
            var cost := Vector2(int(spot["x"]), int(spot["y"])).distance_to(toward)
            if cost < best_cost:
                best_cost = cost
                best = sq
    return best

static func _spot(station: Dictionary) -> Dictionary:
    var at := square_of(station.get("at", null))
    var spot := {"x": at.x, "y": at.y, "facing": str(station.get("facing", "south")),
        "pose": str(station.get("pose", "stand")), "square": square_of(station.get("square", null))}
    var serve := square_of(station.get("serve", null))
    if serve != Vector2i(-1, -1):
        spot["serve"] = {"x": serve.x, "y": serve.y}
    if station.get("use", null) is Array:
        spot["use"] = (station["use"] as Array).duplicate()
    if station.has("id"):
        spot["id"] = str(station["id"])
    # A door or stairs (LLM-801): the room it leads to, and the art it is
    # drawn as, which a tap on means going through.
    if str(station.get("leads", "")) != "":
        spot["leads"] = str(station["leads"])
    var tap = station.get("tap", null)
    if tap is Array and tap.size() == 4:
        spot["tap"] = Rect2(int(tap[0]), int(tap[1]), int(tap[2]), int(tap[3]))
    return spot

## The room a tap at `art` (room art px) goes through to (LLM-801): a door or
## the stairs — a spot that leads somewhere, whose drawn rect holds the tap.
## "" for none.
static func way_at(room: Dictionary, art: Vector2) -> String:
    for spot in [room.get("door", {})] + room.get("spots", []):
        var tap = spot.get("tap", null)
        if tap is Rect2 and str(spot.get("leads", "")) != "" and (tap as Rect2).has_point(art):
            return str(spot["leads"])
    return ""

## The square a way is stood on to go through it (LLM-1226): that of the door or
## stairs that leads to `to`. (-1, -1) for none.
static func way_square(room: Dictionary, to: String) -> Vector2i:
    for spot in [room.get("door", {})] + room.get("spots", []):
        if str(spot.get("leads", "")) == to:
            return spot.get("square", Vector2i(-1, -1))
    return Vector2i(-1, -1)

## Where the player stands before they lie down on a bed tapped at `art`
## (LLM-1226): the room's bedside (a guest room's `rise` place), else the free
## floor drawn nearest the tap. (-1, -1) when there is none: they lie down from
## where they are.
static func bedside(room: Dictionary, art: Vector2, held := {}) -> Vector2i:
    for spot in room.get("spots", []):
        if (spot.get("use", []) as Array).has("rise"):
            var square: Vector2i = spot.get("square", Vector2i(-1, -1))
            if not held.has(square) and walkable(room, square):
                return square
    var floor: Array = []
    var grid: Array = room.get("grid", [])
    for y in grid.size():
        for x in str(grid[y]).length():
            floor.append(Vector2i(x, y))
    return _nearest_free(room, art, floor, held)

## Whether a tap at `art` falls on one of the room's beds — its cover and the
## pillow above it (LLM-801).
static func bed_at(room: Dictionary, art: Vector2) -> bool:
    var covers: Dictionary = room.get("covers", {})
    for spot in room.get("spots", []):
        if str(spot.get("pose", "")) != "sleep" or not covers.has(str(spot.get("id", ""))):
            continue
        var c: Dictionary = covers[str(spot["id"])]
        if Rect2(int(c["x"]), int(c["y"]) - 12, int(c["w"]), int(c["h"]) + 12).has_point(art):
            return true
    return false

## Spread people over a stall's spots — its customers, the hands beside its
## keeper (a room's people stand on their engine squares). `present` lists the
## actor ids to place (the keeper and the player's own character already taken
## out); `previous` is the last result's id -> spot index. Anyone already
## placed keeps their spot, so people do not shuffle as others come and go; a
## newcomer takes the spot their id hashes to, or the next free one. Returns
## {"spots": {id: index}, "more": n} where n counts the people who did not fit.
static func assign(spot_count: int, present: Array, previous: Dictionary) -> Dictionary:
    var taken := {}
    var out := {}
    var ids := present.duplicate()
    ids.sort()
    for id in ids:
        if previous.has(id):
            var keep := int(previous[id])
            if keep >= 0 and keep < spot_count and not taken.has(keep):
                taken[keep] = true
                out[id] = keep
    var more := 0
    for id in ids:
        if out.has(id):
            continue
        if taken.size() >= spot_count:
            more += 1
            continue
        var at := absi(hash(str(id))) % spot_count
        while taken.has(at):
            at = (at + 1) % spot_count
        taken[at] = true
        out[id] = at
    return {"spots": out, "more": more}
