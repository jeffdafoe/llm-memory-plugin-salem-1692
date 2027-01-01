extends CanvasLayer
## Building interior window (LLM-750). While the player's character is inside
## a structure that has a room (InteriorRooms), a framed window over the
## dimmed village shows the room and the people in it: the keeper (whoever
## works there) behind the bar, the others in the room's spots, the player's
## own character at the door, and "and N more" for anyone past the spots.
## Sleepers are upstairs and not drawn.
##
## main.gd opens it when the character goes in and closes it when they walk
## out; the ✕ (or a click on the dimmed village, or Esc) only hides it, and a
## click on the building reopens it. A click on a person opens the talk panel,
## which sits on the layer above, so the room stays in view behind the talk.
## A line spoken by someone drawn in the room shows as the village's speech
## bubble over their head (LLM-751); it survives a redraw of the room. The window reads the world each half
## second and rebuilds only when who is where has changed.
##
## A market stall (StallScenes, LLM-753) opens the same window while the
## character stands at the stall's counter — nobody but the keeper goes in.
## The keeper (whoever is inside the stall) stands behind the counter, the
## people at its loiter pin stand outside in front, and the goods the keeper
## sells (engine read pc/stall, refetched every few seconds) lie in piles on
## the floor behind and on the counter top. Layers, back to front: the stall,
## the floor piles, the keeper, the counter, the counter goods, the customers.
##
## People come and go on foot (LLM-754): once the window is open, someone who
## leaves turns and walks out — a stall's nearer side, a room's door — fading
## as they go, and a newcomer walks in the same way. Whoever works behind a
## stall's counter comes and goes by the door in its side (LLM-1179). The one tending a stall
## bustles along the counter every few seconds and stops, facing the
## customers, to speak. Clicks find people where they stand now.
##
## A sale at a stall is handed over the counter (LLM-756): the keeper walks
## along the counter to the buyer, sets the good down in front of them, and
## it goes to them; a good the keeper buys lies in front of the seller until
## the keeper comes for it.
##
## A smithy's work area (LLM-764): now and then a hand works the
## bellows, the forge fire flaring with each pull, and between customers a
## keeper hammers at the anvil. Behind the counter, a walk between
## the work area and the selling side goes round the counter's end.
##
## Mending (LLM-780): a keeper or hand mending this business works where they
## stand while the engine's repair runs — they swing the
## hatchet sideways (the map's chop), anyone else dips at each blow — with wood
## chips and a knock; no bustle, anvil or bellows meanwhile. A sale or a word
## stops the work a while.
##
## At the bar (LLM-781): an order for someone standing at a bar place (a
## station with use "drink") slides across the bar to its serve point and
## stays, eaten or drunk there, and is cleared from behind the bar. A
## drinker holds their drink (the drink-standing pose, the tankard
## off the bar meanwhile) until the empty is left for the keeper.
##
## PIXEL RULE (as repair_stage.gd): the room and the people are drawn in art
## pixels at a WHOLE number of screen pixels each, `k`; the window stretch is
## cancelled and the origin snapped to a whole screen pixel. People come from
## the world's own sprite builder, brought down from the village's draw scale
## to the room's.

signal opened
signal closed
## Where the talk panel may begin, in canvas px from the top of the screen: just
## under the window on a phone held upright (LLM-1410), 0 anywhere else.
signal talk_top_changed(y: float)
## The player closed the window (×, Esc, a click on the dimmed village) —
## not a close because they walked away. main.gd walks them out of a room
## (LLM-787); a stall has no inside to leave.
signal dismissed(structure_id: String, stall: bool)
signal person_clicked(npc_id: String)
## A tap on the floor or a free seat of a room the player's character is in
## (LLM-768): main.gd asks the engine to walk them there.
signal floor_tapped(square: Vector2i)
## A tap on a door or the stairs (LLM-801): main.gd asks the engine to take the
## player's character through to `to` ("hall", "bedroom_2", "common").
signal room_tapped(to: String)
## The player has sat down at the game on the table in the store room (LLM-1702).
signal tray_tapped
## A tap on the bed of the room upstairs the player's character is in
## (LLM-801): main.gd puts them to bed.
signal bed_tapped
## A tap on the bed they lie asleep in (LLM-1226): main.gd wakes them.
signal wake_tapped
## The player's character has got to where may_dance was said for (ask_dance_at):
## the time to ask (LLM-1355).
signal dance_offered
## The music has stopped here, or the window has closed: nothing to ask any more.
signal dance_over

const FONT_PATH := "res://assets/fonts/IMFellEnglish-Regular.ttf"
const MAX_PIXEL_SCALE := 4
## Never drawn smaller than this (LLM-763): a room too big for the window at
## this scale scrolls instead — drag (or the wheel) to pan.
const MIN_PIXEL_SCALE := 2
## Screen px above a scrolling stage left unclipped, for speech bubbles over
## the back row.
const BUBBLE_HEADROOM := 200.0
## Canvas px kept clear above the window (below the top bar, LLM-1392) and
## below it (above the talk panel's top while it is open, LLM-1387).
const TALK_GAP := 6.0
## Under the top bar (3), as the backdrop fills the screen and would take the
## bar's presses (LLM-1393), and under the talk panel (4), so that a talk opened
## from the room shows in front of it and the room stays in view behind.
const LAYER := 2
## Canvas px of room the stage keeps however tall the talk panel is (our
## keyboard can take it past half the screen): past that, the talk panel
## covers the window's bottom rather than the window losing its title row.
const MIN_STAGE_ABOVE_TALK := 120.0
## A phone held upright (LLM-1410): how much of the screen's height every room
## has, wide or narrow. The talk panel has the rest.
const UPRIGHT_ROOM_SHARE := 0.4
## A soft edge where the room goes on past the part shown (LLM-1387): its
## depth in canvas px, its darkest (at the edge itself), and its z — over the
## room's people and furniture and the wear sign (WEAR_Z), under speech
## bubbles (z 100) and the title row (TITLE_Z).
const FADE_DEPTH := 22.0
const FADE_ALPHA := 0.92
const FADE_Z := 90
const TITLE_Z := 95
## Screen px a press moves before it is a drag (a pan), not a tap — measured
## from the press, over the whole way moved.
const DRAG_START := 6.0
## Art px one wheel notch pans.
const WHEEL_STEP := 16.0
## The player zooms the room (LLM-1400) in whole steps of k, from the fit up to
## where the window still shows this many art px of it from top to bottom
## (a person, and a little above and below).
const ZOOM_ROWS := 40.0
const REFRESH_SECONDS := 0.5
## How long the windows take to follow a sudden change of light outside (a
## storm), in seconds for the whole way from dark to full day (LLM-1212).
const WINDOW_EASE := 4.0
## How long the fiddler plays to one side of the room before turning (LLM-1205).
## The stage is in its corner, so they only face it ahead or beside them.
const FIDDLE_TURN := Vector2(8.0, 18.0)
## The dimming world.gd gives a resting villager.
const RESTING_DIM := Color(0.58, 0.62, 0.75, 1.0)
## Room pixels per world pixel: a room is drawn at one 16 px art tile per
## 32 px map tile (InteriorRooms), so a room pixel covers two world pixels.
const ROOM_PX_PER_WORLD_PX := 0.5
## A person's click box around their feet, in art pixels.
const HIT_BOX := Rect2(-8, -28, 16, 28)
## Speech bubbles (LLM-751): the village's bubble over a speaker drawn in the
## room, its tail just above the head — room art px above the feet (a hat reaches
## about 35 above the feet).
const SpeechBubbleScript = preload("res://scripts/speech_bubble.gd")
const WorkAim = preload("res://scripts/work_aim.gd")
const WorkChipsScript = preload("res://scripts/work_chips.gd")
const Pointer = preload("res://scripts/pointer.gd")
const SleepFade = preload("res://scripts/sleep_fade.gd")
const ViewFollow := preload("res://scripts/view_follow.gd")
const StageBlanket := preload("res://scripts/stage_blanket.gd")
const BUBBLE_NODE := "SpeechBubble"
const BUBBLE_ANCHOR_Y := -36.0
## How often an open stall re-reads its shelf.
const WARES_SECONDS := 5.0
## Coming and going (LLM-754): someone who leaves turns and walks off this far
## (art px) toward the way out, fading over the last FADE_SECONDS; a newcomer
## walks in the same way. Whoever goes by a door that is drawn does not fade:
## they walk through it (THROUGH). WALK_SPEED is art px a second.
const WALK_OFF := 40.0
const WALK_SPEED := 24.0
const FADE_SECONDS := 0.5
## The door in a stall's side (LLM-1179) opens for whoever is within DOOR_REACH
## art px of its sill or past it, in DOOR_SWING seconds, and they walk on until
## DOOR_PAST art px beyond the scene's edge, out of sight.
const DOOR_REACH := 24.0
const DOOR_SWING := 0.45
const DOOR_PAST := 8.0
## The node that cuts someone off at the door's front jamb, and how far it
## reaches left of and above their feet.
const DOOR_CUT := "DoorCut"
const DOOR_CUT_ROOM := Vector2(64, 96)
## The meta of someone going through one of a room's drawn doors (LLM-1534): which
## door it is, by what _swing_open calls it. By the near door they walk on until
## they are out of sight, cut off at the room's bottom edge; NEAR_DOOR_PAST is how
## far below it (art px) nothing of them shows. In a doorway in the back wall (the
## Magistrate's, the upstairs hall's) they stand DOORWAY_IN behind the sill: the
## door opens on them, and shuts over them. A hall's open doorway is HALL_DOORWAY
## in its door's tap rect (which is wider), right of the open door. A vacant room's
## door stands open and shuts over nobody: they go on DOORWAY_ASIDE past the
## doorway's right side, behind the wall.
const THROUGH := "through"
const NEAR_DOOR_PAST := 40.0
## How long (s) a door stays open after someone is through it.
const DOORWAY_HOLD := 0.2
const DOORWAY_IN := 2.0
const DOORWAY_ASIDE := 12.0
const HALL_DOORWAY := Rect2(12, 4, 20, 30)
## How long a stall that has just shut waits to hear that its keeper left.
const SHUT_WAIT := 0.5
const LEAVING_PREFIX := "leaving_"
## The one tending a stall bustles behind the counter (LLM-754): every
## BUSTLE_MIN..BUSTLE_MAX seconds a walk to a point up to BUSTLE_REACH either
## side of their spot (or back to it) at BUSTLE_SPEED, then a look at the
## goods or the customers. Speaking stops them, facing the customers, for
## SPEAK_HOLD seconds.
const BUSTLE_MIN := 2.5
const BUSTLE_MAX := 6.0
const BUSTLE_REACH := 34.0
const BUSTLE_SPEED := 16.0
## A shift within a square (to a chore's own place, or back) is stepped, not jumped.
const STEP_OVER := 16.0
const SPEAK_HOLD := 4.0
## How long someone at work in a room stands for the player's words (LLM-1208):
## longer than an answer takes to come.
const TALK_HOLD := 20.0
## Whoever stands idle in a room looks at the one who spoke last (LLM-1712), for
## ATTEND_MIN..MAX seconds. Nobody turns at once: each waits TURN_MIN..MAX seconds
## first, also to turn back, so a room never turns as one.
const ATTEND_MIN := 15.0
const ATTEND_MAX := 20.0
const TURN_MIN := 0.3
const TURN_MAX := 2.0
## Work in a room goes in bouts (LLM-1242): CHORE_BOUT_MIN..MAX seconds at it,
## then CHORE_PAUSE_MIN..MAX seconds stood still, now and then (GLANCE_CHANCE)
## looking up at the room. After a pause a wiper or sweeper steps over to a new
## place near the chore's spot: a wiper along the counter or table, a sweeper
## about a small patch of floor (CHORE_ROAM_* px either way of the spot), at
## least CHORE_STEP_MIN px from where they were and CHORE_CLEAR px from anyone
## else.
const CHORE_BOUT_MIN := 3.0
const CHORE_BOUT_MAX := 6.0
const CHORE_PAUSE_MIN := 1.5
const CHORE_PAUSE_MAX := 3.5
const GLANCE_CHANCE := 0.35
const CHORE_ROAM_ALONG := 8.0
const CHORE_ROAM_SIDE := 3.0
const CHORE_ROAM_SWEEP := Vector2(8.0, 4.0)
const CHORE_STEP_MIN := 3.0
const CHORE_CLEAR := 12.0
## A stir this near a hearth fire's coals (room px) pokes it (LLM-1262).
const POKE_REACH := 40.0
## A hand working beside the keeper (LLM-759) stays put and turns between the
## goods and the customers every BUSTLE_MIN..BUSTLE_MAX seconds; the keeper's
## bustle keeps HAND_CLEAR art px from a hand's spot.
const HAND_CLEAR := 20.0
## A smithy's work area (LLM-764). When a hand would turn, BELLOWS_CHANCE of
## the time a hand walks to the bellows instead and pulls for
## PULL_MIN..PULL_MAX seconds, one hand at a time; each pull down presses the
## bellows and flares the fire, a glow that fades over FLARE_SECONDS. Between
## pulls the fire flickers, its glow FLICKER_MIN..FLICKER_MAX, a new one every
## FLICKER_STEP_MIN..FLICKER_STEP_MAX seconds (LLM-795). The flames (the
## scene's `flames`, LLM-1248) step through their frames every
## FLAME_STEP_MIN..FLAME_STEP_MAX seconds, roaring while the flare is above
## FLAME_ROAR.
##
## The forge work (LLM-1248, LLM-1256): one piece for each batch the keepers
## have in the works (the stall's `making`). While the batch runs the piece
## lies in the coals with the tongs in it, heating. When the keeper would
## bustle, FORGE_CHANCE of the time they go to it: out of the fire after
## REHEAT seconds (HEAT_MIN..HEAT_MAX for a piece gone cold on the anvil)
## while a free hand works the bellows; glowing to the anvil, hammered
## SMITH_MIN..SMITH_MAX seconds, SMITH_SOUND and sparks each time the smith
## animation reaches SMITH_STRIKE_FRAME (LLM-857), cooling at COOL_SECONDS from
## white heat toward black (HAMMER_COLDEST). VISIT_HEATS heats a visit, then
## the piece goes back in the fire (REST_SECONDS laying it in) and the keeper
## back to the counter. Its shape follows the batch: halfway through a heat's
## hammering it takes the shape of how far along the batch is
## (`making_progress`: the bar, rough from STAGE_ROUGH, the item from
## STAGE_ITEM).
##
## When the batch lands (its good leaves `making`) the piece is finished: the
## keeper goes for it at once (between customers), takes it out of the fire
## and quenches it in the tub for QUENCH_SECONDS — QUENCH_DIPS dips, each with
## QUENCH_SOUND and a big cloud of steam (QUENCH_STEAM times the steam of a
## blow) as the tongs reach QUENCH_PLUNGE_FRAME, steam rising off the water
## every WISP_SECONDS after, held in the water after the last; at the latest
## when the time is up the last dip goes in and is held QUENCH_AFTER more.
## Then they carry it to the counter and set it down, where it lies
## LAID_SECONDS and fades.
##
## A sale, speech, a customer or mending brings the keeper back: work in the
## coals stays there (the tongs left lying in it), quenched work goes on the
## counter, other work in the tongs is laid on the anvil.
const BELLOWS_CHANCE := 0.3
const PULL_MIN := 3.0
const PULL_MAX := 6.0
const FLARE_SECONDS := 0.7
const FLARE_ALPHA := 0.6
const FLARE_INNER := Color(1.0, 0.62, 0.22, 1.0)
const FLARE_OUTER := Color(1.0, 0.36, 0.08, 0.0)
const FLICKER_MIN := 0.12
const FLICKER_MAX := 0.3
const FLICKER_STEP_MIN := 0.08
const FLICKER_STEP_MAX := 0.2
const FLAME_STEP_MIN := 0.07
const FLAME_STEP_MAX := 0.13
const FLAME_ROAR := 0.35
const FORGE_CHANCE := 0.35
const HEAT_MIN := 3.0
const HEAT_MAX := 5.0
const REHEAT := 1.5
const SMITH_MIN := 4.0
const SMITH_MAX := 8.0
const SMITH_STRIKE_FRAME := 2
const SMITH_SOUND := "anvil_strike"
const VISIT_HEATS := 2
const REST_SECONDS := 1.0
const STAGE_ROUGH := 0.35
const STAGE_ITEM := 0.7
const COOL_SECONDS := 10.0
## Under the hammer the work never cools past dull red, so the quench always
## hisses; laid on the anvil it goes black.
const HAMMER_COLDEST := 0.25
const QUENCH_SECONDS := 8.0
const QUENCH_PLUNGE_FRAME := 1
const QUENCH_DIPS := 2
const QUENCH_AFTER := 1.5
const QUENCH_SOUND := "quench"
const QUENCH_STEAM := 1.8
const WISP_SECONDS := 0.7
const LAID_SECONDS := 30.0
const LAID_FADE := 1.0
## Where tongs left in the fire hold the work (room px), the work running
## into the coals; and the tongs' jaw in the smith frames, from the feet in
## cell px facing east (tools/char-art/target/work.py smith_east: the reins
## end at grid (39, 43), GROUND is cell (64, 88); the work sits 4 px higher,
## on the anvil's face rather than level with it).
const FIRE_JAW := Vector2(18, 47)
const SMITH_JAW := Vector2(23, -23)
## Sparks off a blow: SPARKS of them flung up to SPARK_REACH room px over
## SPARK_SECONDS. Steam off the quench: STEAM_PUFFS rising STEAM_RISE room px
## over STEAM_SECONDS.
const SPARKS := 5
const SPARK_REACH := 7.0
const SPARK_SECONDS := 0.45
const SPARK_COLOURS := [Color("fff4c4"), Color("fcd468"), Color("f6a032")]
const STEAM_PUFFS := 14
const STEAM_RISE := 14.0
const STEAM_SECONDS := 1.4
## Mending (LLM-780). The swing faces the nearer side of the scene, east or
## west: the pack's north chop reads as a swing the wrong way (LLM-747), and a
## south one would chop at the customers. A sprite with no chop dips MEND_DIP
## art px for MEND_DOWN seconds of every MEND_PERIOD, each mender on their own
## beat. The stand-in's blow lands MEND_REACH art px in front of the feet, at
## hand height.
const MEND_PERIOD := 0.9
const MEND_DOWN := 0.15
const MEND_DIP := 1.0
const MEND_REACH := Vector2(8.0, -12.0)
const MEND_SOUND := "hammer_miss"
## Behind the counter, a walk between the work area and the selling side goes
## round the counter's end, GATE_IN art px short of it.
const GATE_IN := 6.0
## A sale over a stall's counter (LLM-756): the good lies on the counter
## HANDOFF_HOLD seconds, then goes to its new owner over HANDOFF_AWAY seconds,
## sliding HANDOFF_SLIDE art px their way as it fades.
const HANDOFF_HOLD := 2.0
const HANDOFF_AWAY := 0.6
const HANDOFF_SLIDE := 14.0
## In a room (LLM-757) a sale is served from the bar at SERVE_SPEED art px a
## second. A good eaten at the table stays there while the meal runs
## (world.meals, LLM-758); a good with no meal that takes time (ale, bread)
## stays TABLE_SECONDS. Then the keeper clears it.
const SERVE_SPEED := 48.0
const TABLE_SECONDS := 30.0
## A keeper who can get out from behind the counter (LLM-769) sets the good on
## the bar, takes it up after PICK_UP_HOLD seconds and carries it at
## CARRY_LIFT art px above their feet to the buyer.
const PICK_UP_HOLD := 0.8
## A sale waiting for the goods sheet asks for it again after
## SHEET_RETRY_SECONDS, doubling each time up to SHEET_RETRY_MAX; after
## SHEET_RETRY_LIMIT tries the waiting sales are shown no more (LLM-772).
const SHEET_RETRY_SECONDS := 3.0
const SHEET_RETRY_MAX := 60.0
const SHEET_RETRY_LIMIT := 6
const CARRY_LIFT := 9.0
## A good carried by a keeper facing east or west is held this far (art px)
## to that side, in front of them (LLM-775).
const CARRY_SIDE := 5.0
## A bundle's goods (LLM-770) stand BUNDLE_STEP art px apart, in hand and on
## the table.
const BUNDLE_STEP := 10.0
## A sleeper is drawn lying on the pillow: this far down (room art px).
const DOZE_DROP := 4.0
## Drinks a guest at the bar holds rather than leaves on it
## (LLM-781).
const BAR_DRINKS := ["ale", "small_ale", "mulled_ale", "cider"]
## What nobody eats with a spoon: someone served it at a table sits still.
const DRINKS := BAR_DRINKS + ["water", "water_from_the_well", "water_from_well", "well_water", "milk", "coca_tea", "calming_draught"]
## A finished meal's dish shows its empty picture (the goods sheet's kinds)
## until it is cleared.
const EMPTY_DISH := {"porridge": "porridge_empty", "hasty_pudding": "porridge_empty", "stew": "stew_empty",
    "ale": "ale_empty", "small_ale": "ale_empty", "mulled_ale": "ale_empty", "cider": "ale_empty",
    "fried_meat": "plate_empty", "journeycake": "plate_empty"}

## A name tag (LLM-761): hovering a person shows their name and role (the
## village popup's colours), hovering a good its name; a tap shows it
## TAG_SECONDS. A good's hit box is the lower GOOD_BOX of its cell.
## A tap on a good with a description (LLM-894) adds the description,
## wrapped to TAG_TEXT_WIDTH, and the tag stays until the next tap.
const TAG_SECONDS := 2.5
## How long a tap on a door, the stairs or the bed waits for the walk there
## before it gives up (LLM-1226): longer than any walk across a room.
const AFTER_WALK_SECONDS := 12.0
## What a door or the stairs says when someone stands on it (LLM-1226).
const WAY_BLOCKED := "Someone is in the way."
## Said when a walk to a way or the bed was not seen to get there (LLM-1395).
const WALK_NOT_SEEN := "You did not get there. Tap again."
## A door in the upstairs hall swings open for whoever comes out of the room
## behind it or goes in (LLM-1227), and shuts HALL_DOOR_HOLD seconds after —
## the village's building doors' hold (building_doors.gd). Going in, the
## player's own door opens HALL_DOOR_SWING seconds before they step through.
const HALL_DOOR_HOLD := 1.2
const HALL_DOOR_SWING := 0.45
## The creak a hall door makes as it opens: the stalls' and the village's.
const HALL_DOOR_SOUND := "outhouse_door"
## The flap in the bar (LLM-1480): the keeper stands at it FLAP_SWING seconds
## while it lifts, goes through, and it drops behind them. FLAP_CLEAR is where
## it must stay up over them: this far behind and in front of the way through.
const FLAP_SWING := 0.35
const FLAP_SOUND := "bar_flap"
const FLAP_CLEAR := Vector2(22.0, 8.0)
## A room with one candle for its light (InteriorRooms `candle`, LLM-1702): the colour of its
## light on people, and how wide (room art px) and how strong its glow is as the flame plays.
const CANDLE_LIGHT := Color(1.0, 0.93, 0.8)
const CANDLE_GLOW := 46.0
const CANDLE_GLOW_ALPHA := 0.16
## What _swing_open calls the Magistrate's door, which leads to no room (LLM-1326).
const COURT_DOOR := "court"
const TAG_TEXT_WIDTH := 200.0
const GOOD_BOX := Rect2(0, 12, 16, 20)
const TAG_BG := Color(0.10, 0.08, 0.06, 0.92)
const TAG_BORDER := Color(0.45, 0.35, 0.22, 0.8)
const TAG_TEXT := Color(0.85, 0.75, 0.55, 1.0)
const TAG_TEXT_DIM := Color(0.63, 0.56, 0.44, 1.0)

## The wear plaque (LLM-858): walking into a worn place, an old frontier
## style sign of three planks on two battens, in the middle of the room, says
## so, once for each place and level of wear. The art is our own (tools/landscape-art/ui.py
## paints it): a 9-slice drawn at WEAR_PLAQUE_PX window units per art px; if
## it is missing the plaque is drawn in plain colours.
const WEAR_PLAQUE_ART := "res://assets/ui/wear-plaque.png"
const WEAR_PLAQUE_PX := 3
## Its cut ends and battens in art px (ui.py PLAQUE_SLICE; the right end
## also holds the shadow's column), kept whole while the middle stretches to
## fit the words. Its height is never stretched.
const WEAR_PLAQUE_END := 12
## Its height in window units: the art's 32 rows (the battens standing out
## above and below three planks, and the shadow) at WEAR_PLAQUE_PX.
const WEAR_PLAQUE_HEIGHT := 96.0
## The words sit on the middle plank, clear of the battens; the bottom pad is
## the shadow's row.
const WEAR_PAD_X := 39
const WEAR_PAD_TOP := 0
const WEAR_PAD_BOTTOM := 3
## The least gap the plaque keeps from the room picture's sides.
const WEAR_GAP := 16.0
## The room shows first; then the plaque fades in, stays long enough to read
## and fades out. A click on it puts it away sooner.
const WEAR_DELAY := 0.5
const WEAR_FADE_IN := 0.4
const WEAR_HOLD := 4.0
const WEAR_FADE_OUT := 0.6
## The lettering: IM Fell Great Primer SC, the large small-capital cut of the
## Fell types (cut in England c. 1670-90; OFL), as a painted Roman sign.
const WEAR_FONT_PATH := "res://assets/fonts/IMFellGreatPrimerSC-Regular.ttf"
const WEAR_FONT_SIZE := 24
## In a narrow room the sentence on one plank steps down to
## WEAR_FONT_FULL_MIN, then the sentence lettered across all three planks
## (one line a plank) does the same, then the short line from WEAR_FONT_SIZE
## to WEAR_FONT_MIN, before anything is cut: large reads better than small.
const WEAR_FONT_FULL_MIN := 20
## One plank to the next, in window units (ui.py: 9 art rows a plank): the
## lines of a sentence lettered across the planks sit this far apart.
const WEAR_PLANK_PITCH := 27
const WEAR_FONT_MIN := 16
## The words painted on in a dulled off-white, unevenly and worn in places,
## the unevenness on the sign's own pixel grid (painted_letters.gdshader).
const WEAR_INK := Color("e0d2b2")
## The display cut's strokes are fine; a little more body to carry on wood.
const WEAR_EMBOLDEN := 0.6
const WEAR_PAINT := preload("res://scripts/painted_letters.gdshader")
## The plain stand-in: the sign's brown wood and its dark outline.
const WEAR_WOOD := Color("8e5c35")
const WEAR_WOOD_EDGE := Color("2a1810")
## What the plaque says for each of the engine's conditions of wear
## (sim.BusinessCondition), %s the place's name — one line each: the plaque's
## height is the art's.
const WEAR_LINES := {
    "worn": "%s is worn from hard use.",
    "badly_worn": "%s is battered and badly in need of repair.",
}
## The same, short, for a narrow window: the title just beside it names the
## place.
const WEAR_SHORT_LINES := {
    "worn": "Worn from hard use.",
    "badly_worn": "Badly in need of repair.",
}
## Over the room's people and furniture, which sort among themselves by
## z_index (a bench's seats run 0..n).
const WEAR_Z := 64
## The dark laid over the room picture behind the sign while it shows, so it
## reads as something to deal with; at the sign's full strength.
const WEAR_VEIL := Color(0, 0, 0, 0.38)

var world: Node2D = null
var pc_actor_id := ""
var structure_id := ""
## The room of the structure shown (LLM-801): "" for its common room, else
## "hall", "bedroom_2", … Only the people in it are drawn.
var room_name := ""
## The bedrooms nobody has taken, from /pc/me — their doors in the hall stand
## open (LLM-801).
var vacant_rooms: Array = []
## The bedroom the player holds here, from /pc/me (LLM-847): a pointer
## (LLM-855) marks its door in the hall. "" for none.
var my_room := ""
var _blanket: StageBlanket = null
## In _after_walk: to the game on the table, no room of its own.
const TRAY := "the tray"
var _tray: Node2D = null
## The glow of the room's one candle (_draw_candle), null in every other room.
var _candle_glow: Sprite2D = null
## Where the last tap on a door or the stairs fell (room art px): a refusal's
## line is shown there.
var _way_tap := Vector2.ZERO
## A tap on a door, the stairs or the bed walks the character there first
## (LLM-1226); this is what they do on arriving: {"square": the square they
## walk to, "to": the room they go through to (InteriorRooms.OUTSIDE out of
## the building, "" to lie down), "left": seconds before it goes anyway}. {}
## for nothing waiting. A newer tap replaces it.
var _after_walk: Dictionary = {}
## Where the player is to be asked to dance once their walk has brought them there,
## and the seconds that is waited for (LLM-1355); {} for nowhere. A newer tap drops it.
var _dance_ask: Dictionary = {}
## The open floor that the last tap asked for, or (-1, -1): the answer to an older walk
## asks nothing.
var _floor_asked := Vector2i(-1, -1)
## The music was heard here in the last frame.
var _music_here := false
## The player's character is asleep (set_asleep): a tap on their bed wakes
## them, a tap anywhere else wakes them and walks them there (LLM-1226).
var asleep := false
## The hall's doors swinging open (LLM-1227): the room a door leads to ->
## seconds before it shuts.
var _door_open_left: Dictionary = {}
## The door in the room's near wall (LLM-1233): how far open it is, 0 shut to
## 1 open, and the seconds it stays open; its sprite and its floor shadow's.
var _near_swing := 0.0
var _near_hold := 0.0

## The Magistrate's door (LLM-1326): its picture, how far open it is (0..1) and the
## seconds it is still held open.
var _court_door: Sprite2D = null
var _court_swing := 0.0
var _court_hold := 0.0
var _near_door: Sprite2D = null
## The bar's flap (LLM-1480): how far it is lifted, 0 shut to 1 open, and its
## sprite.
var _flap_swing := 0.0
var _flap: Sprite2D = null
var _near_shade: Sprite2D = null
## Everyone inside this building at the last redraw: id -> {"room": the room
## they were in, "square": where they were drawn in this one, or (-1, -1)} —
## to see someone come out of a door or go in by it (LLM-1227). Primed (false
## until then) at the first redraw of a room, so a window opening on someone at
## a door swings nothing.
var _doorway_seen: Dictionary = {}
var _doorway_primed := false
var room: Dictionary = {}
var k := 1

var root: Control = null
var backdrop: ColorRect = null
var sheet: PanelContainer = null
var title_label: Label = null
var close_button: Button = null
var stage: Control = null
var more_label: Label = null
## The talk panel's sheet (main.gd, set_talk_sheet): while it shows, the
## window keeps above it (LLM-1387).
var talk_sheet: Control = null
var _center: CenterContainer = null
## The soft edges, by side (SIDE_TOP, …): TextureRects over the stage.
var _fades: Dictionary = {}

## Test seam: path -> Texture2D, used in place of a download.
var texture_hook: Callable = Callable()
## Test seam: structure id -> the pc/stall wares array, used in place of the
## request.
var wares_hook: Callable = Callable()
## Test seam: path -> nothing, called in place of the HTTP request a fetch
## would send; the test answers through _on_fetch_done.
var fetch_hook: Callable = Callable()
## Test seam: sound name -> nothing, called in place of the Sound autoload.
var sound_hook: Callable = Callable()

static var _textures: Dictionary = {}

var _scene: Node2D = null
## Holds the scene; clips it to the stage only while it scrolls.
var _clip: Control = null
## The part of the room shown, in art px: its top-left (`_pan`) and size
## (`_view`, the room's size when it all fits). `_centre_pan` centres the
## view on the door at the next layout (set on open).
var _pan := Vector2.ZERO
var _view := Vector2.ZERO
var _centre_pan := false
## A press on the stage, waiting to be a tap or (on a scrolling stage) a drag:
## {at, pan, drag}.
var _press: Dictionary = {}
## The player's zoom (LLM-1400): whole steps of k above `_fit_k`, the scale at
## which the room fits, up to `_most_k`. Back to the fit when the window opens
## on a new room.
var zoom_steps := 0
var _fit_k := 1
## On a phone held upright a wide room shows only in part, and the view goes
## with the player's character (LLM-1410): from when the window opens or they
## set off, until the player drags or zooms the room to look around.
var _view_follow := ViewFollow.new()
## The margins between the window's edge and what is in it.
var _pad: MarginContainer = null
## The last talk_top_changed.
var _talk_top := 0.0
var _most_k := 1
## Fingers down (index -> canvas position), and the pinch they make once two
## are down: {k, span} as it began. Cleared when the last finger lifts.
var _touches: Dictionary = {}
var _pinch: Dictionary = {}
var _background: Sprite2D = null
## The daylight in the room's windows and on its floor (the room's `daylight`
## sheet, LLM-1212), over the backdrop, which is the room at night: as opaque
## as there is light outside (world.window_light).
var _daylight: Sprite2D = null
## The glow over a smithy's forge fire, and how bright it is now (0..1).
var _fire: Sprite2D = null
var _flare := 0.0
## The fire's glow between pulls, and how long until it changes.
var _flicker := 0.0
var _flicker_left := 0.0
var _fire_rng := RandomNumberGenerator.new()
## A smithy's bellows (`bellows_art`): frame 0 open, 1 pressed.
var _bellows_art: Sprite2D = null
## The forge's flames (LLM-1248): the scene's `flames` sheet, a row at rest
## and a row roaring; the frame shown and how long until the next.
var _flames: Sprite2D = null
var _flame_left := 0.0
var _flame_rng := RandomNumberGenerator.new()
## The forge work (LLM-1248): where the piece is ("" none, "hand" in the
## keeper's tongs, "fire" left in the coals, "anvil" laid on the anvil), its
## shape (0 the bar, 1 rough, 2 the item), how hot (0 black .. 1 white heat),
## the good it is becoming, when the latest batch of that good had landed as
## it was begun (`made`, from `last_made`), whether its batch has landed
## (LLM-1256: then it is finished, to be quenched and set on the counter) and
## whether it has been quenched.
var _work := _no_work()
## What the keepers have a batch of in the works (pc/stall `making`), how far
## along each is, 0..1 (`making_progress`, LLM-1256), and when each good's
## latest batch landed, unix ms (`last_made`).
var _making: Array = []
var _making_progress: Dictionary = {}
var _last_made: Dictionary = {}
## The finished piece set on the counter, and the seconds it lies there.
var _laid: Node2D = null
var _laid_left := 0.0
## The work drawn off the keeper: the tongs lying in the fire and the piece
## in them, the piece laid on the anvil. _held rides on the keeper: the tongs
## hanging from their hand and the piece in them, or the piece alone at the
## jaw of the tongs their pose draws.
var _work_layer: Node2D = null
var _fire_tongs: Sprite2D = null
var _fire_piece: Node2D = null
var _anvil_piece: Node2D = null
var _held: Node2D = null
## Sparks and steam, over the people.
var _fx: Node2D = null
## A stall's side door standing open, and how far (0 shut .. 1 open).
var _side_door: Sprite2D = null
var _door_swing := 0.0
## The stall has shut: the window closes once nobody is on the way out by the
## door (close_when_out).
var _shutting := false
var _shut_wait := 0.0
## Stall layers (empty for a room): floor piles, the keeper, the counter, the
## goods on it. A room's people all go in _people, as do a stall's customers.
var _goods_back: Node2D = null
var _staff: Node2D = null
var _counter: Sprite2D = null
var _goods_front: Node2D = null
## A room's animated pieces (InteriorRooms `anims`), over the room and its
## counter, under the people; `_anim_time` runs while the window is open.
var _anims: Node2D = null
var _anim_time := 0.0
## Goods changing hands over the counter, above the goods on it — and in a
## room the dishes on the tables (meta "buyer" and "item").
var _handoff: Node2D = null
## Handoffs (and in a room, dishes to clear: {"clear": dish}) waiting their
## turn, and the one under way ({} when none).
var _handoffs: Array = []
var _handoff_now: Dictionary = {}
var _people: Node2D = null
var _font: Font = null
var _stretch := Vector2.ONE
## A stall's customers' spots, sticky (InteriorRooms.assign).
var _assigned: Dictionary = {}
## In a room, where each drawn person stands this draw (id -> spot), from
## their engine square — the handoffs serve to it.
var _spot_of: Dictionary = {}
## A stall's hands' spots beside the keeper, sticky like _assigned.
var _assigned_hands: Dictionary = {}
var _signature := ""
var _fiddle_facing := "south"
var _fiddle_left := FIDDLE_TURN.x
var _refresh_left := 0.0
var _hits: Array = []
var _fetching: Dictionary = {}
var _wares: Array = []
var _wares_left := 0.0
var _http_wares: HTTPRequest = null
## False while open() draws the room as it is; true after, when a change in
## who is here is someone coming or going.
var _entrances := false
var _bustle_left := 0.0
## Who is standing to talk instead of working: id -> seconds left (_chores).
var _talk_hold := {}
## Whom each one looks at (LLM-1712): id -> {"to": the speaker's id, "left": seconds}.
## And how those who stand idle are seen: id -> {"facing", "wait": seconds until they
## turn, -1 while they look where they want to}. Kept here, not on the holders, so a
## redraw does not turn anyone.
var _attention := {}
var _looks := {}
var _attend_rng := RandomNumberGenerator.new()
## Where each worker is in their bout of work (LLM-1242): id -> {"working",
## "left" (seconds), "glance", "node" (the drawn holder's instance id)}. Gone
## while they walk, talk or do anything else, so they come back to it with a
## fresh bout.
var _chore_beat := {}
var _chore_rng := RandomNumberGenerator.new()
## A mender who spoke stops the work this many seconds more (id -> seconds).
## Kept here, not on the holder, so a redraw does not cut it short.
var _mend_hold: Dictionary = {}
var _sheet_retry_left := 0.0
var _sheet_retries := 0
var _bustle_rng := RandomNumberGenerator.new()
## The name tag and what it is on: {} when hidden, else {kind: "person" | "good",
## id (a person), node (a good)}. _tag_left > 0 while a tap's tag is up.
var tag: PanelContainer = null
var tag_name: Label = null
var tag_role: Label = null
## A tapped good's description (LLM-894), wrapped under its name.
var tag_text: Label = null
var _tag_on: Dictionary = {}
var _tag_left := 0.0
## Where a press on the backdrop went down (LLM-1392), INF for none.
var _backdrop_press := Vector2.INF
## The wear plaque (LLM-858) and its words.
var wear_plaque: PanelContainer = null
var wear_label: Label = null
## The dark over the room picture behind the sign.
var wear_veil: ColorRect = null
var _wear_tween: Tween = null
var _wear_font_size := WEAR_FONT_SIZE
## The lines the plaque may show, the full one first, then the short one.
var _wear_lines: Array = []
## The plaque up or waiting to fade in: {sid, condition}; {} when none.
var _wear_now: Dictionary = {}
## The condition of wear each place's plaque was last shown for: structure id
## -> "worn" | "badly_worn". For this run of the client only; a reload shows
## each worn place once more.
var _wear_shown: Dictionary = {}
## The sleep twilight over the window (LLM-890). The world's fade
## (sleep_fade.gd) is on layer 0, under this window; this tint follows it with
## the same colour and timings, over the sheet only, so the dimmed village
## around the window is not darkened twice.
var _sleep_tint: ColorRect = null
var _sleep_tween: Tween = null


func _ready() -> void:
    layer = LAYER
    _font = load(FONT_PATH) if ResourceLoader.exists(FONT_PATH) else ThemeDB.fallback_font
    _build_ui()
    visible = false
    set_process(false)
    get_viewport().size_changed.connect(_relayout)


func _build_ui() -> void:
    root = Control.new()
    root.set_anchors_preset(Control.PRESET_FULL_RECT)
    root.mouse_filter = Control.MOUSE_FILTER_STOP
    add_child(root)

    # The village stays visible around the window, dimmed.
    backdrop = ColorRect.new()
    backdrop.color = Color(0, 0, 0, 0.4)
    backdrop.set_anchors_preset(Control.PRESET_FULL_RECT)
    backdrop.mouse_filter = Control.MOUSE_FILTER_STOP
    backdrop.gui_input.connect(_on_backdrop_input)
    root.add_child(backdrop)

    _center = CenterContainer.new()
    _center.set_anchors_preset(Control.PRESET_FULL_RECT)
    _center.mouse_filter = Control.MOUSE_FILTER_IGNORE
    root.add_child(_center)

    sheet = PanelContainer.new()
    sheet.mouse_filter = Control.MOUSE_FILTER_STOP
    _center.add_child(sheet)

    var pad := MarginContainer.new()
    _pad = pad
    for side in ["margin_left", "margin_right", "margin_bottom"]:
        pad.add_theme_constant_override(side, 10)
    pad.add_theme_constant_override("margin_top", 6)
    sheet.add_child(pad)

    var vb := VBoxContainer.new()
    vb.add_theme_constant_override("separation", 6)
    pad.add_child(vb)

    var head := HBoxContainer.new()
    # A speech bubble (z 100) rising above the picture still goes over it.
    head.z_index = TITLE_Z
    vb.add_child(head)
    title_label = _label(18, Color(0.95, 0.86, 0.66))
    title_label.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    head.add_child(title_label)
    close_button = Button.new()
    # "×", not "✕": the default font has no U+2715, and a browser shows the
    # missing-glyph box (a desktop run hides it behind a system font).
    close_button.text = "×"
    close_button.add_theme_font_size_override("font_size", 24)
    close_button.custom_minimum_size = Vector2(44, 44)
    close_button.focus_mode = Control.FOCUS_NONE
    close_button.pressed.connect(dismiss)
    head.add_child(close_button)

    stage = Control.new()
    stage.name = "Stage"
    # Not clipped: a speech bubble over the back row rises past the room's top.
    stage.clip_contents = false
    stage.mouse_filter = Control.MOUSE_FILTER_STOP
    stage.size_flags_horizontal = Control.SIZE_SHRINK_CENTER
    stage.gui_input.connect(_on_stage_input)
    stage.mouse_exited.connect(_on_stage_mouse_exited)
    stage.item_rect_changed.connect(_snap)
    vb.add_child(stage)

    _clip = Control.new()
    _clip.name = "Clip"
    _clip.mouse_filter = Control.MOUSE_FILTER_IGNORE
    stage.add_child(_clip)
    for side in [SIDE_TOP, SIDE_BOTTOM, SIDE_LEFT, SIDE_RIGHT]:
        var fade := TextureRect.new()
        fade.name = "Fade%d" % side
        fade.mouse_filter = Control.MOUSE_FILTER_IGNORE
        fade.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
        fade.stretch_mode = TextureRect.STRETCH_SCALE
        # The project draws nearest; a smooth ramp wants linear.
        fade.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
        fade.z_index = FADE_Z
        fade.texture = _fade_texture(side)
        fade.visible = false
        stage.add_child(fade)
        _fades[side] = fade
    _scene = Node2D.new()
    _clip.add_child(_scene)
    _background = Sprite2D.new()
    _background.centered = false
    _scene.add_child(_background)
    _daylight = Sprite2D.new()
    _daylight.name = "Daylight"
    _daylight.centered = false
    _scene.add_child(_daylight)
    _bellows_art = Sprite2D.new()
    _bellows_art.name = "Bellows"
    _bellows_art.centered = false
    _bellows_art.hframes = 2
    _scene.add_child(_bellows_art)
    _side_door = Sprite2D.new()
    _side_door.name = "SideDoor"
    _side_door.centered = false
    _side_door.hframes = StallScenes.DOORWAY["frames"]
    _side_door.visible = false
    _scene.add_child(_side_door)
    _work_layer = Node2D.new()
    _work_layer.name = "Work"
    _scene.add_child(_work_layer)
    _fire_tongs = Sprite2D.new()
    _fire_tongs.centered = false
    _work_layer.add_child(_fire_tongs)
    _fire_piece = _new_piece()
    _work_layer.add_child(_fire_piece)
    _anvil_piece = _new_piece()
    _work_layer.add_child(_anvil_piece)
    _held = Node2D.new()
    _held.name = "Held"
    var hanging := Sprite2D.new()
    hanging.name = "Tongs"
    hanging.centered = false
    _held.add_child(hanging)
    _held.add_child(_new_piece())
    _work_layer.add_child(_held)
    _flames = Sprite2D.new()
    _flames.name = "Flames"
    _flames.centered = false
    _flames.visible = false
    _scene.add_child(_flames)
    _fire = Sprite2D.new()
    _fire.name = "Fire"
    _fire.centered = false
    _fire.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
    var add := CanvasItemMaterial.new()
    add.blend_mode = CanvasItemMaterial.BLEND_MODE_ADD
    _fire.material = add
    _fire.visible = false
    _scene.add_child(_fire)
    _goods_back = Node2D.new()
    _scene.add_child(_goods_back)
    _staff = Node2D.new()
    # The keeper at a smithy's anvil stands in front of a hand at the forge.
    _staff.y_sort_enabled = true
    _scene.add_child(_staff)
    _fx = Node2D.new()
    _fx.name = "Sparks"
    _scene.add_child(_fx)
    _counter = Sprite2D.new()
    _counter.centered = false
    _scene.add_child(_counter)
    _anims = Node2D.new()
    _scene.add_child(_anims)
    _goods_front = Node2D.new()
    _scene.add_child(_goods_front)
    _handoff = Node2D.new()
    _scene.add_child(_handoff)
    _people = Node2D.new()
    _people.y_sort_enabled = true
    _scene.add_child(_people)

    more_label = _label(15, Color(0.85, 0.78, 0.62))
    more_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
    more_label.visible = false
    # Part of the window's frame: above the talk panel, the stage makes room.
    more_label.visibility_changed.connect(_relayout)
    vb.add_child(more_label)

    # Over everything, never in the way of a click.
    tag = PanelContainer.new()
    tag.mouse_filter = Control.MOUSE_FILTER_IGNORE
    tag.visible = false
    var style := StyleBoxFlat.new()
    style.bg_color = TAG_BG
    style.set_border_width_all(1)
    style.border_color = TAG_BORDER
    style.set_corner_radius_all(4)
    style.content_margin_left = 8.0
    style.content_margin_right = 8.0
    style.content_margin_top = 4.0
    style.content_margin_bottom = 4.0
    tag.add_theme_stylebox_override("panel", style)
    var tag_box := VBoxContainer.new()
    tag_box.add_theme_constant_override("separation", 0)
    tag_box.mouse_filter = Control.MOUSE_FILTER_IGNORE
    tag.add_child(tag_box)
    tag_name = _label(15, TAG_TEXT)
    tag_box.add_child(tag_name)
    tag_role = _label(12, TAG_TEXT_DIM)
    tag_box.add_child(tag_role)
    tag_text = _label(12, TAG_TEXT_DIM)
    tag_text.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
    tag_text.custom_minimum_size = Vector2(TAG_TEXT_WIDTH, 0)
    tag_text.visible = false
    tag_box.add_child(tag_text)
    root.add_child(tag)

    _build_wear_plaque()

    _sleep_tint = ColorRect.new()
    _sleep_tint.name = "SleepTint"
    _sleep_tint.color = SleepFade.FADE_COLOR
    _sleep_tint.modulate.a = 0.0
    _sleep_tint.mouse_filter = Control.MOUSE_FILTER_IGNORE
    root.add_child(_sleep_tint)
    sheet.item_rect_changed.connect(_fit_sleep_tint)


func _label(font_size: int, color: Color) -> Label:
    var l := Label.new()
    l.add_theme_font_override("font", _font)
    l.add_theme_font_size_override("font_size", font_size)
    l.add_theme_color_override("font_color", color)
    return l


## Show the room — or the stall — of `sid`: its common room, or with `in_room`
## one of its rooms upstairs (LLM-801). Anything else is a no-op.
func open(sid: String, in_room := "") -> void:
    var r := _scene_of(sid, in_room)
    if r.is_empty():
        return
    if world != null and world.has_signal("npc_spoke") and not world.npc_spoke.is_connected(_on_npc_spoke):
        world.npc_spoke.connect(_on_npc_spoke)
    if world != null and world.has_signal("pay_resolved") and not world.pay_resolved.is_connected(on_pay_resolved):
        world.pay_resolved.connect(on_pay_resolved)
    if world != null and world.has_signal("npc_meal_started") and not world.npc_meal_started.is_connected(_on_meal_started):
        world.npc_meal_started.connect(_on_meal_started)
    if world != null and world.has_signal("world_ready") and not world.world_ready.is_connected(_on_world_ready):
        world.world_ready.connect(_on_world_ready)
    if world != null and world.has_signal("npc_meal_ended") and not world.npc_meal_ended.is_connected(_on_meal_ended):
        world.npc_meal_ended.connect(_on_meal_ended)
    var was_open := visible
    hide_tag()
    if _carrying():
        _carry_drop(_handoff_now["good"])
    for child in _handoff.get_children():
        # Its tween is bound to it and dies with it; stopped first all the same.
        if child.has_meta("tween"):
            (child.get_meta("tween") as Tween).kill()
        child.free()
    _handoffs = []
    _handoff_now = {}
    _mend_hold = {}
    _talk_hold = {}
    _attention = {}
    _looks = {}
    _chore_beat = {}
    _sheet_retries = 0
    _sheet_retry_left = SHEET_RETRY_SECONDS
    if not visible or sid != structure_id or in_room != room_name:
        zoom_steps = 0
        _kegs = 0     # not what stood here last time: the engine says in a moment
        _tapped = ""
    if sid != structure_id or in_room != room_name:
        _assigned = {}
        _assigned_hands = {}
        _spot_of = {}
        _wares = []
        _making = []
        _making_progress = {}
        _last_made = {}
        _work = _no_work()
        _after_walk = {}
        _door_open_left = {}
        _near_swing = 0.0
        _near_hold = 0.0
        _flap_swing = 0.0
        _doorway_seen = {}
        _doorway_primed = false
    # Out of a room upstairs into the hall: its door swings shut behind them
    # (LLM-1227).
    var came_out_of := room_name if visible and sid == structure_id and in_room != room_name else ""
    # In from the village (LLM-1233): the window opens on a new building.
    var came_in := not visible or sid != structure_id
    if came_in:
        _court_swing = 0.0
        _court_hold = 0.0
    structure_id = sid
    room_name = in_room
    room = r
    # A near door its keeper holds open is open already (LLM-1293).
    if _keeper_holds_near_door():
        _near_swing = 1.0
    # A room has no × (LLM-1226): its doors are the way through and out. A
    # stall has no inside to leave, so its window keeps one — as does a room
    # whose floor plan has not landed, which has no door to tap yet.
    close_button.visible = is_stall() or not room.has("door")
    # Goods changing hands: at a stall under the customers in front of the
    # counter; in a room over everyone, as they lie on the bar and tables,
    # which now sort among the people (LLM-767).
    _scene.move_child(_handoff, -1)
    if is_stall():
        _scene.move_child(_people, -1)
    _press = {}
    _backdrop_press = Vector2.INF
    _shutting = false
    _door_swing = 0.0
    _side_door.visible = false
    _centre_pan = true
    if came_out_of != "":
        _swing_open(came_out_of)
    elif came_in and _pc_on_door():
        _swing_open(InteriorRooms.OUTSIDE)
    title_label.text = str(room.get("title", ""))
    _apply_textures()
    _lay_fire()
    visible = true
    _signature = ""
    _relayout()
    # Drawn as it is: nobody walks in or out of a window just opened.
    _entrances = false
    for layer in [_people, _staff]:
        for child in layer.get_children():
            if child.has_meta("leaving"):
                child.free()
    refresh()
    _view_follow.start(_pan)
    if not is_stall():
        _follow(0.0, true)
    _entrances = true
    _lay_running_meals()
    _bustle_left = _bustle_rng.randf_range(BUSTLE_MIN, BUSTLE_MAX)
    _draw_goods()
    # A room draws no goods of its own, so nothing else would ask for the
    # goods sheet before its first sale (LLM-772).
    _texture(StallScenes.GOODS_SHEET)
    _refresh_left = REFRESH_SECONDS
    _wares_left = 0.0
    if _asks_wares():
        _request_wares()
        _wares_left = WARES_SECONDS
    set_process(true)
    # Another place's plaque does not follow the player into this one.
    if came_in:
        _hide_wear()
    _note_wear()
    if not was_open:
        opened.emit()


## What the window shows for `sid` (in_room: a room upstairs): its room, or
## else its stall scene; each painted for the building's wear (LLM-1263,
## LLM-1265). {} when it has neither.
func _scene_of(sid: String, in_room: String) -> Dictionary:
    var r := _room_of(sid, in_room)
    if r.is_empty() and in_room == "":
        r = StallScenes.scene_for(world, Catalog.assets, sid)
    return r


## The room of `sid` (in_room: one upstairs) with its floor plan, painted for
## the building's wear (LLM-1263); {} when it has no room.
func _room_of(sid: String, in_room: String) -> Dictionary:
    var plan := Catalog.room_plan(sid, in_room)
    var r := InteriorRooms.room_for(sid, plan)
    if r.is_empty():
        return r
    return InteriorRooms.in_condition(InteriorRooms.with_layout(r, plan), _condition_of(sid))


## The engine's condition of wear for the building `sid` (its `condition`
## meta): "" sound, "worn" or "badly_worn".
func _condition_of(sid: String) -> String:
    var node: Node = world.placed_objects.get(sid, null) if world != null else null
    return str(node.get_meta("condition", "")) if is_instance_valid(node) else ""


## A building crossed into another condition of wear, or was mended
## (event_client object_condition_changed): the room or stall open in it is
## redrawn in its new condition, its people left where they are. Nothing is
## redrawn when its art is the same (a reload in the same condition), since
## a redraw puts up its fires afresh.
func on_condition_changed(obj_id: String) -> void:
    # Any building, open or not: one mended while the player is elsewhere is
    # forgotten, so its next wear shows the plaque again.
    if not WEAR_LINES.has(_condition_of(obj_id)):
        _wear_shown.erase(obj_id)
    if not visible or obj_id != structure_id:
        return
    _note_wear()
    var r := _scene_of(structure_id, room_name)
    if r.is_empty() or _same_art(r, room):
        return
    room = r
    _apply_textures()


## What the wear plaque says for the place `place` in a condition of wear;
## "" for a sound place (or a condition with no words).
static func wear_line(condition: String, place: String) -> String:
    if not WEAR_LINES.has(condition):
        return ""
    return str(WEAR_LINES[condition]) % wear_subject(place)


## The short line for a narrow window, without the place's name.
static func wear_short_line(condition: String) -> String:
    return str(WEAR_SHORT_LINES.get(condition, ""))


## The place as the plaque's subject: "The Tavern", but a name that already
## says whose it is ("Ezekiel's Smithy") or has its own article stands alone.
static func wear_subject(place: String) -> String:
    var name := place.strip_edges()
    if name == "":
        return "This place"
    if name.contains("'s ") or name.begins_with("The "):
        return name
    return "The " + name


## The building's own name, as its ground floor's window is titled — the
## window's title upstairs is the room's ("Upstairs").
func _place_name() -> String:
    return str(_scene_of(structure_id, "").get("title", room.get("title", "")))


## Show the wear plaque if this place is worn and its plaque has not yet been
## shown for this level of wear. A place found sound again (mended) is
## forgotten, so wearing again shows the plaque again.
func _note_wear() -> void:
    var condition := _condition_of(structure_id)
    if not WEAR_LINES.has(condition):
        _wear_shown.erase(structure_id)
        _hide_wear()
        return
    # A sign up or waiting for another place or level is out of date: gone
    # first, so a stale one cannot fade in and block the room.
    if not _wear_now.is_empty() and _wear_now != {"sid": structure_id, "condition": condition}:
        _hide_wear()
    if str(_wear_shown.get(structure_id, "")) == condition:
        return
    if _wear_now == {"sid": structure_id, "condition": condition}:
        return
    _show_wear(condition)


func _build_wear_plaque() -> void:
    wear_veil = ColorRect.new()
    wear_veil.name = "WearVeil"
    wear_veil.color = WEAR_VEIL
    wear_veil.visible = false
    # Over the room, under the sign: while the sign shows, the room under the
    # dark takes no clicks (STOP from _wear_seen); a click on the dark itself
    # does nothing, only the sign puts it away.
    wear_veil.mouse_filter = Control.MOUSE_FILTER_IGNORE
    wear_veil.z_index = WEAR_Z - 1
    root.add_child(wear_veil)
    wear_plaque = PanelContainer.new()
    wear_plaque.name = "WearPlaque"
    wear_plaque.visible = false
    # A click or tap anywhere on the sign puts it away; it must not reach the
    # room under it. Clicks only once it starts to show (_wear_seen); before
    # that it is an invisible rectangle over the window.
    wear_plaque.mouse_filter = Control.MOUSE_FILTER_IGNORE
    wear_plaque.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
    wear_plaque.z_index = WEAR_Z
    wear_plaque.gui_input.connect(_on_wear_input)
    var row := HBoxContainer.new()
    row.alignment = BoxContainer.ALIGNMENT_CENTER
    row.mouse_filter = Control.MOUSE_FILTER_IGNORE
    wear_plaque.add_child(row)
    wear_label = _label(WEAR_FONT_SIZE, WEAR_INK)
    wear_label.add_theme_font_override("font", _wear_font())
    var paint := ShaderMaterial.new()
    paint.shader = WEAR_PAINT
    wear_label.material = paint
    wear_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
    wear_label.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
    wear_label.size_flags_vertical = Control.SIZE_SHRINK_CENTER
    wear_label.mouse_filter = Control.MOUSE_FILTER_IGNORE
    row.add_child(wear_label)
    _apply_wear_art()
    root.add_child(wear_plaque)


## The plaque's walnut and brass: the art 9-sliced across only, so its
## studded ends stay whole, or plain colours if the art did not load.
func _apply_wear_art() -> void:
    if wear_plaque == null:
        return
    var art := _plaque_texture()
    var style: StyleBox
    if art != null:
        var st := StyleBoxTexture.new()
        st.texture = art
        st.texture_margin_left = WEAR_PLAQUE_END * WEAR_PLAQUE_PX
        st.texture_margin_right = (WEAR_PLAQUE_END + 1) * WEAR_PLAQUE_PX
        style = st
    else:
        var flat := StyleBoxFlat.new()
        flat.bg_color = WEAR_WOOD
        flat.border_color = WEAR_WOOD_EDGE
        flat.set_border_width_all(2)
        flat.set_corner_radius_all(3)
        style = flat
    style.content_margin_left = WEAR_PAD_X
    style.content_margin_right = WEAR_PAD_X
    style.content_margin_top = WEAR_PAD_TOP
    style.content_margin_bottom = WEAR_PAD_BOTTOM
    wear_plaque.add_theme_stylebox_override("panel", style)
    wear_plaque.custom_minimum_size = Vector2(0, WEAR_PLAQUE_HEIGHT)


static var _plaque_art: Texture2D = null

## The plaque's art enlarged to WEAR_PLAQUE_PX per art px with no smoothing,
## once: a StyleBoxTexture draws its slices one texture px to one window
## unit, so the enlarging is done on the picture. null if it is missing.
static func _plaque_texture() -> Texture2D:
    if _plaque_art != null:
        return _plaque_art
    var tex: Texture2D = load(WEAR_PLAQUE_ART) as Texture2D if ResourceLoader.exists(WEAR_PLAQUE_ART) else null
    if tex == null:
        push_warning("Wear plaque art is missing: %s" % WEAR_PLAQUE_ART)
        return null
    var img := tex.get_image()
    img.resize(img.get_width() * WEAR_PLAQUE_PX, img.get_height() * WEAR_PLAQUE_PX, Image.INTERPOLATE_NEAREST)
    _plaque_art = ImageTexture.create_from_image(img)
    return _plaque_art


func _show_wear(condition: String) -> void:
    _hide_wear()
    _apply_wear_art()
    var sentence := wear_line(condition, _place_name())
    var at_full := func(line: String) -> float: return _wear_text_width(WEAR_FONT_SIZE, line)
    _wear_lines = [sentence, wear_split(sentence, at_full), wear_short_line(condition)]
    wear_label.text = _wear_lines[0]
    _wear_font_size = WEAR_FONT_SIZE
    wear_label.add_theme_font_size_override("font_size", _wear_font_size)
    wear_label.text_overrun_behavior = TextServer.OVERRUN_NO_TRIMMING
    wear_label.clip_text = false
    wear_label.custom_minimum_size.x = 0.0
    wear_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
    _wear_now = {"sid": structure_id, "condition": condition}
    wear_plaque.modulate.a = 0.0
    wear_plaque.visible = true
    wear_veil.modulate.a = 0.0
    wear_veil.visible = true
    wear_plaque.reset_size()
    _place_wear_plaque()
    _wear_tween = create_tween()
    _wear_tween.tween_interval(WEAR_DELAY)
    _wear_tween.tween_callback(_wear_seen.bind(structure_id, condition))
    _wear_tween.tween_property(wear_plaque, "modulate:a", 1.0, WEAR_FADE_IN)
    _wear_tween.parallel().tween_property(wear_veil, "modulate:a", 1.0, WEAR_FADE_IN)
    _wear_tween.tween_interval(WEAR_HOLD)
    _wear_tween.tween_property(wear_plaque, "modulate:a", 0.0, WEAR_FADE_OUT)
    _wear_tween.parallel().tween_property(wear_veil, "modulate:a", 0.0, WEAR_FADE_OUT)
    _wear_tween.tween_callback(_hide_wear)


## The plaque starts to fade in: from here it counts as shown for this place
## and level of wear (leaving during the delay leaves it to show next time),
## and it takes clicks.
func _wear_seen(sid: String, condition: String) -> void:
    _wear_shown[sid] = condition
    wear_plaque.mouse_filter = Control.MOUSE_FILTER_STOP
    wear_veil.mouse_filter = Control.MOUSE_FILTER_STOP


func _hide_wear() -> void:
    if _wear_tween != null and _wear_tween.is_valid():
        _wear_tween.kill()
    _wear_tween = null
    _wear_now = {}
    if wear_plaque != null:
        wear_plaque.visible = false
        wear_plaque.mouse_filter = Control.MOUSE_FILTER_IGNORE
        wear_veil.visible = false
        wear_veil.mouse_filter = Control.MOUSE_FILTER_IGNORE


func is_wear_showing() -> bool:
    return wear_plaque != null and wear_plaque.visible


## In the middle of the room picture, on whole screen pixels so the plaque's
## pixels stay crisp, at least WEAR_GAP from its sides. In a narrow room (on
## a large screen the room stops growing at MAX_PIXEL_SCALE while the words
## grow with the window) it takes the largest font from WEAR_FONT_SIZE down
## to WEAR_FONT_MIN at which its line fits, then the short line (no name: the
## title above names the place), and past that the short line is cut with an
## ellipsis. Worked out afresh each frame from the window as it is now, so a
## choice made while the window was still settling does not stick.
func _place_wear_plaque() -> void:
    if wear_plaque == null or not wear_plaque.visible or stage == null:
        return
    wear_veil.global_position = stage.global_position
    wear_veil.size = stage.size
    var left := stage.global_position.x + WEAR_GAP
    var right := stage.global_position.x + stage.size.x - WEAR_GAP
    var chrome := _wear_chrome()
    var widths: Array = []
    for line in _wear_lines:
        widths.append(_wear_text_width.bind(line))
    var fit := wear_fit(right - left, chrome, widths)
    var text: String = _wear_lines[fit["line"]] if not _wear_lines.is_empty() else ""
    var size: int = fit["font_size"]
    var words: float = fit["words"]
    var cut := _wear_text_width(size, text) > words
    if text != wear_label.text or size != _wear_font_size or words != wear_label.custom_minimum_size.x:
        wear_label.text = text
        _wear_font_size = size
        wear_label.add_theme_font_size_override("font_size", size)
        # Lines a plank apart, each on its own board.
        wear_label.add_theme_constant_override("line_spacing", WEAR_PLANK_PITCH - int(wear_label.get_theme_font("font").get_height(size)))
        wear_label.clip_text = cut
        wear_label.text_overrun_behavior = TextServer.OVERRUN_TRIM_ELLIPSIS if cut else TextServer.OVERRUN_NO_TRIMMING
        wear_label.custom_minimum_size.x = words
        wear_plaque.reset_size()
    # The width it will have, from its parts: its own size can lag a frame.
    var width := chrome + words
    var at := Vector2(wear_plaque_x(left, right, width),
        stage.global_position.y + (stage.size.y - WEAR_PLAQUE_HEIGHT) / 2.0)
    at = (at * _stretch).round() / _stretch
    if wear_plaque.global_position != at:
        wear_plaque.global_position = at
    # The paint's pixel grid is the wood's: blocks of WEAR_PLAQUE_PX window
    # units counted from the sign's top-left, in the label's own coordinates
    # plus where the label sits on the sign.
    var paint := wear_label.material as ShaderMaterial
    if paint != null:
        paint.set_shader_parameter("block", float(WEAR_PLAQUE_PX))
        paint.set_shader_parameter("origin", wear_label.global_position - wear_plaque.global_position)


## How the plaque fits in `room`: {line: which of the wordings (the sentence
## on one plank, the sentence across three, the short line), font_size,
## words: the width the words get}. `chrome` is the plaque's width less its
## words (its ends and padding); `widths[i].call(size)` the width of wording
## i at a font size. Each wording but the last is tried from WEAR_FONT_SIZE
## down to WEAR_FONT_FULL_MIN, the last down to WEAR_FONT_MIN; if none fits,
## the last at WEAR_FONT_MIN in what room there is, its words cut short.
static func wear_fit(room: float, chrome: float, widths: Array) -> Dictionary:
    for i in widths.size():
        var least := WEAR_FONT_FULL_MIN if i < widths.size() - 1 else WEAR_FONT_MIN
        for size in range(WEAR_FONT_SIZE, least - 1, -1):
            var words := float((widths[i] as Callable).call(size))
            if chrome + words <= room:
                return {"line": i, "font_size": size, "words": words}
    return {"line": maxi(0, widths.size() - 1), "font_size": WEAR_FONT_MIN, "words": maxf(1.0, room - chrome)}


## The plaque's width less its words: the sign's ends and their padding, the
## style's horizontal content margins (its only child is the words). Fixed,
## so the fit never depends on a layout pass.
func _wear_chrome() -> float:
    return WEAR_PAD_X * 2.0


## The sign's lettering face, a little emboldened; the default font if the
## file is missing.
static func _wear_font() -> Font:
    if not ResourceLoader.exists(WEAR_FONT_PATH):
        return ThemeDB.fallback_font
    var face := FontVariation.new()
    face.base_font = load(WEAR_FONT_PATH)
    face.variation_embolden = WEAR_EMBOLDEN
    return face


## The width of `text` in the plaque's font at `size`: its widest line.
func _wear_text_width(size: int, text: String) -> float:
    var font := wear_label.get_theme_font("font")
    var widest := 0.0
    for line in text.split("\n"):
        widest = maxf(widest, font.get_string_size(line, HORIZONTAL_ALIGNMENT_LEFT, -1, size).x)
    return widest


## `sentence` lettered across the three planks: split at spaces into three
## lines, one a plank, as even as the words allow (the widest line as narrow
## as it can be; `width.call(text)` measures a line). Fewer than three words
## stay on fewer lines.
static func wear_split(sentence: String, width: Callable) -> String:
    var words := sentence.split(" ", false)
    if words.size() < 3:
        return "\n".join(words)
    var best := ""
    var best_widest := INF
    for a in range(1, words.size() - 1):
        for b in range(a + 1, words.size()):
            var lines := [" ".join(words.slice(0, a)), " ".join(words.slice(a, b)), " ".join(words.slice(b))]
            var widest := 0.0
            for line in lines:
                widest = maxf(widest, float(width.call(line)))
            if widest < best_widest:
                best_widest = widest
                best = "\n".join(lines)
    return best


## The plaque's left edge: centred between left and right, but its right end
## never past right, even when it is wider than the room.
static func wear_plaque_x(left: float, right: float, width: float) -> float:
    return minf(maxf(left + (right - left - width) / 2.0, left), right - width)


func _on_wear_input(event: InputEvent) -> void:
    var pressed: bool = (event is InputEventMouseButton and event.pressed and event.button_index == MOUSE_BUTTON_LEFT) \
        or (event is InputEventScreenTouch and event.pressed)
    if pressed:
        _hide_wear()
        get_viewport().set_input_as_handled()


## Whether two scenes of the window draw the same sheets, of those a change
## of wear swaps.
func _same_art(a: Dictionary, b: Dictionary) -> bool:
    for key in ["sheet", "pieces_sheet", "daylight", "counter", "flap_sheet"]:
        if str(a.get(key, "")) != str(b.get(key, "")):
            return false
    return true


func is_stall() -> bool:
    return str(room.get("kind", "")) == "stall"


## Whether the window reads what the keepers here have: a stall its shelf, the cider
## mill its rack (LLM-1561).
func _asks_wares() -> bool:
    return is_stall() or room.has("tapped_keg") or room.get("anims", []).any(func(anim): return anim.has("kegs_each"))


## The player closes the window: hide it and say so (dismissed).
func dismiss() -> void:
    if not visible:
        return
    var sid := structure_id
    var stall := is_stall()
    close()
    dismissed.emit(sid, stall)


## Hide the window. Idempotent.
func close() -> void:
    if not visible:
        return
    visible = false
    _shutting = false
    _after_walk = {}
    _dance_ask = {}
    _floor_asked = Vector2i(-1, -1)
    _music_here = false
    dance_over.emit()
    _press = {}
    hide_tag()
    _hide_wear()
    set_process(false)
    _set_talk_top(0.0)
    closed.emit()


## The stall has shut while the player stands at its counter: close the window
## once its keeper is out of the door and it has shut behind them. The stall
## shuts a moment before the word that the keeper left arrives, so someone still
## behind the counter gets SHUT_WAIT to set off. Best effort: word that comes
## later than that finds the window closed. A keeper who only lay down in there
## never sets off.
func close_when_out() -> void:
    if not visible or not is_stall() or _staff.get_child_count() == 0:
        close()
        return
    _shutting = true
    _shut_wait = SHUT_WAIT


func is_shutting() -> bool:
    return visible and _shutting


func _shut(delta: float) -> void:
    _shut_wait -= delta
    if _shut_wait > 0.0:
        return
    refresh()
    for holder in _staff.get_children():
        if holder.has_meta("leaving"):
            return
    if _door_swing <= 0.0:
        close()


func is_open() -> bool:
    return visible


## The player's character lies down (true) or wakes (false): main.gd calls
## this with sleep_fade.gd's fade, and the window fades with the world. A
## closed window takes the change at once, so one opened while asleep comes up
## dark with no fade-in.
func set_asleep(lying_down: bool) -> void:
    asleep = lying_down
    if _sleep_tween != null and _sleep_tween.is_valid():
        _sleep_tween.kill()
    _sleep_tween = null
    var to := 1.0 if lying_down else 0.0
    if not visible:
        _sleep_tint.modulate.a = to
        return
    var seconds := SleepFade.FADE_IN_DURATION if lying_down else SleepFade.FADE_OUT_DURATION
    _sleep_tween = create_tween()
    _sleep_tween.tween_property(_sleep_tint, "modulate:a", to, seconds)


## The windows take the light outside (world.window_light). Dusk and dawn
## move it slowly; a storm coming or going changes it at once, so the panes
## ease to it over WINDOW_EASE seconds. delta 0 (a room put up) sets it.
func _light_windows(delta: float) -> void:
    if _daylight == null or world == null or not world.has_method("window_light"):
        return
    var want: float = world.window_light()
    _daylight.modulate.a = want if delta <= 0.0 else move_toward(_daylight.modulate.a, want, delta / WINDOW_EASE)


func _fit_sleep_tint() -> void:
    _sleep_tint.global_position = sheet.global_position
    _sleep_tint.size = sheet.size


func _process(delta: float) -> void:
    _refresh_left -= delta
    if _refresh_left <= 0.0:
        _refresh_left = REFRESH_SECONDS
        refresh()
    _update_tag(delta)
    # Every frame while it shows: the window's containers settle a frame or
    # two after it opens or changes size, and the plaque follows the room.
    _place_wear_plaque()
    _animate(delta)
    _tend_hearths(delta)
    _retry_sheet(delta)
    _light_windows(delta)
    if not is_stall():
        _follow(delta)
        _walk_then(delta)
        _ask_to_dance(delta)
        _shut_doors(delta)
        _carry_follow()
        _eat()
        _turn_fiddler(delta)
        _by_candle()
        _chores(delta)
        _dance()
        _attend(delta)
    if _asks_wares():
        _wares_left -= delta
        if _wares_left <= 0.0:
            _wares_left = WARES_SECONDS
            _request_wares()
    if is_stall():
        _bustle(delta)
        _hands_turn(delta)
        _swing_door(delta)
        _flare = maxf(0.0, _flare - delta / FLARE_SECONDS)
        _flicker_left -= delta
        if _flicker_left <= 0.0:
            _flicker_left = _fire_rng.randf_range(FLICKER_STEP_MIN, FLICKER_STEP_MAX)
            _flicker = _fire_rng.randf_range(FLICKER_MIN, FLICKER_MAX)
        _fire.modulate.a = maxf(_flare * FLARE_ALPHA, _flicker)
        _dance_flames(delta)
        _work_lies(delta)
        _show_work()
        _laid_lies(delta)
    _mend(delta)
    if _shutting:
        _shut(delta)


## A smithy's forge fire gets its glow: drawn in code, an art-pixel radial
## gradient over the fire's rect, added onto it, flickering low and flared by
## a pull. Its bellows start open.
func _lay_fire() -> void:
    _flare = 0.0
    _flicker = 0.0
    _flicker_left = 0.0
    _fire.modulate.a = 0.0
    _bellows_art.frame = 0
    var flames: Dictionary = room.get("flames", {})
    _flames.visible = not flames.is_empty()
    if _flames.visible:
        _flames.hframes = int(flames.get("frames", 1))
        _flames.vframes = 2
        _flames.position = Vector2(int(flames.get("x", 0)), int(flames.get("y", 0)))
        _flames.frame = _flame_rng.randi_range(0, _flames.hframes - 1)
    _flame_left = 0.0
    for child in _fx.get_children():
        child.free()
    var rect = room.get("fire", null)
    _fire.visible = rect is Rect2i
    if not _fire.visible:
        return
    var gradient := Gradient.new()
    gradient.set_color(0, FLARE_INNER)
    gradient.set_color(1, FLARE_OUTER)
    var glow := GradientTexture2D.new()
    glow.gradient = gradient
    glow.width = rect.size.x
    glow.height = rect.size.y
    glow.fill = GradientTexture2D.FILL_RADIAL
    # Brightest low in the coals, fading out to the rect's edge.
    glow.fill_from = Vector2(0.5, 0.65)
    glow.fill_to = Vector2(1.0, 0.65)
    _fire.texture = glow
    _fire.position = Vector2(rect.position)


## Read who is inside and redraw the people when that has changed.
func refresh() -> void:
    if world == null or room.is_empty():
        return
    _hang_blanket()
    if _tray != null and is_instance_valid(_tray):
        _tray.visible = _tray_lies()
    var cast := occupants()
    var sig := JSON.stringify(cast) + "|%d" % k
    if sig == _signature:
        return
    _signature = sig
    _draw_people(cast)
    _note_doorways()


## Who is drawn where: [{id, spot: {x, y, facing, pose}}] in drawing order
## plus the "more" count, from the world's containers. In a room each person
## stands where the engine put them — their `room_square` meta, on the room's
## floor plan (LLM-768); someone with no square (every square taken, or the
## plan not loaded yet) is counted, not drawn. Pure apart from the spot memory
## (`_spot_of`, read by the handoffs) and the seats drawn again when the plan
## lands late, so tests drive it directly.
func occupants() -> Dictionary:
    if is_stall():
        return _stall_occupants()
    # The plan may land after the window opened. Its chairs stand at its seat
    # stations (LLM-1385), so the seats are drawn again with them.
    if not room.has("door") and not Catalog.room_plan(structure_id, room_name).is_empty():
        room = InteriorRooms.with_layout(room, Catalog.room_plan(structure_id, room_name))
        for child in _people.get_children():
            if child.has_meta("seat"):
                child.free()
        _draw_seats()
    var keeper_id := ""
    var others: Array = []
    var pc_inside := false
    var ids: Array = world.placed_npcs.keys()
    ids.sort()
    for id in ids:
        var c: Node2D = world.placed_npcs[id]
        if not is_instance_valid(c):
            continue
        if not bool(c.get_meta("inside", false)) or str(c.get_meta("inside_structure_id", "")) != structure_id:
            continue
        # In another room of the building — upstairs, or downstairs when this
        # is a room upstairs (LLM-801).
        if str(c.get_meta("room", "")) != room_name:
            continue
        # Asleep: in a bed of this room (a home, LLM-782), else upstairs in a
        # bedroom or up in the loft — not in this room. Not a player's
        # character: the engine sends no dormancy frames for one, so their
        # mark is as old as their sprite — one made while they slept keeps
        # it after they wake, and they would vanish from their room (LLM-1395).
        if str(c.get_meta("dormant", "")) == "sleeping" and not _in_bed(c) \
                and str(c.get_meta("actor_kind", "")) != "pc":
            continue
        if id == pc_actor_id:
            pc_inside = true
        elif keeper_id == "" and str(c.get_meta("work_structure_id", "")) == structure_id:
            keeper_id = id
        else:
            others.append(id)
    # The keeper first, the player's character last, as they were drawn
    # before (the people's layer sorts by depth all the same).
    var order: Array = ([keeper_id] if keeper_id != "" else []) + others + ([pc_actor_id] if pc_inside else [])
    _spot_of = {}
    var placed: Array = []
    var more := 0
    for id in order:
        var c: Node2D = world.placed_npcs[id]
        var square := InteriorRooms.square_of(c.get_meta("room_square") if c.has_meta("room_square") else null)
        var spot := InteriorRooms.chore_spot(room, str(c.get_meta("room_chore")), square) if c.has_meta("room_chore") else {}
        if spot.is_empty():
            spot = InteriorRooms.spot_at(room, square)
        if spot.is_empty():
            more += 1
            continue
        if _walked_to(c, square):
            spot = InteriorRooms.facing_way(spot)
        _spot_of[id] = spot
        var e := _entry(id, spot)
        if id == keeper_id:
            e["keeper"] = true
        placed.append(e)
    return {"placed": placed, "more": more}


## A stall's people: behind the counter, whoever is inside the stall — its
## own keeper in the middle (else a hand tending it), and up to two more
## working beside them at the hands' spots (anyone past those is counted, not
## drawn); in front, whoever stands at its loiter pin, the player's character
## in the middle.
func _stall_occupants() -> Dictionary:
    var keeper_id := ""
    var inside: Array = []
    var customers: Array = []
    var pc_here := false
    var pin: Vector2i = room.get("pin", Vector2i.ZERO)
    var ids: Array = world.placed_npcs.keys()
    ids.sort()
    for id in ids:
        var c: Node2D = world.placed_npcs[id]
        if not is_instance_valid(c) or str(c.get_meta("dormant", "")) == "sleeping":
            continue
        if bool(c.get_meta("inside", false)):
            if str(c.get_meta("inside_structure_id", "")) != structure_id:
                continue
            if keeper_id == "" and str(c.get_meta("work_structure_id", "")) == structure_id:
                keeper_id = id
            else:
                inside.append(id)
        elif StallScenes.at_pin(StallScenes.standing_tile(c), pin):
            if id == pc_actor_id:
                pc_here = true
            else:
                customers.append(id)
    if keeper_id == "" and not inside.is_empty():
        keeper_id = inside.pop_front()
    var hand_spots: Array = room.get("hands", [])
    var hands := InteriorRooms.assign(hand_spots.size(), inside, _assigned_hands)
    _assigned_hands = hands["spots"]
    var spots: Array = room.get("spots", [])
    var stood := InteriorRooms.assign(spots.size(), customers, _assigned)
    _assigned = stood["spots"]
    var placed: Array = []
    if keeper_id != "":
        var e := _entry(keeper_id, room.get("keeper", {}))
        e["behind"] = true
        e["keeper"] = true
        placed.append(e)
    for id in inside:
        if _assigned_hands.has(id):
            var e := _entry(id, hand_spots[int(_assigned_hands[id])])
            e["behind"] = true
            e["hand"] = true
            placed.append(e)
    for id in customers:
        if _assigned.has(id):
            placed.append(_entry(id, spots[int(_assigned[id])]))
    if pc_here:
        placed.append(_entry(pc_actor_id, room.get("door", {})))
    return {"placed": placed, "more": int(stood["more"]) + int(hands["more"])}


## Whether someone is on `square` because they walked there across the room,
## not in through a door or down the stairs (LLM-1481).
func _walked_to(c: Node2D, square: Vector2i) -> bool:
    var path = c.get_meta("room_path") if c.has_meta("room_path") else null
    return path is Array and not path.is_empty() and InteriorRooms.square_of(path.back()) == square


## Whether the engine has this sleeper in one of the room's beds: their square
## is a bed (a spot posed "sleep").
func _in_bed(c: Node2D) -> bool:
    var square := InteriorRooms.square_of(c.get_meta("room_square") if c.has_meta("room_square") else null)
    return str(InteriorRooms.spot_at(room, square).get("pose", "")) == "sleep"


## One drawn person. `look` stamps the outfit and the rest state so a change
## to either redraws the room.
func _entry(id: String, spot: Dictionary) -> Dictionary:
    var c: Node2D = world.placed_npcs[id]
    # The fiddler faces the room and plays (LLM-1205).
    if id == world.music_by and structure_id == world.music_at:
        spot = spot.merged({"facing": "south", "pose": "fiddle"}, true)
    var look := "%d|%s|%s" % [hash(JSON.stringify(c.get_meta("sprite_data", {}))), str(c.get_meta("dormant", "")), str(spot.get("pose", ""))]
    return {"id": id, "spot": spot, "look": look, "walk": int(c.get_meta("room_walk", 0))}


func _turn_fiddler(delta: float) -> void:
    var holder := _holder(world.music_by) if world != null and world.music_at == structure_id else null
    if holder == null:
        return
    var spr := holder.get_child(0) as AnimatedSprite2D
    if spr == null or not String(spr.animation).ends_with("_fiddle"):
        return
    _fiddle_left -= delta
    if _fiddle_left > 0.0:
        return
    _fiddle_left = _bustle_rng.randf_range(FIDDLE_TURN.x, FIDDLE_TURN.y)
    _fiddle_facing = "east" if _fiddle_facing == "south" else "south"
    # Mid-stroke: both ways are drawn to the same bow strokes.
    var frame := spr.frame
    var progress := spr.frame_progress
    _pose(spr, "south", "fiddle")
    spr.set_frame_and_progress(frame, progress)


## The pieces with a `when`. While someone here plays, the fiddle is off its peg on
## the wall and the hat for coins is out (LLM-1205). While the Magistrate stands in
## the pulpit, not yet on his way in or any more on his way out, the court's papers
## lie there in the Bible's place (LLM-1326).
func _set_for_occasion() -> void:
    var music := "music" if world != null and world.music_by != "" and world.music_at == structure_id else "silence"
    var court := "no_court" if _magistrate() == null else "court"
    for child in _people.get_children():
        if child.has_meta("when"):
            child.visible = str(child.get_meta("when")) in [music, court]


## The Magistrate in his place, or null: not on his way in or any more on his way out.
func _magistrate() -> Node2D:
    for child in _people.get_children():
        if child.has_meta("court") and not child.has_meta("entering") and not child.has_meta("leaving"):
            return child
    return null


func _draw_people(cast: Dictionary) -> void:
    # A good in a keeper's hands rides on their node, which is about to be
    # freed: back on the goods layer; _carry_follow puts it on the new one.
    if _carrying():
        _carry_drop(_handoff_now["good"])
    # The forge work in the keeper's tongs rides on their node too (LLM-1248).
    if _held.get_parent() != _work_layer:
        _held.get_parent().remove_child(_held)
        _work_layer.add_child(_held)
    # A bubble outlives the redraw (someone came in mid-sentence): lift it off
    # the old person and put it back on the new one below.
    var bubbles := {}
    # Who was drawn where, so a leaver walks off from there, a newcomer cut
    # short carries on walking in, and a stall's keeper carries on from
    # wherever they had bustled to.
    var was := {}
    for child in _people.get_children() + _staff.get_children():
        # A room's furniture shares the people's layer and stays.
        if child.has_meta("piece"):
            continue
        # Someone walking out keeps walking, but their line is lifted too: if
        # they come back it goes on their new holder, else back on them.
        var id := str(child.get_meta("leaving")) if child.has_meta("leaving") else str(child.name)
        var bubble := child.get_node_or_null(BUBBLE_NODE)
        if bubble != null:
            child.remove_child(bubble)
            bubbles[id] = bubble
        if child.has_meta("leaving"):
            continue
        was[id] = {"position": child.position, "alpha": child.modulate.a,
            "entering": child.has_meta("entering"), "behind": child.get_parent() == _staff,
            "keeper": child.has_meta("keeper"), "court": child.has_meta("court"),
            "sprite_data": child.get_meta("sprite_data", {}), "hand": child.has_meta("hand"),
            "turn_left": child.get_meta("turn_left") if child.has_meta("turn_left") else null,
            "do": child.has_meta("do"), "chore": str(child.get_meta("chore", "")),
            "home": child.get_meta("home") if child.has_meta("home") else null,
            "chore_step": child.has_meta("chore_step"),
            "facing": child.get_meta("facing") if child.has_meta("facing") else null,
            "forge": _forge_state(child), "walk": int(child.get_meta("walk", 0)),
            "route_left": child.get_meta("route_left") if child.has_meta("route_left") else null}
        child.free()
    _hits.clear()
    var drawn := {}
    var resumed := {}
    for entry in cast["placed"]:
        var id := str(entry["id"])
        var spot: Dictionary = entry["spot"]
        var c: Node2D = world.placed_npcs.get(id, null)
        if c == null:
            continue
        var sprite_data: Dictionary = c.get_meta("sprite_data", {})
        var spr := _sprite(sprite_data)
        if spr == null:
            continue
        var behind := bool(entry.get("behind", false))
        var home := Vector2(int(spot.get("x", 0)), int(spot.get("y", 0)))
        # Back before their way out finished: the one walking out goes.
        _stop_leaving(id)
        var holder := Node2D.new()
        holder.name = id
        holder.position = home
        holder.set_meta("home", home)
        holder.set_meta("sprite_data", sprite_data)
        if spot.has("do"):
            holder.set_meta("do", true)
            holder.set_meta("chore", str(c.get_meta("room_chore", "")))
        if bool(entry.get("keeper", false)):
            holder.set_meta("keeper", true)
        if not is_stall() and InteriorRooms.is_court(room, spot):
            holder.set_meta("court", true)
        var hand := bool(entry.get("hand", false))
        if hand:
            holder.set_meta("hand", true)
        holder.add_child(spr)
        # A window just opened draws everyone at their spots: nothing carries
        # over from the last time it was open.
        var stays := _entrances and was.has(id) and bool(was[id]["behind"]) == behind
        # Behind a stall's counter, a hand who now keeps the stall (the keeper
        # left) or a keeper who is now a hand (the keeper came back) walks from
        # where they were to their new spot.
        var moves := stays and behind and bool(was[id]["hand"]) != hand and not bool(was[id]["entering"])
        # A hand caught away from their spot (at a smithy's bellows) walks back.
        var back := stays and hand and bool(was[id]["hand"]) and not bool(was[id]["entering"]) \
            and (was[id]["position"] as Vector2).distance_to(home) > 0.5
        # In a room, someone the engine walked to another square (a player's
        # tap) walks the path square by square; one redrawn mid-walk carries on.
        var walk := int(entry.get("walk", 0))
        holder.set_meta("walk", walk)
        var room_route: Array = []
        var keep_place := false
        if stays and not is_stall() and not bool(was[id]["entering"]):
            if walk != int(was[id]["walk"]) and c.has_meta("room_path"):
                room_route = InteriorRooms.route(room, c.get_meta("room_path"))
                if not room_route.is_empty():
                    room_route[-1] = home     # at work, not where the square's own spot is
            # One stepped along at the same work (LLM-1242), or stepping when
            # redrawn, keeps their place at it.
            elif spot.has("do") and str(was[id]["chore"]) == str(c.get_meta("room_chore", "")) \
                    and was[id]["home"] is Vector2 and (was[id]["home"] as Vector2) == home \
                    and str(_handoff_now.get("keeper", "")) != id \
                    and _within_reach(spot, (was[id]["position"] as Vector2) - home) \
                    and (bool(was[id]["chore_step"]) or not (was[id]["route_left"] is Array) or was[id]["route_left"].is_empty()):
                keep_place = true
            elif was[id]["route_left"] is Array and not was[id]["route_left"].is_empty() \
                    and (was[id]["route_left"].back() as Vector2).distance_to(home) <= STEP_OVER:
                room_route = was[id]["route_left"]
                room_route[-1] = home
            elif (spot.has("do") or bool(was[id]["do"])) and str(_handoff_now.get("keeper", "")) != id                     and (was[id]["position"] as Vector2).distance_to(home) > 0.5                     and (was[id]["position"] as Vector2).distance_to(home) <= STEP_OVER:
                room_route = [home]
        # A room's keeper on a handoff (out on the floor with a meal, LLM-769)
        # carries on from where they had got to.
        var errand := stays and not is_stall() and bool(entry.get("keeper", false)) and str(_handoff_now.get("keeper", "")) == id
        # The keeper carries on from where they bustled to, a newcomer from
        # partway in, a walker from where they had got to; anyone else (a hand
        # too) stands at their (maybe new) spot.
        if stays and ((behind and not hand) or bool(was[id]["entering"]) or moves or back or errand or keep_place or not room_route.is_empty()):
            holder.position = was[id]["position"]
            holder.modulate.a = was[id]["alpha"]
        # A stall's keeper stands behind the counter, which is drawn over them.
        (_staff if behind else _people).add_child(holder)
        var facing := str(spot.get("facing", "south"))
        # A hand still a hand keeps the way they were looking and their wait.
        if hand and stays and bool(was[id]["hand"]):
            if was[id]["facing"] != null:
                facing = str(was[id]["facing"])
                holder.set_meta("facing", facing)
            if was[id]["turn_left"] != null:
                holder.set_meta("turn_left", was[id]["turn_left"])
        _pose(spr, facing, str(spot.get("pose", "stand")))
        var asleep := str(spot.get("pose", "")) == "sleep"
        if asleep:
            if spr.animation == &"south_doze":
                spr.position.y += DOZE_DROP
            holder.set_meta("bed", str(spot.get("id", "")))
            _tuck_in(holder)
        # The keeper at the forge work keeps at it, from where they were.
        if stays and behind and not hand and not moves and was[id]["forge"] != null:
            _forge_resume(holder, was[id]["forge"])
            resumed[id] = true
        if str(c.get_meta("dormant", "")) == "resting":
            spr.modulate = RESTING_DIM
            holder.set_meta("resting", true)
        # Someone found in bed was never seen walking to it: they are just there.
        if _entrances and not stays and not asleep:
            _walk_in(holder, spot, true)
        elif stays and bool(was[id]["entering"]):
            if holder.has_meta("court") and was[id]["route_left"] is Array:
                holder.set_meta("court_left", was[id]["route_left"])
            _walk_in(holder, spot, false)
        elif not room_route.is_empty():
            _walk_along(holder, room_route, str(spot.get("facing", "south")), str(spot.get("pose", "stand")))
        elif moves:
            _walk(holder, home, WALK_SPEED, str(spot.get("facing", "south")))
        elif back:
            _walk(holder, home, WALK_SPEED, facing)
        _hits.append({"id": id, "holder": holder})
        drawn[id] = true
    # A keeper at the forge work who is not carrying on with it (gone, or
    # no longer the keeper) puts the work down as at that step.
    for id in was:
        if was[id]["forge"] != null and not resumed.has(id):
            _park_work(str(was[id]["forge"]["step"]))
    if _entrances:
        for id in was:
            if not drawn.has(id):
                _walk_out(id, was[id])
    _set_for_occasion()
    # They were drawn anew, each as their place has them: back to how they looked.
    if not is_stall():
        _attend(0.0)
    # Someone who left their table leaves their dish to be cleared.
    for dish in _dishes():
        if not drawn.has(str(dish.get_meta("buyer"))):
            _clear_dish(dish)
    # The keeper was rebuilt mid-handoff: their walk to it, or with the good
    # they carry, goes on.
    if not _handoff_now.is_empty() and not bool(_handoff_now["arrived"]):
        _handoff_walk()
    elif _carrying():
        _carry_walk()
    for id in bubbles:
        # A leaver takes their last line out with them.
        var holder := _holder(id)
        if holder == null:
            holder = _leaving(id)
        if holder != null:
            # The speaker may have moved to the other side of the room.
            var carried: Node2D = bubbles[id]
            if carried.opens_left != _opens_left_at(holder):
                carried.opens_left = _opens_left_at(holder)
                carried.queue_redraw()
            holder.add_child(carried)
        else:
            bubbles[id].free()
    var more := int(cast["more"])
    more_label.text = "and %d more" % more
    more_label.visible = more > 0


## A person's sprite at the room's scale: the village draws it at its own
## draw scale in world pixels, and the room draws it the same size in room
## pixels, two world pixels each (ROOM_PX_PER_WORLD_PX): a villager (drawn at 1)
## comes out at 0.5, twice the room's detail.
func _sprite(sprite_data: Dictionary) -> AnimatedSprite2D:
    var spr: AnimatedSprite2D = world._build_character_sprite(sprite_data)
    if spr == null:
        return null
    spr.scale *= ROOM_PX_PER_WORLD_PX
    spr.position *= ROOM_PX_PER_WORLD_PX
    return spr


func _sprite_of(holder: Node2D) -> AnimatedSprite2D:
    var cut := holder.get_node_or_null(DOOR_CUT)
    for child in holder.get_children() + (cut.get_child(0).get_children() if cut != null else []):
        if child is AnimatedSprite2D:
            return child
    return null


## Where someone at `at` comes in from and goes out to: a stall's nearer side
## (whoever is behind its counter goes by _by_door instead), a room's door — or, by
## the `stairs` up, the room's `keeper_door` when it has one.
func _doorway(at: Vector2, stairs := false) -> Vector2:
    if is_stall() or not room.has("door"):
        var size: Vector2i = room.get("size", Vector2i(128, 112))
        var middle := (float(room.get("counter_from", 0)) + size.x) / 2.0
        return at + Vector2(-WALK_OFF if at.x < middle else WALK_OFF, 0)
    var door := _spot_point(room["keeper_door"] if stairs and room.has("keeper_door") else room["door"])
    return door + Vector2(0, 8) if at.distance_to(door) < 4.0 else door


## A newcomer walks in from the doorway to their spot, through a door that is
## drawn, or fading in where there is none — from the doorway, or
## (`from_doorway` false) on from wherever a redraw caught them.
## The holder carries an "entering" meta until they are there.
func _walk_in(holder: Node2D, spot: Dictionary, from_doorway: bool) -> void:
    var home: Vector2 = holder.get_meta("home")
    if _by_door(holder):
        if from_doorway:
            holder.position = _beyond_door()
        holder.set_meta("entering", true)
        _cut_at_door(holder)
        var way: Array = [_door_sill()] if holder.position.x > _door_sill().x else []
        holder.set_meta("via", way + _route(holder, home).slice(0, -1))
        _walk(holder, home, WALK_SPEED, str(spot.get("facing", "south")), str(spot.get("pose", "stand")),
            func(): holder.remove_meta("entering"))
        return
    if holder.has_meta("court"):
        _court_in(holder, home, spot, from_doorway)
        return
    if from_doorway:
        # A keeper comes down the stairs only from elsewhere in the building:
        # in from the village, they use the front door, as anyone does (LLM-1245).
        # (_doorway_seen still holds who was in the building before this redraw.)
        var from_within := _doorway_seen.has(str(holder.name))
        var by := _way_by(str(_doorway_seen[str(holder.name)]["room"]) if from_within else InteriorRooms.OUTSIDE)
        if _swings(by):
            holder.position = _aside(by) if vacant_rooms.has(by) else _past_door(by)
            _swing_open(by)
        else:
            holder.position = _doorway(home, _is_stairs_up(by) or (holder.has_meta("keeper") and from_within))
            holder.modulate.a = 0.0
    holder.set_meta("entering", true)
    # Someone fading in goes by no drawn door, wherever they stand.
    var door := _doorway_at(holder.position) if holder.modulate.a >= 1.0 else ""
    if door != "":
        # Out of the doorway first, and on from there.
        var at := holder.position
        holder.set_meta(THROUGH, door)
        holder.position = _way_point(door)
        if holder.has_meta("keeper"):
            _by_the_way_out(holder, home)
        var out: Array = [_way_point(door)]
        if not _is_near_door(door) and at.x > _door_frame(door).end.x:
            out.push_front(_past_door(door))
        holder.set_meta("via", out + (holder.get_meta("via", []) as Array))
        holder.position = at
        _go_through(holder)
    elif holder.has_meta("keeper"):
        _by_the_way_out(holder, home)
    _walk(holder, home, WALK_SPEED, str(spot.get("facing", "south")), str(spot.get("pose", "stand")),
        _arrived.bind(holder), 1.0, 0.0, FADE_SECONDS * (1.0 - holder.modulate.a))


## A newcomer is where they were going, whole.
func _arrived(holder: Node2D) -> void:
    holder.remove_meta("entering")
    if holder.has_meta(THROUGH):
        holder.remove_meta(THROUGH)
        _uncut(holder)


## The Magistrate comes in (LLM-1326): by his own door, once it is open, up the stair and into the
## pulpit — or, redrawn on the way, on from where he had got to.
func _court_in(holder: Node2D, home: Vector2, spot: Dictionary, from_doorway: bool) -> void:
    var way: Array = (room["court"]["way"] as Array).duplicate()
    if from_doorway:
        holder.position = _past_door(COURT_DOOR)
        way.push_front(room["court"]["door"])
        _swing_open(COURT_DOOR)
    elif holder.has_meta("court_left"):
        way = (holder.get_meta("court_left") as Array).slice(0, -1)
        holder.remove_meta("court_left")
    holder.set_meta("entering", true)
    holder.set_meta(THROUGH, COURT_DOOR)
    _go_through(holder)
    holder.set_meta("via", way)
    _walk(holder, home, WALK_SPEED, str(spot.get("facing", "south")), str(spot.get("pose", "stand")), func():
        _arrived(holder)
        _set_for_occasion())


## He goes as he came: down the stair and out by his own door, which opens as he
## reaches it. `was` is how he was drawn: one who leaves on his way in turns round
## and goes back by the points he had passed.
func _court_out(ghost: Node2D, was: Dictionary) -> void:
    var way: Array = (room["court"]["way"] as Array).duplicate()
    if bool(was["entering"]) and was["route_left"] is Array:
        way = way.slice(0, maxi(0, way.size() - (was["route_left"] as Array).size() + 1))
    way.reverse()
    # Unless he is caught in his doorway still: straight back out.
    if not _in_doorway(COURT_DOOR, ghost.position):
        way.append(room["court"]["door"])
    _walk_through(ghost, COURT_DOOR, way)


## Someone leaving walks by `way` to the drawn door `door` (THROUGH), and through
## it. It is open when they reach it; on a walk too short for that it opens at
## once. The tween lives on the ghost, so it goes with them.
func _walk_through(ghost: Node2D, door: String, way: Array) -> void:
    ghost.modulate.a = 1.0
    ghost.set_meta(THROUGH, door)
    _go_through(ghost)
    ghost.set_meta("via", way)
    var opens := ghost.create_tween()
    opens.tween_callback(_swing_open.bind(door)) \
        .set_delay(maxf(0.0, _walk_seconds(ghost.position, way) - HALL_DOOR_SWING))
    ghost.set_meta("door_swing", opens)
    # Behind a door in the back wall _go_through sees them gone, once it is shut.
    if _is_near_door(door):
        _walk(ghost, _past_door(door), WALK_SPEED, "south", "stand", ghost.queue_free)
    else:
        _walk(ghost, _past_door(door), WALK_SPEED, "north")


## Which of this room's ways someone takes to or from `other`, a room of the
## building or OUTSIDE, by where the way leads: the way there, or else by the
## hall (from the common room to a room upstairs). "" when it is this room, or
## has no such way.
func _way_by(other: String) -> String:
    if is_stall() or other == room_name:
        return ""
    # The common room has no name of its own; a way to it says "common".
    var where := other if other != "" else "common"
    for to in [where, "hall"] if where != InteriorRooms.OUTSIDE else [where]:
        if InteriorRooms.way_square(room, to) != Vector2i(-1, -1):
            return to
    return ""


## Where feet stand before the way that leads to `to`.
func _way_point(to: String) -> Vector2:
    for spot in [room.get("door", {})] + room.get("spots", []):
        if str(spot.get("leads", "")) == to:
            return _spot_point(spot)
    return _spot_point(room.get("door", {}))


## Whether the way that leads to `by` is the stairs up from the common room (its
## `keeper_door`), not the room's own way out.
func _is_stairs_up(by: String) -> bool:
    return by != "" and room.has("keeper_door") and str(room.get("door", {}).get("leads", "")) != by


## Where someone going through the drawn door `door` is gone: out of sight, below
## the near door, or in the doorway of one in the back wall, where it shuts over them.
func _past_door(door: String) -> Vector2:
    if _is_near_door(door):
        return Vector2(_way_point(door).x, room["size"].y + NEAR_DOOR_PAST)
    var frame := _door_frame(door)
    return Vector2(frame.get_center().x, frame.end.y - DOORWAY_IN)


## Out of sight in a vacant room, behind the wall at the right of its doorway.
func _aside(door: String) -> Vector2:
    return Vector2(_door_frame(door).end.x + DOORWAY_ASIDE, _past_door(door).y)


## The doorway of a door in the back wall, as it is with the door open.
func _door_frame(door: String) -> Rect2:
    if door == COURT_DOOR:
        return room["court_art"]["opening"]
    if _is_blanket(door):
        return room["blanket"]["opening"]
    for spot in room.get("spots", []):
        if str(spot.get("leads", "")) == door and spot.get("tap", null) is Rect2:
            return Rect2((spot["tap"] as Rect2).position + HALL_DOORWAY.position, HALL_DOORWAY.size)
    return Rect2()


## Whether feet at `at` are in the doorway of `door`: past the near door's
## square, or over the sill of one in the back wall (or, upstairs, behind the wall
## beside it: _aside).
func _in_doorway(door: String, at: Vector2) -> bool:
    if _is_near_door(door):
        return at.y > _way_point(door).y + 0.5
    var frame := _door_frame(door)
    var beside := 0.0 if door == COURT_DOOR or _is_blanket(door) else DOORWAY_ASIDE
    return at.y < frame.end.y and at.x >= frame.position.x and at.x <= frame.end.x + beside


## The door whose doorway feet at `at` are in, "" for none. (Not the
## Magistrate's: only he goes by it, _court_in.)
func _doorway_at(at: Vector2) -> String:
    for spot in [room.get("door", {})] + room.get("spots", []):
        var to := str(spot.get("leads", ""))
        if _swings(to) and _in_doorway(to, at):
            return to
    return ""


## Each frame for someone going through a door (LLM-1534): in the doorway they
## are cut off at its edge and the door is held open; clear of it, drawn whole.
## One who has stopped in it on the way out is gone when it has shut. `delta` is
## what this frame then takes off the door's hold: however long the frame, a door
## does not shut on someone going through.
func _go_through(holder: Node2D, delta := 0.0) -> void:
    var door := str(holder.get_meta(THROUGH))
    if not _in_doorway(door, holder.position):
        _uncut(holder)
        return
    _cut_at_door(holder)
    _cut_here(holder)
    var stopped := _stopped_leaving(holder)
    var held := DOORWAY_HOLD + delta
    if _is_near_door(door):
        _near_hold = maxf(_near_hold, held)
    elif door == COURT_DOOR:
        _court_hold = minf(_court_hold, DOORWAY_HOLD) if stopped else maxf(_court_hold, held)
        if stopped and _court_swing <= 0.0:
            holder.queue_free()
    elif _door_open_left.has(door):
        var left := float(_door_open_left[door])
        _door_open_left[door] = minf(left, DOORWAY_HOLD) if stopped else maxf(left, held)
    elif stopped and vacant_rooms.has(door):
        _walk(holder, _aside(door), WALK_SPEED, "east", "stand", holder.queue_free)
    elif stopped:
        holder.queue_free()


## Whether someone on the way out has come to the end of their walk.
func _stopped_leaving(holder: Node2D) -> bool:
    return holder.has_meta("leaving") and not holder.has_meta("walking")


## Walk a drawn person through `points` (room art px; the last is where they
## stop) — a path the engine walked them in a room (LLM-768) — taking `facing`
## and `pose` at the end.
func _walk_along(holder: Node2D, points: Array, facing: String, pose: String) -> void:
    holder.set_meta("via", points.slice(0, points.size() - 1))
    _walk(holder, points.back(), WALK_SPEED, facing, pose)


## The one walking out as `id`, or null.
func _leaving(id: String) -> Node2D:
    for layer in [_people, _staff]:
        for child in layer.get_children():
            if str(child.get_meta("leaving", "")) == id:
                return child
    return null


## Drop whoever is walking out as `id` (they came back, or leave again).
func _stop_leaving(id: String) -> void:
    var ghost := _leaving(id)
    while ghost != null:
        ghost.free()
        ghost = _leaving(id)


## Someone no longer here turns and walks from where they were drawn out
## through the doorway, then is gone: on through a door that is drawn, or
## fading as they go where there is none. Not clickable.
func _walk_out(id: String, was: Dictionary) -> void:
    _stop_leaving(id)
    var spr := _sprite(was["sprite_data"])
    if spr == null:
        return
    var ghost := Node2D.new()
    ghost.name = LEAVING_PREFIX + id
    ghost.set_meta("leaving", id)
    ghost.modulate.a = was["alpha"]
    ghost.position = was["position"]
    ghost.add_child(spr)
    (_staff if bool(was["behind"]) else _people).add_child(ghost)
    if _by_door(ghost):
        ghost.modulate.a = 1.0
        _cut_at_door(ghost)
        # Already at the door (caught on the way in): straight on out.
        if ghost.position.x < _door_sill().x:
            ghost.set_meta("via", _route(ghost, _door_sill()))
        _walk(ghost, _beyond_door(), WALK_SPEED, "east", "stand", ghost.queue_free)
        return
    if bool(was["court"]):
        _court_out(ghost, was)
        return
    # A keeper goes up the stairs only to elsewhere in the building: out to the
    # village, they use the front door, as anyone does (LLM-1245).
    var within := _in_building(id)
    var by := _way_by(str(world.placed_npcs[id].get_meta("room", "")) if within else InteriorRooms.OUTSIDE)
    if _swings(by):
        var way: Array = []
        if not _in_doorway(by, ghost.position):
            if bool(was["keeper"]):
                _by_the_way_out(ghost, _way_point(by))
            way = (ghost.get_meta("via", []) as Array) + [_way_point(by)]
        _walk_through(ghost, by, way)
        return
    var to := _doorway(ghost.position, _is_stairs_up(by) or (bool(was["keeper"]) and within))
    if bool(was["keeper"]):
        _by_the_way_out(ghost, to)
    var seconds := _walk_seconds(ghost.position, (ghost.get_meta("via", []) as Array) + [to])
    _walk(ghost, to, WALK_SPEED, "south", "stand", ghost.queue_free,
        0.0, maxf(0.0, seconds - FADE_SECONDS), minf(FADE_SECONDS, seconds))


## Whether `id` is still in this building after leaving this room: upstairs, or
## in a room with no plan (a keeper in their quarters) (LLM-1245).
func _in_building(id: String) -> bool:
    if world == null:
        return false
    var c: Variant = world.placed_npcs.get(id, null)
    return is_instance_valid(c) and bool(c.get_meta("inside", false)) \
        and str(c.get_meta("inside_structure_id", "")) == structure_id


## Whether someone comes and goes by the door in a stall's side: the keeper and
## the hands, behind the counter.
func _by_door(holder: Node2D) -> bool:
    return is_stall() and holder.get_parent() == _staff


## Where they step over its sill, and where they are out of sight beyond it.
func _door_sill() -> Vector2:
    var sill: Vector2i = StallScenes.DOORWAY["sill"]
    return Vector2(room["size"].x - sill.x, sill.y)


func _beyond_door() -> Vector2:
    return Vector2(room["size"].x + DOOR_PAST, _door_sill().y)


## Draw someone only as far as the edge of the door they go by (_door_edge):
## past it they are outside, behind the booth's side or the room's wall. Their
## sprite goes into a clipping node of their own, so a speech bubble over them
## stays whole.
func _cut_at_door(holder: Node2D) -> void:
    var spr := _sprite_of(holder)
    if spr == null or holder.has_node(DOOR_CUT):
        return
    var cut := Control.new()
    cut.name = DOOR_CUT
    cut.clip_contents = true
    cut.mouse_filter = Control.MOUSE_FILTER_IGNORE
    cut.position = -DOOR_CUT_ROOM
    var feet := Node2D.new()
    feet.position = DOOR_CUT_ROOM
    cut.add_child(feet)
    holder.remove_child(spr)
    feet.add_child(spr)
    holder.add_child(cut)
    holder.move_child(cut, 0)
    _cut_here(holder)


func _cut_here(holder: Node2D) -> void:
    var shown := _door_edge(holder)
    var cut: Control = holder.get_node(DOOR_CUT)
    cut.position = shown.position
    cut.size = shown.size
    (cut.get_child(0) as Node2D).position = -shown.position


## What shows of someone cut off at a door, round their feet: at a stall as far
## right as the door's front jamb; in a room as far down as its bottom edge, or,
## at a door in the back wall, what the door leaves of its doorway.
func _door_edge(holder: Node2D) -> Rect2:
    var shown := Rect2(holder.position - DOOR_CUT_ROOM, DOOR_CUT_ROOM * 2.0)
    var door := str(holder.get_meta(THROUGH, ""))
    if door == "":
        var jamb := float(room["size"].x - int(StallScenes.DOORWAY["jamb"]))
        shown.size.x = clampf(jamb - shown.position.x, 0.0, shown.size.x)
    elif _is_near_door(door):
        shown.size.y = clampf(float(room["size"].y) - shown.position.y, 0.0, shown.size.y)
    else:
        var frame := _door_frame(door)
        # How far right the door covers its doorway.
        var leaf := frame.position.x
        if door == COURT_DOOR:
            leaf = float(room["court_art"]["leaf"][_court_door.frame if is_instance_valid(_court_door) else 0])
        elif not _door_open_left.has(door) and not vacant_rooms.has(door):
            leaf = frame.end.x
        shown = shown.intersection(Rect2(leaf, frame.position.y, frame.end.x - leaf, frame.size.y))
    shown.position -= holder.position
    return shown


func _uncut(holder: Node2D) -> void:
    var cut := holder.get_node_or_null(DOOR_CUT)
    if cut == null:
        return
    var spr := _sprite_of(holder)
    spr.get_parent().remove_child(spr)
    holder.add_child(spr)
    holder.move_child(spr, 0)
    holder.remove_child(cut)
    cut.queue_free()


## Keep everyone at the side door cut at its jamb, and swing it open while
## someone is at it. A newcomer clear of it is drawn whole again.
func _swing_door(delta: float) -> void:
    var wanted := false
    for holder in _staff.get_children():
        if not holder.has_node(DOOR_CUT):
            continue
        if holder.position.x > _door_sill().x - DOOR_REACH:
            wanted = true
        elif not holder.has_meta("leaving"):
            _uncut(holder)
            continue
        _cut_here(holder)
    _door_swing = move_toward(_door_swing, 1.0 if wanted else 0.0, delta / DOOR_SWING)
    _side_door.visible = _door_swing > 0.0
    _side_door.frame = clampi(int(_door_swing * _side_door.hframes), 0, _side_door.hframes - 1)


## Walk a drawn person to `to` at `speed` art px a second, walking the way
## they go; at the end they take `facing` (and `pose`) and `done` runs. With
## `fade_to` >= 0 they also fade to that alpha over `fade_seconds`, starting
## `fade_delay` into the walk — one tween, so the walk and the fade end
## together; on a walk of several legs the fade has a tween of its own. At the
## bar's flap they stand while it lifts (_flap_wait). The holder carries a "walking" meta (the tween) while under way.
## Behind the counter the walk may go round its end first (_route).
func _walk(holder: Node2D, to: Vector2, speed: float, facing: String, pose := "stand", done := Callable(),
        fade_to := -1.0, fade_delay := 0.0, fade_seconds := 0.0) -> void:
    var spr := _sprite_of(holder)
    var tween := holder.create_tween()
    holder.set_meta("walking", tween)
    var at := holder.position
    var first := true
    var points: Array = _route(holder, to) if fade_to < 0.0 or holder.has_meta("via") else [to]
    # A fade beside a walk of several legs cannot run alongside the last one.
    var fades_apart := fade_to >= 0.0 and points.size() > 1
    # The points still ahead, so a redraw mid-walk carries on from there.
    holder.set_meta("route_left", points.duplicate())
    for point in points:
        var dist := at.distance_to(point)
        var wait := _flap_wait(point, first) + (_door_wait(holder) if first else 0.0)
        if wait > 0.0:
            var ahead := str(world.facing_from_vec(point - at))
            if spr != null:
                if first:
                    _pose(spr, ahead, "stand")
                else:
                    tween.tween_callback(_pose.bind(spr, ahead, "stand"))
            tween.tween_interval(wait)
        if spr != null and dist > 0.5 and spr.sprite_frames != null:
            var anim := str(world.facing_from_vec(point - at)) + "_walk"
            if spr.sprite_frames.has_animation(anim):
                # The first leg turns them at once; a later one as it starts.
                if first and wait <= 0.0:
                    spr.play(anim)
                else:
                    tween.tween_callback(spr.play.bind(anim))
        tween.tween_property(holder, "position", point, maxf(dist / speed, 0.01))
        # (Not on a walk whose fade runs alongside its last leg.)
        if fade_to < 0.0 or fades_apart:
            tween.tween_callback(func(): (holder.get_meta("route_left", []) as Array).pop_front())
        at = point
        first = false
    if fades_apart:
        var fades := holder.create_tween()
        fades.tween_property(holder, "modulate:a", fade_to, maxf(fade_seconds, 0.01)).set_delay(fade_delay)
        holder.set_meta("fade", fades)
    elif fade_to >= 0.0:
        tween.parallel().tween_property(holder, "modulate:a", fade_to, maxf(fade_seconds, 0.01)).set_delay(fade_delay)
    tween.tween_callback(func():
        holder.remove_meta("walking")
        holder.remove_meta("route_left")
        if spr != null:
            _pose(spr, facing, pose)
        if done.is_valid():
            done.call())


## The way a drawn person walks to `to`: through the points a room walk laid
## (_walk_along), straight there, or for someone behind
## a counter that has a work area left of it (a smithy) and a walk from one
## side of the counter's end to the other, round the end first — never
## through the counter. A room's keeper on an errand of their own (a handoff,
## LLM-769) goes square by square over the plan, out from behind their counter
## by its way out.
func _route(holder: Node2D, to: Vector2) -> Array:
    if holder.has_meta("via"):
        var via: Array = holder.get_meta("via")
        holder.remove_meta("via")
        return via + [to]
    if not is_stall() and holder.has_meta("keeper"):
        return _keeper_points(holder.position, to) + [to]
    var end := float(room.get("counter_from", 0))
    if holder.get_parent() != _staff or end <= 0.0 or (holder.position.x < end) == (to.x < end):
        return [to]
    var row := float(room.get("keeper", {}).get("y", to.y))
    return [Vector2(end - GATE_IN, row), to]


## The points a room's keeper passes from `from` on the way to `to`, square by
## square over the plan; none when there is no such way.
func _keeper_points(from: Vector2, to: Vector2) -> Array:
    var path := InteriorRooms.keeper_path(room, InteriorRooms.square_under(from), InteriorRooms.square_under(to))
    var points: Array = []
    for i in range(1, path.size() - 1):
        points.append(InteriorRooms.middle(room, path[i]))
    return points


## A room's keeper comes in and goes out by their way out from behind the
## counter, not straight through it: their next walk, to `to`, goes square by
## square, at the Tavern by the bar's flap (LLM-1480), at the Inn round the end
## of the desk. No walk ends on the square of their stairs, so the way up them is
## the way to the square in front of them, and on from there. The Inn's stairs
## come down at the other end of the desk: between them and the keeper's place
## they walk straight along behind it, and from the floor they go up them that
## way when it is the shorter.
func _by_the_way_out(holder: Node2D, to: Vector2) -> void:
    var door: Vector2i = room.get("keeper_door", {}).get("square", Vector2i(-1, -1))
    var from := holder.position
    var way: Array = []
    if not room.has("flap"):
        var on := InteriorRooms.square_under(from)
        if on == door or InteriorRooms.behind_counter(room, on):
            var until := InteriorRooms.square_under(to)
            if until == door or InteriorRooms.behind_counter(room, until):
                return
            # Caught between the stairs and their place: on to it, then out.
            if not InteriorRooms.keeper_walkable(room, on):
                from = _spot_point(room["keeper"])
                way.append(from)
    var foot := to
    if door == InteriorRooms.square_under(to):
        foot = InteriorRooms.middle(room, door + Vector2i.DOWN)
    way += _keeper_points(from, foot)
    if foot != to and InteriorRooms.square_under(from) != InteriorRooms.square_under(foot):
        way.append(foot)
    if foot != to and not room.has("flap"):
        var home := _spot_point(room["keeper"])
        var behind := _keeper_points(from, home) + [home]
        if not InteriorRooms.keeper_path(room, InteriorRooms.square_under(from), room["keeper"]["square"]).is_empty() \
                and _walk_seconds(from, behind + [to]) < _walk_seconds(from, way + [to]):
            way = behind
    holder.set_meta("via", way)


## Where the keeper's feet are in the way through the bar's flap, or
## Vector2.INF in a room with none.
func _flap_point() -> Vector2:
    return InteriorRooms.middle(room, room["flap_square"]) if room.has("flap") else Vector2.INF


## The seconds someone stands at the bar's flap before the leg to `point`: until
## it is up, if the leg goes through it. `now` is a leg that starts at once, by
## a flap that may be up already.
func _flap_wait(point: Vector2, now: bool) -> float:
    if not room.has("flap") or point != _flap_point():
        return 0.0
    return FLAP_SWING * (1.0 - (_flap_swing if now else 0.0))


## The seconds the Magistrate stands in his doorway before he comes in: until his
## door is open.
func _door_wait(holder: Node2D) -> float:
    if str(holder.get_meta(THROUGH, "")) != COURT_DOOR or not holder.has_meta("entering") \
            or not _in_doorway(COURT_DOOR, holder.position):
        return 0.0
    return HALL_DOOR_SWING * (1.0 - _court_swing)


## How long a walk from `from` through `points` takes, the stand at the bar's
## flap included.
func _walk_seconds(from: Vector2, points: Array) -> float:
    var seconds := 0.0
    var at := from
    for i in points.size():
        seconds += _flap_wait(points[i], i == 0) + at.distance_to(points[i]) / WALK_SPEED
        at = points[i]
    return seconds


## The one tending a stall bustles behind the counter: now and then a walk to
## another point along it (or back to their spot), then a look at the goods
## behind them or at the customers. At a smithy with a batch in the works,
## now and then the keeper goes to the forge work instead (LLM-1248).
func _bustle(delta: float) -> void:
    var holder := _tending()
    if holder == null or not _handoff_now.is_empty():
        return
    # Mending: no bustle; from the forge work back to the counter to work at it.
    if _mending(holder):
        if holder.has_meta("forge"):
            _back_to_counter(holder)
        return
    # At the forge work: a customer at the counter calls them back.
    if holder.has_meta("forge"):
        if _customers_waiting():
            _back_to_counter(holder)
        else:
            _forge_tick(holder, delta)
        return
    if holder.has_meta("walking"):
        return
    # A finished piece in the fire or on the anvil: they go for it now.
    if bool(_work["done"]) and _can_forge(holder) and not _customers_waiting():
        _take_up_work(holder)
        return
    _bustle_left -= delta
    if _bustle_left > 0.0:
        return
    _bustle_left = _bustle_rng.randf_range(BUSTLE_MIN, BUSTLE_MAX)
    if _can_forge(holder) and not _customers_waiting() and _bustle_rng.randf() < FORGE_CHANCE:
        _take_up_work(holder)
        return
    var home: Vector2 = holder.get_meta("home")
    var to := home
    if holder.position.distance_to(home) < 2.0 or _bustle_rng.randf() < 0.5:
        # Along the counter, but never into a hand working beside them.
        var lo := home.x - BUSTLE_REACH
        var hi := home.x + BUSTLE_REACH
        for hand in _hands():
            var x: float = (hand.get_meta("home") as Vector2).x
            if x < home.x:
                lo = maxf(lo, x + HAND_CLEAR)
            else:
                hi = minf(hi, x - HAND_CLEAR)
        to = Vector2(roundf(_bustle_rng.randf_range(lo, maxf(lo, hi))), home.y)
    var facing := "south" if to == home else ("north" if _bustle_rng.randf() < 0.5 else "south")
    _walk(holder, to, BUSTLE_SPEED, facing)


## The one tending: a room's keeper (behind its desk, or not), or in a stall
## the keeper behind the counter (never a hand beside them); null when there
## is none. _draw_people marks them.
func _tending() -> Node2D:
    for child in _staff.get_children() + ([] if is_stall() else _people.get_children()):
        if child.has_meta("keeper") and not child.has_meta("leaving"):
            return child
    return null


## The one who makes a handoff: _tending(), except a room's keeper whom the
## engine has walked away from their place (to stoke the fire, LLM-768) —
## that walk is theirs, so a sale meanwhile goes as with nobody behind the
## bar. One away at a chore (LLM-1208) leaves it to serve.
func _serving_keeper() -> Node2D:
    var keeper := _tending()
    if keeper == null or is_stall() or world == null:
        return keeper
    var c: Node2D = world.placed_npcs.get(str(keeper.name), null)
    if c != null and c.has_meta("room_square") and not c.has_meta("room_chore") \
            and InteriorRooms.square_of(c.get_meta("room_square")) != room.get("keeper", {}).get("square", Vector2i(-1, -1)):
        return null
    return keeper


## The hands working beside a stall's keeper.
func _hands() -> Array:
    var out: Array = []
    for child in _staff.get_children():
        if child.has_meta("hand") and not child.has_meta("leaving"):
            out.append(child)
    return out


## Each hand now and then turns to the goods behind them or to the customers.
## Each keeps their own wait (meta "turn_left"); one walking in waits. At a
## smithy a hand now and then works the bellows instead (one at a
## time, meta "bellows" from setting off until back at their spot); one left
## away from their spot (speech stopped their pull) walks back at their turn.
func _hands_turn(delta: float) -> void:
    var bellows: Dictionary = room.get("bellows", {})
    for hand in _hands():
        if hand.has_meta("walking"):
            continue
        # Mending: no turns; from the bellows back to their spot to work there.
        if _mending(hand):
            if hand.has_meta("pulling") or hand.has_meta("bellows"):
                _stop_pull(hand)
                _walk(hand, hand.get_meta("home"), WALK_SPEED, "south")
            continue
        if hand.has_meta("pulling"):
            _pull(hand, delta)
            continue
        if not hand.has_meta("turn_left"):
            hand.set_meta("turn_left", _bustle_rng.randf_range(BUSTLE_MIN, BUSTLE_MAX))
        var left := float(hand.get_meta("turn_left")) - delta
        if left <= 0.0:
            left = _bustle_rng.randf_range(BUSTLE_MIN, BUSTLE_MAX)
            var home: Vector2 = hand.get_meta("home")
            if hand.position.distance_to(home) <= 0.5 and _can_work(hand, bellows, "haul") \
                    and not _bellows_taken() and _bustle_rng.randf() < BELLOWS_CHANCE:
                _to_bellows(hand)
                hand.set_meta("turn_left", left)
                continue
            var facing := "north" if _bustle_rng.randf() < 0.5 else "south"
            hand.set_meta("facing", facing)
            hand.remove_meta("bellows")
            if hand.position.distance_to(home) > 0.5:
                _walk(hand, home, WALK_SPEED, facing)
            else:
                var spr := _sprite_of(hand)
                if spr != null:
                    _pose(spr, facing, "stand")
        hand.set_meta("turn_left", left)


## Whether `who` can do `work` ("haul", "smith") at a work spot of the scene:
## it has one, and their sprite has the animation for its facing.
func _can_work(who: Node2D, spot: Dictionary, work: String) -> bool:
    if spot.is_empty():
        return false
    var spr := _sprite_of(who)
    return spr != null and spr.sprite_frames != null \
        and spr.sprite_frames.has_animation(str(spot.get("facing", "south")) + "_" + work)


## Whether anyone but the player's own character stands at the counter: the
## keeper goes to the anvil only between customers.
func _customers_waiting() -> bool:
    for child in _people.get_children():
        if not child.has_meta("leaving") and str(child.name) != pc_actor_id:
            return true
    return false


## A hand sets off for the bellows (meta "bellows" until back at their spot).
func _to_bellows(hand: Node2D) -> void:
    var bellows: Dictionary = room.get("bellows", {})
    hand.set_meta("bellows", true)
    _walk(hand, _spot_point(bellows), WALK_SPEED, str(bellows.get("facing", "north")), "stand",
        func(): _start_pull(hand))


## The work goes into the fire (LLM-1248): a hand standing free at their spot
## comes to the bellows, unless one is there already.
func _call_bellows() -> void:
    var bellows: Dictionary = room.get("bellows", {})
    if _bellows_taken():
        return
    for hand in _hands():
        if not hand.has_meta("walking") and not hand.has_meta("pulling") and not _mending(hand) \
                and hand.position.distance_to(hand.get_meta("home")) <= 0.5 and _can_work(hand, bellows, "haul"):
            _to_bellows(hand)
            return


## Whether a hand is at the bellows or on the way.
func _bellows_taken() -> bool:
    for hand in _hands():
        if hand.has_meta("bellows"):
            return true
    return false


## At the bellows: pull for a few seconds (meta "pulling", seconds left).
func _start_pull(hand: Node2D) -> void:
    var spr := _sprite_of(hand)
    if spr == null:
        return
    hand.set_meta("pulling", _bustle_rng.randf_range(PULL_MIN, PULL_MAX))
    hand.set_meta("pull_frame", -1)
    # They haul on the rope overhead.
    spr.play(str(room.get("bellows", {}).get("facing", "north")) + "_haul")


## Pulling: each pull down (the animation's second frame) presses the bellows
## and flares the fire; time up, back to their spot.
func _pull(hand: Node2D, delta: float) -> void:
    var spr := _sprite_of(hand)
    if spr != null and str(spr.animation).ends_with("_haul"):
        _bellows_art.frame = 1 if spr.frame == 1 else 0
        if spr.frame == 1 and int(hand.get_meta("pull_frame", -1)) != 1:
            _flare = 1.0
        hand.set_meta("pull_frame", spr.frame)
    var left := float(hand.get_meta("pulling")) - delta
    if left > 0.0:
        hand.set_meta("pulling", left)
        return
    _stop_pull(hand)
    hand.set_meta("facing", "south")
    _walk(hand, hand.get_meta("home"), WALK_SPEED, "south")


## Leave the bellows (or the way there) where they stand.
func _stop_pull(hand: Node2D) -> void:
    if hand.has_meta("walking"):
        (hand.get_meta("walking") as Tween).kill()
        hand.remove_meta("walking")
    for key in ["pulling", "pull_frame", "bellows"]:
        hand.remove_meta(key)
    _bellows_art.frame = 0


## Whether the keeper can do the forge work (LLM-1248): a smithy with a forge
## spot and an anvil, a piece to work (a batch in the works, or one finished
## and not yet quenched), and a sprite with the tongs and the smith
## animations.
func _can_forge(keeper: Node2D) -> bool:
    return str(_work["where"]) != "" and room.has("work") and _can_work(keeper, room.get("forge", {}), "tongs") \
        and _can_work(keeper, room.get("forge", {}), "quench") and _can_work(keeper, room.get("anvil", {}), "smith")


## The forge work with nothing in hand: no piece.
func _no_work() -> Dictionary:
    return {"where": "", "stage": 0, "heat": 0.0, "item": "", "made": 0.0, "done": false, "quenched": false}


## The keeper takes up the piece where it is: on the anvil (fetched from
## there) or in the fire (back to the forge to take it out).
func _take_up_work(keeper: Node2D) -> void:
    keeper.set_meta("forge_heats", 0)
    match str(_work["where"]):
        "anvil":
            _forge_walk(keeper, "fetch")
        "fire":
            _forge_walk(keeper, "to_fire")


## A walk in the forge work (meta "forge", the step): to the forge spot
## ("to_fire", "to_rest", "to_quench"), the anvil ("to_anvil", "fetch"),
## facing the work, or with the finished piece to their spot at the counter
## ("to_counter"); there, _forge_arrive.
func _forge_walk(keeper: Node2D, step: String) -> void:
    var to: Vector2 = keeper.get_meta("home")
    var facing := "south"
    if step != "to_counter":
        var spot: Dictionary = room.get("anvil" if step in ["to_anvil", "fetch"] else "forge", {})
        to = _spot_point(spot)
        facing = str(spot.get("facing", "west"))
    keeper.set_meta("forge", step)
    keeper.remove_meta("forge_left")
    _walk(keeper, to, WALK_SPEED, facing, "stand", func(): _forge_arrive(keeper, step))


func _forge_arrive(keeper: Node2D, step: String) -> void:
    match step:
        "fetch":
            _work["where"] = "hand"
            # A finished piece still hot goes straight to the tub; anything
            # else by the fire first.
            if bool(_work["done"]) and float(_work["heat"]) >= HAMMER_COLDEST:
                _forge_walk(keeper, "to_quench")
            else:
                _forge_walk(keeper, "to_fire")
        "to_fire":
            var reheat := str(_work["where"]) == "fire"
            _work["where"] = "hand"
            _forge_at(keeper, "heat", REHEAT if reheat else _bustle_rng.randf_range(HEAT_MIN, HEAT_MAX))
            _call_bellows()
        "to_rest":
            _forge_at(keeper, "rest", REST_SECONDS)
        "to_anvil":
            _forge_at(keeper, "smith", _bustle_rng.randf_range(SMITH_MIN, SMITH_MAX))
        "to_quench":
            keeper.set_meta("forge_dips", 0)
            keeper.set_meta("forge_up", true)
            keeper.set_meta("forge_wisp", WISP_SECONDS)
            _forge_at(keeper, "quench", QUENCH_SECONDS)
        "to_counter":
            # The finished piece set down on the counter in front of them.
            _lay_on_counter()
            _work = _no_work()
            _leave_work(keeper)


## A timed step at a work spot (meta "forge" the step, "forge_left" the seconds
## left of "forge_total", "forge_frame" the animation frame last seen):
## "heat" the work in the coals, "rest" laying it back in them, "smith" at
## the anvil, "quench" in the tub.
func _forge_at(keeper: Node2D, step: String, seconds: float, total := -1.0) -> void:
    var spot: Dictionary = room.get("anvil" if step == "smith" else "forge", {})
    var anim: String = str(spot.get("facing", "west")) + "_" + str({"heat": "tongs", "rest": "tongs", "smith": "smith", "quench": "quench"}[step])
    var spr := _sprite_of(keeper)
    keeper.set_meta("forge", step)
    if spr == null or spr.sprite_frames == null or not spr.sprite_frames.has_animation(anim):
        _back_to_counter(keeper)
        return
    keeper.set_meta("forge_left", seconds)
    keeper.set_meta("forge_total", seconds if total < 0.0 else total)
    keeper.set_meta("forge_frame", -1)
    spr.play(anim)


## The forge work goes on: the work heats in the coals, takes the blows (a
## ring and sparks as each lands, cooling, taking the batch's shape halfway)
## and hisses in the tub; each step's time up moves to the next.
func _forge_tick(keeper: Node2D, delta: float) -> void:
    if not keeper.has_meta("forge_left"):
        return
    var step := str(keeper.get_meta("forge"))
    var spr := _sprite_of(keeper)
    var frame := spr.frame if spr != null else -1
    var previous := int(keeper.get_meta("forge_frame", -1))
    var landed := frame != previous
    keeper.set_meta("forge_frame", frame)
    var total := float(keeper.get_meta("forge_total"))
    var left := float(keeper.get_meta("forge_left")) - delta
    match step:
        "heat", "rest":
            _work["heat"] = move_toward(float(_work["heat"]), 1.0, delta / HEAT_MIN)
        "smith":
            if landed and frame == SMITH_STRIKE_FRAME:
                _sound(SMITH_SOUND)
                _sparks(keeper.position + _jaw_offset(keeper, SMITH_JAW))
            _work["heat"] = maxf(HAMMER_COLDEST, float(_work["heat"]) - delta / COOL_SECONDS)
            # Halfway through the heat's hammering the work takes the shape of
            # how far along the batch is; never back to an earlier one.
            if left <= total / 2.0 and not bool(_work["done"]):
                _work["stage"] = maxi(int(_work["stage"]), _batch_stage(str(_work["item"])))
        "quench":
            left = _quench_tick(keeper, frame, previous, left, delta)
    if left > 0.0:
        keeper.set_meta("forge_left", left)
        return
    match step:
        "heat":
            _forge_walk(keeper, "to_quench" if bool(_work["done"]) else "to_anvil")
        "rest":
            # Laid in the coals, the tongs in it: back to the counter.
            _back_to_counter(keeper)
        "smith":
            var heats := int(keeper.get_meta("forge_heats", 0)) + 1
            keeper.set_meta("forge_heats", heats)
            if bool(_work["done"]):
                _forge_walk(keeper, "to_quench")
            else:
                _forge_walk(keeper, "to_rest" if heats >= VISIT_HEATS else "to_fire")
        "quench":
            if spr != null:
                spr.play()
            _forge_walk(keeper, "to_counter")


## The finished piece in the tub, `left` seconds to go: a dip each time the
## tongs reach the plunge frame after coming up (frame 0, or the animation
## starting over from a later frame than `previous`), QUENCH_DIPS of
## them, each a hiss and a big cloud; the last leaves it black and holds it
## under (the animation stopped there). At the latest when the time is up the
## last dip goes in and is held QUENCH_AFTER more. Steam rises off the water
## after the first. Returns the seconds left.
func _quench_tick(keeper: Node2D, frame: int, previous: int, left: float, delta: float) -> float:
    var dips := int(keeper.get_meta("forge_dips", 0))
    if frame == 0 or (previous >= 0 and frame < previous):
        keeper.set_meta("forge_up", true)
    var due := dips < QUENCH_DIPS and bool(keeper.get_meta("forge_up", true)) and frame >= QUENCH_PLUNGE_FRAME
    if dips < QUENCH_DIPS and left <= 0.0:
        dips = QUENCH_DIPS - 1
        due = true
        left = QUENCH_AFTER
    var at := keeper.position + _jaw_offset(keeper, _tool_point(keeper))
    if due:
        dips += 1
        keeper.set_meta("forge_dips", dips)
        keeper.set_meta("forge_up", false)
        _sound(QUENCH_SOUND)
        _steam(at, QUENCH_STEAM)
        if dips >= QUENCH_DIPS:
            _work["heat"] = 0.0
            _work["quenched"] = true
            left = maxf(left, QUENCH_AFTER)
            _hold_under(keeper)
        else:
            _work["heat"] = float(_work["heat"]) * 0.4
    elif dips > 0:
        var wisp := float(keeper.get_meta("forge_wisp", WISP_SECONDS)) - delta
        if wisp <= 0.0:
            wisp = WISP_SECONDS
            _steam(at, 0.4)
        keeper.set_meta("forge_wisp", wisp)
    return left


## The quenched piece held under the water: the quench animation stopped on
## the plunge frame.
func _hold_under(keeper: Node2D) -> void:
    var spr := _sprite_of(keeper)
    if spr == null:
        return
    spr.pause()
    spr.frame = QUENCH_PLUNGE_FRAME
    keeper.set_meta("forge_frame", QUENCH_PLUNGE_FRAME)


## The keeper leaves the forge work (or the way there, or the work area) for
## their spot behind the counter, facing the customers.
func _back_to_counter(keeper: Node2D) -> void:
    if keeper.has_meta("walking"):
        (keeper.get_meta("walking") as Tween).kill()
        keeper.remove_meta("walking")
    _leave_work(keeper)
    _walk(keeper, keeper.get_meta("home"), WALK_SPEED, "south")


## The keeper puts the forge work down where it is (_park_work).
func _leave_work(keeper: Node2D) -> void:
    if not keeper.has_meta("forge"):
        return
    _park_work(str(keeper.get_meta("forge")))
    for key in ["forge", "forge_left", "forge_total", "forge_frame", "forge_heats", "forge_dips", "forge_up", "forge_wisp"]:
        keeper.remove_meta(key)
    var spr := _sprite_of(keeper)
    if spr != null and not spr.is_playing():
        spr.play()


## Work in the tongs put down by a keeper leaving off at `step`: in the
## coals it stays there; quenched it goes on the counter; else on the anvil.
func _park_work(step: String) -> void:
    if str(_work["where"]) != "hand":
        return
    if step in ["heat", "rest"]:
        _work["where"] = "fire"
    elif bool(_work["quenched"]):
        _lay_on_counter()
        _work = _no_work()
    else:
        _work["where"] = "anvil"


## The keeper's forge step to carry over a redraw: {step, left, total, heats,
## dips, up}, or null when they are not at the forge work.
func _forge_state(keeper: Node2D) -> Variant:
    if not keeper.has_meta("forge"):
        return null
    return {"step": str(keeper.get_meta("forge")), "left": keeper.get_meta("forge_left") if keeper.has_meta("forge_left") else null,
        "total": float(keeper.get_meta("forge_total", 0.0)), "heats": int(keeper.get_meta("forge_heats", 0)),
        "dips": int(keeper.get_meta("forge_dips", 0)), "up": bool(keeper.get_meta("forge_up", true))}


## A redrawn keeper carries on with the forge work from where they were.
func _forge_resume(keeper: Node2D, state: Dictionary) -> void:
    if state["left"] == null:
        _forge_walk(keeper, str(state["step"]))
    else:
        _forge_at(keeper, str(state["step"]), float(state["left"]), float(state["total"]))
    keeper.set_meta("forge_heats", int(state.get("heats", 0)))
    if str(state["step"]) == "quench" and keeper.has_meta("forge_left"):
        var dips := int(state.get("dips", 0))
        keeper.set_meta("forge_dips", dips)
        keeper.set_meta("forge_up", bool(state.get("up", true)))
        keeper.set_meta("forge_wisp", WISP_SECONDS)
        if dips >= QUENCH_DIPS:
            _hold_under(keeper)


## The work lying off the keeper: in the coals it heats; on the anvil it
## cools. A batch in the works with no piece yet: its piece lies in the fire,
## shaped as far along as the batch is. A batch of its good landed since it
## was begun (`last_made` moved on, even with another batch of the good still
## in the works), or the good gone from `making`: the piece is finished. A
## finished piece nobody can quench
## (nobody tending, or a keeper who cannot do the forge work) is cleared.
func _work_lies(delta: float) -> void:
    match str(_work["where"]):
        "fire":
            _work["heat"] = move_toward(float(_work["heat"]), 1.0, delta / HEAT_MIN)
        "anvil":
            _work["heat"] = move_toward(float(_work["heat"]), 0.0, delta / COOL_SECONDS)
    var keeper := _tending()
    var at_it := keeper != null and keeper.has_meta("forge")
    # Work in the tongs with nobody at the forge work (their node redrawn
    # away) is put down.
    if str(_work["where"]) == "hand" and not at_it:
        _park_work("")
    var item := _making_item()
    if str(_work["where"]) == "" and item != "" and room.has("work"):
        _work = _no_work()
        _work.merge({"where": "fire", "stage": _batch_stage(item), "heat": 1.0, "item": item,
            "made": float(_last_made.get(item, 0.0))}, true)
    elif str(_work["where"]) != "" and not bool(_work["done"]):
        var item_now := str(_work["item"])
        if not _making.has(item_now) or float(_last_made.get(item_now, 0.0)) > float(_work["made"]):
            _work["done"] = true
            _work["stage"] = 2
    if bool(_work["done"]) and not at_it and (keeper == null or not _can_forge(keeper)):
        _work = _no_work()


## The good a batch's piece is made as: the first of `making` with a piece of
## its own on the work sheet, else the first of them; "" with none.
func _making_item() -> String:
    if _making.is_empty():
        return ""
    var pieces: Array = room.get("work", {}).get("pieces", [])
    for item in _making:
        if pieces.has(str(item)) and not str(item) in ["bar", "rough"]:
            return str(item)
    return str(_making[0])


## The shape for how far along `item`'s batch is: 0 the bar, 1 rough, 2 the
## item.
func _batch_stage(item: String) -> int:
    var progress := float(_making_progress.get(item, 0.0))
    if progress >= STAGE_ITEM:
        return 2
    return 1 if progress >= STAGE_ROUGH else 0


## The name of the piece the work is now: the bar, rough, or the good it is
## becoming (rough for one with no piece of its own).
func _work_piece() -> String:
    var pieces: Array = room.get("work", {}).get("pieces", [])
    match int(_work["stage"]):
        0:
            return "bar"
        1:
            return "rough"
    var item := str(_work["item"])
    if pieces.has(item) and not item in ["bar", "rough"]:
        return item
    return "rough"


## The finished piece set down on the counter at the keeper's spot: the
## good's picture, lying LAID_SECONDS (_laid_lies). One at a time.
func _lay_on_counter() -> void:
    _clear_laid()
    var item := str(_work["item"])
    if item == "" or not is_stall():
        return
    var size: Vector2i = room.get("size", StallScenes.SIZE)
    var x := float(room.get("keeper", {}).get("x", size.x / 2.0))
    _laid = _handoff_good(item, 1, Vector2(roundf(x), StallScenes.COUNTER_Y))
    if _laid != null:
        _laid.name = "laid_" + item
        _laid_left = LAID_SECONDS


## The piece on the counter lies its time, then fades away.
func _laid_lies(delta: float) -> void:
    if _laid == null or not is_instance_valid(_laid):
        _laid = null
        return
    _laid_left -= delta
    if _laid_left > 0.0:
        return
    var good := _laid
    _laid = null
    var t := good.create_tween()
    t.tween_property(good, "modulate:a", 0.0, LAID_FADE)
    t.tween_callback(good.queue_free)
    good.set_meta("tween", t)


func _clear_laid() -> void:
    if _laid != null and is_instance_valid(_laid):
        _laid.free()
    _laid = null


## A piece of work: the cold iron, and over it the same piece at heat, as
## clear as the work is cool. The jaw holds it at the node's origin.
func _new_piece() -> Node2D:
    var piece := Node2D.new()
    piece.name = "Piece"
    for part in ["Cold", "Hot"]:
        var spr := Sprite2D.new()
        spr.name = part
        spr.centered = false
        spr.region_enabled = true
        piece.add_child(spr)
    piece.visible = false
    return piece


## Shape a piece node as the work is now, the work running right of the jaw
## (flip: left).
func _shape_piece(piece: Node2D, flip: bool) -> void:
    var work: Dictionary = room.get("work", {})
    var sheet := _texture(str(work.get("sheet", "")))
    var index: int = (work.get("pieces", []) as Array).find(_work_piece())
    piece.visible = sheet != null and index >= 0
    if not piece.visible:
        return
    var d := _density()
    var cell: Vector2 = Vector2(work["cell"]) * d
    var jaw: Vector2 = Vector2(work["jaw"])
    # The sheet's first row is the work at heat, the second cold.
    for row in 2:
        var spr: Sprite2D = piece.get_node("Hot" if row == 0 else "Cold")
        spr.texture = sheet
        spr.region_rect = Rect2(Vector2(index * cell.x, row * cell.y), cell)
        spr.scale = Vector2.ONE / d
        spr.position = -jaw
    (piece.get_node("Hot") as Sprite2D).modulate.a = float(_work["heat"])
    piece.scale = Vector2(-1.0 if flip else 1.0, 1.0)


## Draw the work where it is: lying in the fire with the tongs, laid on the
## anvil, or with the keeper — at the jaw of the tongs their pose draws (in the
## coals, on the anvil, in the tub), or hanging from their hand in the tongs as
## they walk.
func _show_work() -> void:
    var where := str(_work["where"])
    var keeper := _tending()
    var holding := where == "hand" and keeper != null and keeper.has_meta("forge")
    var work: Dictionary = room.get("work", {})
    var cell := Vector2(work.get("cell", Vector2i.ZERO)) * _density()
    var jaw := Vector2(work.get("jaw", Vector2i.ZERO))
    _fire_tongs.visible = where == "fire" and _fire_tongs.texture != null
    if _fire_tongs.visible:
        _fire_tongs.region_enabled = true
        _fire_tongs.region_rect = Rect2(Vector2(cell.x, 2 * cell.y), cell)
        _fire_tongs.position = FIRE_JAW - jaw
    _fire_piece.position = FIRE_JAW
    _shape_piece(_fire_piece, true)
    _fire_piece.visible = _fire_piece.visible and where == "fire"
    var anvil: Dictionary = room.get("anvil", {})
    _anvil_piece.position = _spot_point(anvil) + _facing_jaw(str(anvil.get("facing", "west")), SMITH_JAW * ROOM_PX_PER_WORLD_PX)
    _shape_piece(_anvil_piece, str(anvil.get("facing", "west")) == "west")
    _anvil_piece.visible = _anvil_piece.visible and where == "anvil"
    if not holding:
        if _held.get_parent() != _work_layer:
            _held.get_parent().remove_child(_held)
            _work_layer.add_child(_held)
        _held.visible = false
        return
    if _held.get_parent() != keeper:
        _held.get_parent().remove_child(_held)
        keeper.add_child(_held)
    _held.visible = true
    _held.position = Vector2.ZERO
    var tongs: Sprite2D = _held.get_node("Tongs")
    var piece: Node2D = _held.get_node("Piece")
    var step := str(keeper.get_meta("forge"))
    var facing := _facing_of(keeper)
    if keeper.has_meta("forge_left"):
        # At work: the pose draws the tongs; the work is at their jaw.
        tongs.visible = false
        piece.rotation = 0.0
        piece.position = _jaw_offset(keeper, SMITH_JAW if step == "smith" else _tool_point(keeper))
        _shape_piece(piece, facing == "west")
        # In the tub the work is under the water; held over it, it shows.
        if step == "quench" and _sprite_of(keeper).frame != 0:
            piece.visible = false
        keeper.move_child(_held, -1)
        return
    # Walking: the tongs hang from the hand at arm's length, the work held
    # in their jaws at the foot, out the way they walk.
    var hold := Vector2(work.get("hold", Vector2i.ZERO))
    var hand := _jaw_offset(keeper, _hand_point(keeper))
    tongs.visible = tongs.texture != null
    tongs.region_enabled = true
    tongs.region_rect = Rect2(Vector2(0, 2 * cell.y), cell)
    tongs.position = hand - hold
    piece.rotation = 0.0
    _shape_piece(piece, facing == "west")
    piece.position = hand + Vector2(TONGS_GRIP if facing == "west" else -TONGS_GRIP, TONGS_REACH)
    keeper.move_child(_held, 0 if facing == "north" else -1)


## How far below the hand the hanging tongs hold the work (room px: the
## hanging tongs' jaws in stall_smithy_work.png, from where they are held),
## and how far back across the jaws the work reaches, so they grip it.
const TONGS_REACH := 8.0
const TONGS_GRIP := 2.5


## A point given from the feet in cell px facing east (SalemRig.POINTS), from
## the holder's origin as the keeper is drawn now (west mirrored).
func _jaw_offset(keeper: Node2D, point: Vector2) -> Vector2:
    var spr := _sprite_of(keeper)
    var scale := absf(spr.scale.y) if spr != null else ROOM_PX_PER_WORLD_PX
    return _facing_jaw(_facing_of(keeper), point * scale)


## A point given facing east, for a figure facing `facing` (west mirrored).
func _facing_jaw(facing: String, point: Vector2) -> Vector2:
    return Vector2(-point.x if facing == "west" else point.x, point.y)


## The tool point of the keeper's pose on the frame shown (cell px from the
## feet, facing east), or the smith frames' jaw when there is none.
func _tool_point(keeper: Node2D) -> Vector2:
    var pose := _pose_points(keeper)
    var tool = pose.get("tool", null)
    return Vector2(tool[0], tool[1]) if tool is Array else SMITH_JAW


## The keeper's near hand on the frame shown (cell px from the feet, facing
## east).
func _hand_point(keeper: Node2D) -> Vector2:
    var hands: Array = _pose_points(keeper).get("hands", [])
    return Vector2(hands[0][0], hands[0][1]) if not hands.is_empty() else Vector2(12, -27)


func _pose_points(keeper: Node2D) -> Dictionary:
    var spr := _sprite_of(keeper)
    if spr == null:
        return {}
    var figure := str(spr.get("figure")) if spr.get("figure") != null else "straight"
    var poses: Array = SalemRig.POINTS.get(figure, SalemRig.POINTS["straight"]).get(str(spr.animation).replace("west_", "east_"), [])
    return poses[clampi(spr.frame, 0, poses.size() - 1)] if not poses.is_empty() else {}


## The flames step through their frames, roaring while the bellows' blast
## is up.
func _dance_flames(delta: float) -> void:
    if not _flames.visible or _flames.hframes < 1:
        return
    _flame_left -= delta
    if _flame_left > 0.0:
        return
    _flame_left = _flame_rng.randf_range(FLAME_STEP_MIN, FLAME_STEP_MAX)
    var column := (_flames.frame % _flames.hframes + 1) % _flames.hframes
    _flames.frame = column + (_flames.hframes if _flare > FLAME_ROAR else 0)


## Sparks off a blow at `at` (room px): bright motes flung up and out, falling
## as they fade.
func _sparks(at: Vector2) -> void:
    for i in SPARKS:
        var mote := ColorRect.new()
        mote.size = Vector2.ONE * 0.5
        mote.color = SPARK_COLOURS[i % SPARK_COLOURS.size()]
        mote.mouse_filter = Control.MOUSE_FILTER_IGNORE
        mote.position = at
        _fx.add_child(mote)
        var out := Vector2(_flame_rng.randf_range(-1.0, 1.0), _flame_rng.randf_range(-1.0, -0.2)).normalized() * _flame_rng.randf_range(0.4, 1.0) * SPARK_REACH
        var tween := mote.create_tween()
        tween.set_parallel()
        tween.tween_property(mote, "position", at + out, SPARK_SECONDS).set_ease(Tween.EASE_OUT).set_trans(Tween.TRANS_QUAD)
        tween.tween_property(mote, "modulate:a", 0.0, SPARK_SECONDS).set_ease(Tween.EASE_IN)
        tween.chain().tween_callback(mote.queue_free)


## Steam off the quench at `at`: pale puffs rising, spreading and fading.
## `size` scales the cloud: more puffs (a wisp below 1), and above 1 rising
## higher and lasting longer.
func _steam(at: Vector2, size := 1.0) -> void:
    var count := maxi(1, roundi(STEAM_PUFFS * size))
    var seconds := STEAM_SECONDS * maxf(1.0, size)
    var rise := STEAM_RISE * maxf(1.0, (1.0 + size) / 2.0)
    for i in count:
        var puff := ColorRect.new()
        puff.size = Vector2.ONE * _flame_rng.randf_range(0.5, 1.0)
        puff.color = Color(0.92, 0.92, 0.9, 0.55)
        puff.mouse_filter = Control.MOUSE_FILTER_IGNORE
        puff.position = at + Vector2(_flame_rng.randf_range(-2.5, 2.5), _flame_rng.randf_range(-1.0, 0.5))
        _fx.add_child(puff)
        var delay := i * seconds / (2.0 * count)
        var up := Vector2(_flame_rng.randf_range(-3.0, 3.0), -rise * _flame_rng.randf_range(0.6, 1.0))
        var tween := puff.create_tween()
        tween.set_parallel()
        tween.tween_property(puff, "position", puff.position + up, seconds).set_delay(delay).set_ease(Tween.EASE_OUT)
        tween.tween_property(puff, "scale", Vector2.ONE * 1.5, seconds).set_delay(delay)
        tween.tween_property(puff, "modulate:a", 0.0, seconds).set_delay(delay).set_ease(Tween.EASE_IN)
        tween.chain().tween_callback(puff.queue_free)


## Whether the villager drawn as `holder` is at work on this business: the
## engine's repair window (source_activity_kind, LLM-441), or the wright's
## equipment job (kind "service", LLM-1092), on this structure.
func _mending(holder: Node2D) -> bool:
    return _work_kind(holder) != ""


## The engine's work window the villager drawn as `holder` has on this
## structure: "repair", "service", or "" for none.
func _work_kind(holder: Node2D) -> String:
    if world == null:
        return ""
    var c: Node2D = world.placed_npcs.get(str(holder.name), null)
    if c == null or not is_instance_valid(c):
        return ""
    if str(c.get_meta("source_activity_object_id", "")) != structure_id:
        return ""
    var kind := str(c.get_meta("source_activity_kind", ""))
    if kind == "repair" or kind == "service":
        return kind
    return ""


## Everyone mending here works where they stand (meta "mend" while at it). One
## on the move — walking, coming in, going out, or making a handoff — stops
## and starts again once still; one who spoke stands while _mend_hold runs;
## one whose repair has ended stands as before.
func _mend(delta: float) -> void:
    for id in _mend_hold.keys():
        _mend_hold[id] = float(_mend_hold[id]) - delta
        if float(_mend_hold[id]) <= 0.0:
            _mend_hold.erase(id)
    for entry in _hits:
        var holder: Node2D = entry["holder"]
        if not is_instance_valid(holder):
            continue
        var spr := _sprite_of(holder)
        if spr == null:
            continue
        var moving := holder.has_meta("walking") or holder.has_meta("entering") or holder.has_meta("leaving") \
            or str(_handoff_now.get("keeper", "")) == str(holder.name)
        if moving or _mend_hold.has(str(holder.name)) or not _mending(holder):
            if holder.has_meta("mend"):
                _end_mend(holder, spr, not moving)
            continue
        if not holder.has_meta("mend"):
            _start_mend(holder, spr)
        _mend_beat(holder, spr, delta)


func _start_mend(holder: Node2D, spr: AnimatedSprite2D) -> void:
    var width := float(room.get("size", Vector2i(128, 112)).x)
    var facing := "east" if holder.position.x >= width / 2.0 else "west"
    # The wright's equipment job is bench work: the hammer (the rig's smith
    # motion, east/west), not the hatchet a mend swings (LLM-1092).
    var work := "smith" if _work_kind(holder) == "service" else "chop"
    var swing := spr.sprite_frames != null and spr.sprite_frames.has_animation(facing + "_" + work)
    holder.set_meta("mend", {"facing": facing, "swing": swing, "work": work, "was": spr.animation,
        "frame": -1, "time": 0.0, "down": false})
    if swing:
        spr.play(facing + "_" + work)


## One frame of the work: the swing's strike frame, or the stand-in's dip
## coming down, is a blow.
func _mend_beat(holder: Node2D, spr: AnimatedSprite2D, delta: float) -> void:
    var m: Dictionary = holder.get_meta("mend")
    if bool(m["swing"]):
        var anim := str(m["facing"]) + "_" + str(m["work"])
        if spr.animation != anim:
            spr.play(anim)
        var strike := SMITH_STRIKE_FRAME if str(m["work"]) == "smith" else WorkAim.STRIKE_FRAME
        if spr.frame == strike and int(m["frame"]) != strike:
            _blow(holder, spr, m)
        m["frame"] = spr.frame
        return
    m["time"] = float(m["time"]) + delta
    var beat := float(absi(hash(str(holder.name))) % 100) / 100.0 * MEND_PERIOD
    var down := fmod(float(m["time"]) + beat, MEND_PERIOD) < MEND_DOWN
    if down and not bool(m["down"]):
        _blow(holder, spr, m)
    m["down"] = down
    if not spr.has_meta("rest_y"):
        spr.set_meta("rest_y", spr.position.y)
    spr.position.y = float(spr.get_meta("rest_y")) + (MEND_DIP if down else 0.0)


## A blow: wood chips thrown back toward the mender from where it lands — the
## hatchet's head on its strike frame (WorkAim, as on the map), or just in
## front of a stand-in — and a knock.
func _blow(holder: Node2D, spr: AnimatedSprite2D, m: Dictionary) -> void:
    var facing := str(m["facing"])
    var side: Vector2 = WorkAim.FACING_DIR[facing]
    var at := Vector2(MEND_REACH.x * side.x, MEND_REACH.y)
    # Bench work (LLM-1092): grit off the stone at the hammer's reach, and the
    # anvil ring the smithy's own hammering uses.
    if str(m["work"]) == "smith":
        var grit := WorkChipsScript.new()
        grit.position = at
        grit.z_index = 1
        holder.add_child(grit)
        grit.burst(WorkChipsScript.STONE, -side)
        _sound(SMITH_SOUND)
        return
    if bool(m["swing"]):
        at = WorkAim.strike_point(Vector2.ZERO, Vector2.ZERO, facing, spr.scale.x, WorkAim.strike_points(spr))
    var chips := WorkChipsScript.new()
    chips.position = at
    chips.z_index = 1
    holder.add_child(chips)
    chips.burst(WorkChipsScript.WOOD, -side)
    _sound(MEND_SOUND)


## Stop the work: back to the stance they had (unless off on a walk, whose
## own animation stands).
func _end_mend(holder: Node2D, spr: AnimatedSprite2D, restore: bool) -> void:
    var m: Dictionary = holder.get_meta("mend")
    holder.remove_meta("mend")
    if spr.has_meta("rest_y"):
        spr.position.y = float(spr.get_meta("rest_y"))
    if restore:
        spr.play(m["was"])


func _sound(sound_name: String) -> void:
    if sound_hook.is_valid():
        sound_hook.call(sound_name)
        return
    if not is_inside_tree():
        return
    var s := get_node_or_null("/root/Sound")
    if s != null:
        s.play(sound_name)


## Seat a villager in a seat spot; an animal stands, facing the spot's way when
## its sprite has that facing. In bed a
## sleeper dozes, eyes shut (`south_doze`); anyone else shows their face — the
## cover hides the rest (_tuck_in).
func _pose(spr: AnimatedSprite2D, facing: String, pose: String) -> void:
    if spr.sprite_frames == null:
        return
    if pose == "fiddle":
        facing = _fiddle_facing
    var wanted := facing + "_" + (pose if pose in ["seat", "fiddle"] else "idle")
    if pose == "sleep":
        wanted = "south_doze"
    for anim in [wanted, facing + "_idle", "south_idle"]:
        if spr.sprite_frames.has_animation(anim):
            spr.play(anim)
            return


func _relayout() -> void:
    if not visible or not is_inside_tree() or room.is_empty():
        return
    _stretch = get_viewport().get_final_transform().get_scale()
    if _stretch.x <= 0.0 or _stretch.y <= 0.0:
        _stretch = Vector2.ONE
    var size := Vector2(room.get("size", Vector2i(128, 112)))
    var screen := get_viewport().get_visible_rect().size
    var avail := screen * _stretch * Vector2(0.92, 0.72)
    # The scale is the whole screen's, talk panel or not (LLM-1387): opening
    # the talk panel never shrinks the room; what no longer fits above it
    # scrolls.
    _fit_k = maxi(pixel_scale_for(avail, size), MIN_PIXEL_SCALE)
    var upright: bool = OrientationGuard.is_upright()
    if upright:
        # The width inside the window's own padding, edge to edge.
        var padding: float = sheet.get_theme_stylebox("panel").get_minimum_size().x \
            + _pad.get_theme_constant("margin_left") + _pad.get_theme_constant("margin_right")
        avail = Vector2(screen.x - padding, screen.y * UPRIGHT_ROOM_SHARE) * _stretch
        _fit_k = upright_stall_scale(avail, size) if is_stall() else upright_room_scale(avail, size)
    _most_k = most_scale(view_for(avail, size, _fit_k) * _fit_k, _fit_k)
    k = zoomed_scale(_fit_k, _most_k, zoom_steps)
    zoom_steps = k - _fit_k
    var talk := talk_height()
    # The window's frame (title row, padding, "and N more") is what the sheet
    # needs past the stage.
    var frame := sheet.get_combined_minimum_size().y - stage.get_combined_minimum_size().y
    # The whole window stays below the top bar (LLM-1392), as it stays above
    # the talk panel.
    var top := top_bar_height()
    # Upright, every room has the same space, whatever its own size, so the talk
    # panel always begins at the same place; it takes the rest of the height.
    # The 1 is for rounding, so the room does not lose a row to the panel it
    # made room for.
    var talk_top := 0.0
    if upright:
        talk_top = top + frame + screen.y * UPRIGHT_ROOM_SHARE + 2.0 * TALK_GAP + 1.0
    _set_talk_top(talk_top)
    if talk > 0.0:
        talk = maxf(0.0, minf(talk, screen.y - top - frame - MIN_STAGE_ABOVE_TALK - 2.0 * TALK_GAP))
    avail.y = minf(avail.y, (screen.y - top - talk - frame - 2.0 * TALK_GAP) * _stretch.y)
    # A room cut at the top or bottom keeps the bottom of the part shown
    # where it was — the floor, where people stand, stays in view as the
    # talk panel opens, closes or changes height.
    var bottom := _pan.y + _view.y
    # The window keeps its size and place at the fit whatever the zoom
    # (LLM-1400): a step only shows less of the room in it, bigger. Whole art
    # px as far as it reaches; past the last, a sliver of the next.
    var window := view_for(avail, size, _fit_k) * _fit_k
    _view = view_for(window, size, k)
    var px := Vector2(k / _stretch.x, k / _stretch.y)
    stage.custom_minimum_size = window / _stretch
    # After the stage's new size: a Control is never smaller than its
    # minimum, and the container's minimum (the window's) follows the stage's
    # only at the end of the frame unless something resizes it now.
    _center.offset_bottom = -talk
    # A window that fits centred where it was, a gap clear of the top bar,
    # stays there; one that would not is centred in the space below the bar.
    var high := frame + stage.custom_minimum_size.y
    _center.offset_top = top if (screen.y - talk - high) / 2.0 < top + TALK_GAP else 0.0
    if upright:
        # Centred in its space under the top bar, the talk panel open or not.
        _center.offset_top = top
        _center.offset_bottom = minf(talk_top, screen.y - talk) - screen.y
    # Clipped only while it scrolls; otherwise nothing clips, as before. A
    # room cut at the top or bottom is clipped to the picture: nothing of it
    # shows behind the title row, which stays plain, and a soft edge inside
    # the picture shows it goes on (LLM-1400), at the fit or zoomed in, the
    # talk panel open or not. One cut only along has its top row at the
    # picture's top, so it leaves room above for bubbles over the back row.
    var headroom := 0.0
    if _view.y >= size.y and scrolls():
        headroom = BUBBLE_HEADROOM / _stretch.y
    _clip.clip_contents = scrolls()
    _clip.position = Vector2(0, -headroom)
    _clip.size = stage.custom_minimum_size + Vector2(0, headroom)
    _scene.scale = px
    var pan := _pan
    if _centre_pan:
        _centre_pan = false
        var door: Dictionary = room.get("door", {})
        # Along, centred on the door; up and down, the floor.
        pan = Vector2(int(door.get("x", size.x / 2.0)) - _view.x / 2.0, size.y - _view.y)
    elif bottom > 0.0:
        pan.y = bottom - _view.y
    _set_pan(pan)


## How much of the screen's bottom the talk panel covers, in canvas px: 0
## while it is closed (LLM-1387).
func talk_height() -> float:
    if talk_sheet == null or not is_instance_valid(talk_sheet) or not talk_sheet.is_visible_in_tree():
        return 0.0
    var screen := get_viewport().get_visible_rect().size
    return clampf(screen.y - talk_sheet.get_global_rect().position.y, 0.0, screen.y)


## The game's top bar's height in canvas px.
func top_bar_height() -> float:
    return OrientationGuard.top_bar_height()


## main.gd gives the talk panel's sheet: the window lays itself out again as
## it opens, closes, or changes height or place.
func set_talk_sheet(s: Control) -> void:
    talk_sheet = s
    s.item_rect_changed.connect(_relayout)
    s.visibility_changed.connect(_relayout)


## The ramp for the soft edge on `side`: the panel's own colour at the edge,
## to nothing inward.
func _fade_texture(side: int) -> GradientTexture2D:
    var style := sheet.get_theme_stylebox("panel") as StyleBoxFlat
    var colour := style.bg_color if style != null else Color(0.1, 0.1, 0.1)
    colour.a = FADE_ALPHA
    var ramp := Gradient.new()
    ramp.set_color(0, colour)
    ramp.set_color(1, Color(colour, 0.0))
    var tex := GradientTexture2D.new()
    tex.gradient = ramp
    tex.width = 64
    tex.height = 64
    var edge := {SIDE_TOP: Vector2(0, 0), SIDE_BOTTOM: Vector2(0, 1), SIDE_LEFT: Vector2(0, 0), SIDE_RIGHT: Vector2(1, 0)}
    var inward := {SIDE_TOP: Vector2(0, 1), SIDE_BOTTOM: Vector2(0, 0), SIDE_LEFT: Vector2(1, 0), SIDE_RIGHT: Vector2(0, 0)}
    tex.fill_from = edge[side]
    tex.fill_to = inward[side]
    return tex


## A soft edge on each side where the room goes on past the part shown, inside
## the stage (LLM-1400: the same cue on every side, at the fit or zoomed in).
func _place_fades() -> void:
    if _fades.is_empty():
        return
    var size := Vector2(room.get("size", Vector2i(128, 112)))
    var shown := stage.custom_minimum_size
    var top := _fades[SIDE_TOP] as TextureRect
    top.visible = scrolls() and _pan.y > 0.0
    top.position = Vector2.ZERO
    top.size = Vector2(shown.x, FADE_DEPTH)
    var bottom_fade := _fades[SIDE_BOTTOM] as TextureRect
    bottom_fade.visible = scrolls() and _pan.y < size.y - _view.y
    bottom_fade.position = Vector2(0, shown.y - FADE_DEPTH)
    bottom_fade.size = Vector2(shown.x, FADE_DEPTH)
    var left := _fades[SIDE_LEFT] as TextureRect
    left.visible = scrolls() and _pan.x > 0.0
    left.position = Vector2.ZERO
    left.size = Vector2(FADE_DEPTH, shown.y)
    var right := _fades[SIDE_RIGHT] as TextureRect
    right.visible = scrolls() and _pan.x < size.x - _view.x
    right.position = Vector2(shown.x - FADE_DEPTH, 0)
    right.size = Vector2(FADE_DEPTH, shown.y)


## Under a px is only the containers rounding their sizes, not a new place.
func _set_talk_top(y: float) -> void:
    if y == _talk_top or (y > 0.0 and absf(y - _talk_top) < 1.0):
        return
    _talk_top = y
    talk_top_changed.emit(y)


## A room's scale on a phone held upright (LLM-1410): the biggest whole one at
## which its height fits. Every room comes out about as tall, and people about
## as big; the width is whatever it is, and a room wider than the screen
## scrolls. Not held to MAX_PIXEL_SCALE: a phone has two or three device px to a
## desktop's one.
static func upright_room_scale(avail_px: Vector2, art: Vector2) -> int:
    if art.y <= 0:
        return MIN_PIXEL_SCALE
    return maxi(floori(avail_px.y / art.y), MIN_PIXEL_SCALE)


## A stall's: the player shops from it, so all of its front shows, give or take
## the few art px that the whole scale nearest to the width cuts.
static func upright_stall_scale(avail_px: Vector2, art: Vector2) -> int:
    if art.x <= 0:
        return MIN_PIXEL_SCALE
    return maxi(mini(roundi(avail_px.x / art.x), upright_room_scale(avail_px, art)), MIN_PIXEL_SCALE)


## The biggest whole scale at which the room fits, 1..MAX_PIXEL_SCALE.
static func pixel_scale_for(avail_px: Vector2, art: Vector2) -> int:
    if art.x <= 0 or art.y <= 0:
        return 1
    return clampi(mini(floori(avail_px.x / art.x), floori(avail_px.y / art.y)), 1, MAX_PIXEL_SCALE)


## How much of an `art`-sized room shows at `scale` in `avail_px`: all of it,
## or on a side too big, whole art px as far as the window reaches.
static func view_for(avail_px: Vector2, art: Vector2, scale: int) -> Vector2:
    return Vector2(minf(art.x, maxf(1.0, floorf(avail_px.x / scale))), minf(art.y, maxf(1.0, floorf(avail_px.y / scale))))


## The most the player can zoom a window `window_px` big (LLM-1400): the
## biggest whole scale that still shows ZOOM_ROWS art px top to bottom, never
## below `fit`.
static func most_scale(window_px: Vector2, fit: int) -> int:
    return maxi(fit, floori(window_px.y / ZOOM_ROWS))


## k at `steps` whole steps of zoom above `fit`, kept from `fit` to `most`.
static func zoomed_scale(fit: int, most: int, steps: int) -> int:
    return clampi(fit + steps, fit, maxi(fit, most))


## The k a pinch asks for: the k it began at, grown or shrunk as the span
## between the fingers, to the nearest whole step.
static func pinch_scale(start_k: int, start_span: float, span: float) -> int:
    if start_span <= 0.0 or span <= 0.0:
        return start_k
    return roundi(start_k * span / start_span)


## Zoom to `steps` above the fit, the room's point under `focus` (stage-local)
## kept where it is in the stage (LLM-1400), which keeps its size and place.
func zoom_to(steps: int, focus: Vector2) -> void:
    var to := zoomed_scale(_fit_k, _most_k, steps)
    if to == k or not visible:
        return
    # The stage's size is its minimum (it shrinks to it), and the minimum is
    # right at once where the size waits for the container's sort.
    var shown := stage.custom_minimum_size
    var at := Vector2(0.5, 0.5)
    if shown.x > 0.0 and shown.y > 0.0:
        at = (focus / shown).clamp(Vector2.ZERO, Vector2.ONE)
    var art := _pan + at * _view
    zoom_steps = to - _fit_k
    _view_follow.on = false
    hide_tag()
    _relayout()
    _set_pan(art - at * _view)


## Whether the room is bigger than the part shown.
func scrolls() -> bool:
    var size := Vector2(room.get("size", Vector2i(128, 112)))
    return _view.x > 0.0 and (_view.x < size.x or _view.y < size.y)


## Keep the player's character in the middle of a room that shows only in part
## (`_view_follow`). `at_once` jumps there: the window has just opened.
func _follow(delta: float, at_once := false) -> void:
    var me := _holder(pc_actor_id) if pc_actor_id != "" else null
    var walks := me != null and me.has_meta("walking")
    var theirs := not _pinch.is_empty() or bool(_press.get("drag", false))
    if not _view_follow.goes(1 if walks else ViewFollow.NO_WALK, _pan, not _press.is_empty(), theirs):
        return
    if me == null or not scrolls() or not OrientationGuard.is_upright():
        _view_follow.stand(_pan)
        return
    var most := Vector2(room.get("size", Vector2i(128, 112))) - _view
    var to := (me.position + HIT_BOX.get_center() - _view / 2.0).clamp(Vector2.ZERO, most.max(Vector2.ZERO))
    _set_pan(_view_follow.step(to, INF if at_once else delta))


## Show the room from `pan` (art px), kept inside the room: to a whole art px,
## or on a phone held upright to a screen px, as five or more of them to an art
## px would make the view jerk along behind the character.
func _set_pan(pan: Vector2) -> void:
    var step := 1.0 / k if OrientationGuard.is_upright() else 1.0
    var size := Vector2(room.get("size", Vector2i(128, 112)))
    _pan = Vector2(clampf(snappedf(pan.x, step), 0.0, maxf(0.0, size.x - _view.x)),
        clampf(snappedf(pan.y, step), 0.0, maxf(0.0, size.y - _view.y)))
    _snap()
    _place_fades()


## Put the room's origin on a whole screen pixel so every art pixel is
## exactly k screen pixels.
func _snap() -> void:
    if stage == null or not stage.is_inside_tree():
        return
    var base := Vector2(0, -_clip.position.y) - _pan * Vector2(k / _stretch.x, k / _stretch.y)
    _scene.position = base
    var screen_origin := _scene.get_global_transform_with_canvas().origin * _stretch
    _scene.position = base + (screen_origin.round() - screen_origin) / _stretch


## A stage-local point in room art px.
func _art_at(local: Vector2) -> Vector2:
    return (local - _clip.position - _scene.position) * _stretch / float(k)


## A line spoken by someone drawn in the room shows as a bubble over their
## head; a newer line replaces theirs. Someone not drawn (outside, upstairs, or
## past the spots) gets none — the talk panel keeps every line.
func say(npc_id: String, text: String) -> void:
    if npc_id == "" or text == "":
        return
    var holder := _holder(npc_id)
    if holder == null:
        # Someone walking out says it over their shoulder.
        holder = _leaving(npc_id)
    if holder == null:
        return
    # A hand turns to the customers to speak and holds it a while — once
    # there, if still walking in. Speaking stops a pull at the bellows (or the
    # way there) where they stand; they walk back at their next turn.
    if holder.has_meta("hand"):
        if holder.has_meta("bellows"):
            _stop_pull(holder)
            holder.set_meta("bellows", true)
        if not holder.has_meta("walking"):
            holder.set_meta("facing", "south")
            var hand_spr := _sprite_of(holder)
            if hand_spr != null:
                _pose(hand_spr, "south", "stand")
            holder.set_meta("turn_left", SPEAK_HOLD)
    # The one tending a stall stops to speak, facing the customers — but not
    # in the middle of handing something over, nor on the way in by the side
    # door (they would stand in it). From a smithy's forge work (or on the
    # way there) they come back to the counter to speak.
    elif is_stall() and holder.get_parent() == _staff and holder.has_meta("keeper") and not holder.has_meta("leaving") \
            and _handoff_now.is_empty() and not (holder.has_meta("entering") and holder.has_meta("walking")):
        if holder.has_meta("walking"):
            (holder.get_meta("walking") as Tween).kill()
            holder.remove_meta("walking")
        if holder.has_meta("forge") \
                or holder.position.x < float(room.get("counter_from", 0)):
            _back_to_counter(holder)
        else:
            var spr := _sprite_of(holder)
            if spr != null:
                _pose(spr, "south", "stand")
        _bustle_left = SPEAK_HOLD
    # A mender stops the work to speak, a while (LLM-780); _mend stands them.
    if _mending(holder):
        _mend_hold[npc_id] = SPEAK_HOLD
    SpeechBubbleScript.say_over(holder, BUBBLE_NODE, text, func(bubble: Node2D):
        bubble.anchor_y = BUBBLE_ANCHOR_Y
        bubble.opens_left = _opens_left_at(holder))


## Whether the fiddler of this room is drawn walking, on the way to play
## (LLM-1222): the music in here waits for them.
func fiddler_on_the_way() -> bool:
    if not visible or world == null or str(world.music_at) != structure_id or structure_id == "":
        return false
    var holder := _holder(str(world.music_by))
    return holder != null and (holder.has_meta("walking") or holder.has_meta("entering"))


## The drawn person `id`, in front of the counter or behind it, or null.
func _holder(id: String) -> Node2D:
    var holder := _people.get_node_or_null(NodePath(id)) as Node2D
    if holder == null:
        holder = _staff.get_node_or_null(NodePath(id)) as Node2D
    return holder


## On the right side of the room a bubble opens left, over the room rather
## than past the window's edge (LLM-752).
func _opens_left_at(holder: Node) -> bool:
    var view := _view if _view.x > 0.0 else Vector2(room.get("size", Vector2i(128, 112)))
    return (holder as Node2D).position.x - _pan.x > view.x / 2.0


func _on_npc_spoke(npc_id: String, _name: String, text: String, _kind: String, _at: String,
        _structure_id: String, _mentions: Array, _speaker_x: float, _speaker_y: float, _room_id: String,
        addressee_id: String, _addressee_name: String, _mention_prices: Dictionary, _huddle_scoped: bool,
        recipient_ids: Array) -> void:
    _heed(npc_id, recipient_ids)
    _draw_eyes(npc_id, addressee_id, recipient_ids)
    say(npc_id, text)


## A line draws eyes to its speaker (LLM-1712): of whoever heard it (its `heard` ids),
## and of the whole room while the court sits. The speaker looks at the one it is said
## to, else goes on looking where they did: at whoever spoke before them.
func _draw_eyes(speaker: String, addressee: String, heard: Array) -> void:
    if is_stall() or _holder(speaker) == null:
        return
    var all := _magistrate() != null
    for entry in _hits:
        var id := str(entry["id"])
        if id != speaker and (all or heard.has(id)):
            _look_at(id, speaker)
    if addressee != speaker and addressee != "" and _holder(addressee) != null:
        _look_at(speaker, addressee)


## The player's own character turns to no speaker: it looks as its place has it.
func _look_at(id: String, to: String) -> void:
    if id != pc_actor_id:
        _attention[id] = {"to": to, "left": _attend_rng.randf_range(ATTEND_MIN, ATTEND_MAX)}


## Turns those who stand idle, each in their own time (LLM-1712): to whom they look at,
## else as their place has them. Someone first seen standing, or just arrived, looks the
## right way from the start.
func _attend(delta: float) -> void:
    for id in _attention.keys():
        _attention[id]["left"] = float(_attention[id]["left"]) - delta
        # Gone too when either of them has left the room.
        if float(_attention[id]["left"]) <= 0.0 or _holder(str(_attention[id]["to"])) == null or _holder(id) == null:
            _attention.erase(id)
    var judge := _magistrate()
    var idle := {}
    for entry in _hits:
        var holder: Node2D = entry["holder"]
        if not is_instance_valid(holder) or not _stands_idle(holder):
            continue
        var id := str(entry["id"])
        idle[id] = true
        var wanted := _wanted_facing(holder, judge)
        if not _looks.has(id):
            _looks[id] = {"facing": wanted, "wait": -1.0}
        var look: Dictionary = _looks[id]
        if wanted == str(look["facing"]):
            look["wait"] = -1.0
        elif float(look["wait"]) < 0.0:
            look["wait"] = _attend_rng.randf_range(TURN_MIN, TURN_MAX)
        else:
            look["wait"] = maxf(0.0, float(look["wait"]) - delta)
            if float(look["wait"]) == 0.0:
                look["facing"] = wanted
                look["wait"] = -1.0
        if _facing_of(holder) != str(look["facing"]):
            _pose(_sprite_of(holder), str(look["facing"]), "stand")
    for id in _looks.keys():
        if not idle.has(id):
            _looks.erase(id)


## Whether `holder` only stands there. Not the Magistrate, who faces the room, nor
## an animal, nor anyone with a motion or a place of their own to keep.
func _stands_idle(holder: Node2D) -> bool:
    for busy in ["walking", "entering", "leaving", "mend", "eating", "dancing", "court", "bed"]:
        if holder.has_meta(busy):
            return false
    var id := str(holder.name)
    var spot: Dictionary = _spot_of.get(id, {})
    if str(spot.get("pose", "stand")) != "stand" or spot.has("do") or _mending(holder) or str(_handoff_now.get("keeper", "")) == id:
        return false
    var c: Node2D = world.placed_npcs.get(id, null)
    if c == null or str(c.get_meta("actor_kind", "")) == "decorative":
        return false
    var spr := _sprite_of(holder)
    return spr != null and str(spr.animation).ends_with("_idle")


## Where someone who stands idle wants to look: at whom they attend to; on open floor
## while the court sits, at the Magistrate; else as their place has them.
func _wanted_facing(holder: Node2D, judge: Node2D) -> String:
    var id := str(holder.name)
    var spot: Dictionary = _spot_of.get(id, {})
    var at: Node2D = _holder(str(_attention[id]["to"])) if _attention.has(id) else null
    if at == null and bool(spot.get("open_floor", false)):
        at = judge
    if at == null:
        return str(spot.get("facing", "south"))
    return str(world.facing_from_vec(at.position - holder.position))


## Who stops work for a line (LLM-1208): whoever the player's is said to (its
## `heard` ids; everyone when there are none), until there has been time to
## answer; the speaker for their own, a moment — or as long again when they are
## talking with the player.
func _heed(speaker: String, heard: Array) -> void:
    if speaker == pc_actor_id and pc_actor_id != "":
        for entry in _hits:
            if str(entry["id"]) != pc_actor_id and (heard.is_empty() or heard.has(str(entry["id"]))):
                _talk_hold[str(entry["id"])] = TALK_HOLD
    elif _holder(speaker) != null:
        _talk_hold[speaker] = TALK_HOLD if _talk_hold.has(speaker) else SPEAK_HOLD


## Everyone seen at work in a room (LLM-1208) — their spot's `do` — works while
## they stand there: not on the move, serving, mending, eating or talking.
## Talking — held for the player's words, or their own line still up over them
## (LLM-1242) — they face the player. The work goes in bouts with pauses, and a
## wiper or sweeper moves along between them (_chore_step).
func _chores(delta: float) -> void:
    for id in _talk_hold.keys():
        _talk_hold[id] = float(_talk_hold[id]) - delta
        if float(_talk_hold[id]) <= 0.0:
            _talk_hold.erase(id)
    var wiped := {}
    for entry in _hits:
        var holder: Node2D = entry["holder"]
        if not is_instance_valid(holder):
            continue
        var id := str(entry["id"])
        var spot: Dictionary = _spot_of.get(id, {})
        var spr := _sprite_of(holder)
        if spr == null or spr.sprite_frames == null or not spot.has("do"):
            _chore_beat.erase(id)
            continue
        # A line stops a step along the work where they are; any other walk
        # goes on.
        if holder.has_meta("chore_step") and (_talk_hold.has(id) or _speaking(holder)):
            _stop_chore_step(holder)
        # A walk, a sale, mending and a meal have motions of their own.
        var busy: bool = holder.has_meta("entering") or holder.has_meta("leaving") \
                or holder.has_meta("mend") or holder.has_meta("eating") or str(_handoff_now.get("keeper", "")) == id
        # Side on, they reach over the table's end, a step along it included.
        if not busy and str(spot["do"]) == "wipe" and str(spot["facing"]) != "south" \
                and (not holder.has_meta("walking") or holder.has_meta("chore_step")):
            wiped[str(spot["piece"])] = holder.position.y - 1.0
        if busy or holder.has_meta("walking"):
            _chore_beat.erase(id)
            continue
        var anim := "%s_%s" % [spot["facing"], spot["do"]]
        var pc := _holder(pc_actor_id) if pc_actor_id != "" else null
        var facing := str(spot["facing"])
        var toward_pc := str(world.facing_from_vec(pc.position - holder.position)) if pc != null else "south"
        if _talk_hold.has(id) or _speaking(holder):
            _chore_beat.erase(id)
            anim = toward_pc + "_idle"
        elif not spr.sprite_frames.has_animation(anim):
            anim = facing + "_idle"
        elif not _chore_beat.has(id) or int(_chore_beat[id]["node"]) != holder.get_instance_id():
            # First seen at it, back to it, or redrawn (at it or at new work):
            # a fresh bout.
            _chore_beat[id] = _new_bout(holder, str(spot["do"]))
        else:
            var beat: Dictionary = _chore_beat[id]
            beat["left"] = float(beat["left"]) - delta
            if float(beat["left"]) <= 0.0 and bool(beat["working"]):
                beat["working"] = false
                beat["left"] = _chore_rng.randf_range(CHORE_PAUSE_MIN, CHORE_PAUSE_MAX)
                beat["glance"] = _chore_rng.randf() < GLANCE_CHANCE
            elif float(beat["left"]) <= 0.0:
                # The pause over: on to the next bit of the work. A step there
                # starts the next bout when it ends (the beat is gone by then).
                _chore_beat.erase(id)
                if _chore_step(holder, spot):
                    continue
                _chore_beat[id] = _new_bout(holder, str(spot["do"]))
            beat = _chore_beat[id]
            if not bool(beat["working"]):
                anim = (toward_pc if bool(beat["glance"]) else facing) + "_idle"
        if spr.animation != anim and spr.sprite_frames.has_animation(anim):
            spr.play(anim)
    _sort_wiped(wiped)


## A table wiped from its end sorts just behind the wiper's feet (LLM-1517), so
## the hand and cloth show over it while the chair and whoever is in front of
## the wiper stay in front. `wiped` is piece id -> that line; every other piece
## goes back to its own.
func _sort_wiped(wiped: Dictionary) -> void:
    for child in _people.get_children():
        if not child.has_meta("of"):
            continue
        var own := float(child.get_meta("sort_y"))
        var line := minf(own, float(wiped.get(child.get_meta("of"), own)))
        if child.position.y != line:
            # The picture stays where it is: the offset takes up the move.
            child.offset.y += (child.position.y - line) * _density()
            child.position.y = line


## A bout of work starting now for `holder`, the node they are drawn as, at
## the work `work` (a stir pokes the fire it is over).
func _new_bout(holder: Node2D, work := "") -> Dictionary:
    if work == "stir":
        _poke_hearth(holder.position)
    return {"working": true, "left": _chore_rng.randf_range(CHORE_BOUT_MIN, CHORE_BOUT_MAX), "glance": false,
        "node": holder.get_instance_id()}


## Whether `holder`'s line is still up over them.
func _speaking(holder: Node2D) -> bool:
    var bubble := holder.get_node_or_null(BUBBLE_NODE)
    return bubble != null and not bubble.is_queued_for_deletion()


## How far either way of its spot the work `spot` moves its worker
## (LLM-1242): a wiper along the counter (facing it) or the table's end (side
## on), a sweeper about the floor. Zero for work done in one place (stirring).
func _chore_reach(spot: Dictionary) -> Vector2:
    if str(spot.get("do", "")) == "wipe":
        return Vector2(CHORE_ROAM_ALONG, 0.0) if str(spot.get("facing", "south")) == "south" else Vector2(0.0, CHORE_ROAM_SIDE)
    if str(spot.get("do", "")) == "sweep":
        return CHORE_ROAM_SWEEP
    return Vector2.ZERO


## Whether `offset` from the work's spot is within its reach.
func _within_reach(spot: Dictionary, offset: Vector2) -> bool:
    var reach := _chore_reach(spot) + Vector2(0.5, 0.5)
    return absf(offset.x) <= reach.x and absf(offset.y) <= reach.y


## After a pause, a step to a new place within the work's reach (LLM-1242): at
## least CHORE_STEP_MIN px from where they stand, no nearer anyone else than
## CHORE_CLEAR (or than they are now), and over floor they may stand on all the
## way (_clear_way). Whether they set off; up to 6 tries, else they stay.
func _chore_step(holder: Node2D, spot: Dictionary) -> bool:
    var reach := _chore_reach(spot)
    if reach == Vector2.ZERO:
        return false
    var home: Vector2 = holder.get_meta("home", holder.position)
    var size := Vector2(room.get("size", Vector2i(128, 112)))
    for _try in 6:
        var to := (home + Vector2(_chore_rng.randf_range(-reach.x, reach.x), _chore_rng.randf_range(-reach.y, reach.y))).round()
        to = to.clamp(Vector2(4.0, 8.0), size - Vector2(4.0, 2.0))
        if to.distance_to(holder.position) < CHORE_STEP_MIN or _crowded(holder, to) or not _clear_way(holder, home, to):
            continue
        holder.set_meta("chore_step", true)
        # Straight there, not round by the keeper's way (_route).
        holder.set_meta("via", [])
        _walk(holder, to, WALK_SPEED, str(spot["facing"]), "stand", func(): holder.remove_meta("chore_step"))
        return true
    return false


## Whether the straight way from `holder` to `to` keeps to floor they may stand
## on — the keeper's squares too for the keeper — or the work's own square (a
## chore's spot may sit at the edge of the counter). A step is short, so every
## square in the box the way spans is checked: stricter than the squares the
## line crosses, and no corner of a blocked one is missed.
func _clear_way(holder: Node2D, home: Vector2, to: Vector2) -> bool:
    var own := InteriorRooms.square_under(home)
    var keeper := holder.has_meta("keeper")
    var low := InteriorRooms.square_under(holder.position.min(to))
    var high := InteriorRooms.square_under(holder.position.max(to))
    for x in range(low.x, high.x + 1):
        for y in range(low.y, high.y + 1):
            var square := Vector2i(x, y)
            if square == own:
                continue
            if not (InteriorRooms.keeper_walkable(room, square) if keeper else InteriorRooms.walkable(room, square)):
                return false
    return true


## A step along the work cut short: they stand where they got to.
func _stop_chore_step(holder: Node2D) -> void:
    if holder.has_meta("walking"):
        (holder.get_meta("walking") as Tween).kill()
    for key in ["walking", "route_left", "via", "chore_step"]:
        holder.remove_meta(key)


## Whether `to` puts `holder` too close to someone else drawn here.
func _crowded(holder: Node2D, to: Vector2) -> bool:
    for h in _hits:
        var other: Node2D = h["holder"]
        if not is_instance_valid(other) or other == holder:
            continue
        if other.position.distance_to(to) < minf(CHORE_CLEAR, other.position.distance_to(holder.position)):
            return true
    return false


## The person under a stage-local point (the nearest one in front wins), or "".
func person_at(local: Vector2) -> String:
    var art := _art_at(local)
    var best := ""
    var best_y := -INF
    for h in _hits:
        var holder: Node2D = h["holder"]
        if not is_instance_valid(holder):
            continue
        # Where they stand now: the keeper bustles, newcomers walk in.
        var r := Rect2(holder.position + HIT_BOX.position, HIT_BOX.size)
        if r.has_point(art) and r.end.y > best_y:
            best = str(h["id"])
            best_y = r.end.y
    return best


func _on_stage_input(event: InputEvent) -> void:
    # The first finger of a pinch also comes as the mouse: while the pinch
    # lasts it is no tap, drag or hover (LLM-1400).
    if not _pinch.is_empty() and (event is InputEventMouseMotion or event is InputEventMouseButton):
        stage.accept_event()
        return
    if event is InputEventMouseMotion:
        if not _press.is_empty():
            # A press that moves far enough (in screen px) is a drag, no tap;
            # on a scrolling stage it pans — from where it was at the press,
            # by the whole way moved, so small steps are not rounded away.
            var moved: Vector2 = event.position - Vector2(_press["at"])
            if not bool(_press["drag"]) and (moved * _stretch).length() >= DRAG_START:
                _press["drag"] = true
                hide_tag()
            if bool(_press["drag"]) and scrolls():
                _view_follow.on = false
                _set_pan(Vector2(_press["pan"]) - moved * _stretch / float(k))
            return
        # A tap's tag runs its time out: a touch screen sends motion with a
        # tap, and may send no motion or exit after it to take a hover down.
        if _tag_left <= 0.0:
            _show_tag(_hover_thing(event.position), 0.0)
    elif event is InputEventMouseButton and event.button_index == MOUSE_BUTTON_LEFT:
        stage.accept_event()
        if event.pressed:
            # Tap, drag or the start of a pinch is known on release.
            _press = {"at": event.position, "pan": _pan, "drag": false}
        elif not _press.is_empty():
            var dragged := bool(_press["drag"])
            _press = {}
            # The release comes here wherever it is; off the stage it is no tap.
            if not dragged and Rect2(Vector2.ZERO, stage.custom_minimum_size).has_point(event.position):
                _tap(event.position)
    elif event is InputEventMouseButton and event.pressed and event.is_command_or_control_pressed() \
            and event.button_index in [MOUSE_BUTTON_WHEEL_UP, MOUSE_BUTTON_WHEEL_DOWN]:
        # Ctrl+wheel zooms (LLM-1400) about the pointer; the plain wheel pans.
        stage.accept_event()
        zoom_to(zoom_steps + (1 if event.button_index == MOUSE_BUTTON_WHEEL_UP else -1), event.position)
    elif event is InputEventMouseButton and event.pressed and scrolls():
        # The wheel scrolls up and down when the room is too tall, else along
        # (a wide room like the smithy); sideways wheels always along.
        var size := Vector2(room.get("size", Vector2i(128, 112)))
        var roll := Vector2(0, WHEEL_STEP) if _view.y < size.y else Vector2(WHEEL_STEP, 0)
        var step := {MOUSE_BUTTON_WHEEL_UP: -roll, MOUSE_BUTTON_WHEEL_DOWN: roll,
            MOUSE_BUTTON_WHEEL_LEFT: Vector2(-WHEEL_STEP, 0), MOUSE_BUTTON_WHEEL_RIGHT: Vector2(WHEEL_STEP, 0)}
        if step.has(event.button_index):
            stage.accept_event()
            hide_tag()
            _view_follow.on = false
            _set_pan(_pan + step[event.button_index])


## A tap shows the tag a while — on a touch screen there is no hover — and a
## tap on a person opens talk. In a room the player's character is drawn in,
## a tap on the floor or a free seat walks them there (floor_tapped).
func _tap(local: Vector2) -> void:
    _dance_ask = {}
    _floor_asked = Vector2i(-1, -1)
    var thing := _other_than_me(thing_at(local))
    _show_tag(_hover_thing(local), TAG_SECONDS)
    if str(thing.get("kind", "")) == "person":
        person_clicked.emit(str(thing["id"]))
    elif thing.is_empty() and not is_stall() and pc_actor_id != "" and _holder(pc_actor_id) != null:
        var art := _art_at(local)
        # A door or the stairs takes them through (LLM-801), the front door out
        # of the building; their own bed, upstairs, puts them to bed. They walk
        # there first (LLM-1226).
        var way := InteriorRooms.way_at(room, art)
        if way != "":
            _way_tap = art
            _walk_there_then(InteriorRooms.way_square(room, way), way)
            return
        if _at_tray(art):
            _way_tap = art
            _walk_there_then(_tray_seat(), TRAY)
            return
        if (room_name != "" or _in_own_home()) and InteriorRooms.bed_at(room, art):
            _after_walk = {}
            _way_tap = art
            if asleep:
                wake_tapped.emit()
            else:
                _walk_there_then(InteriorRooms.bedside(room, art, _held_squares()), "")
            return
        var square := InteriorRooms.square_at(room, art, _held_squares())
        if square != Vector2i(-1, -1):
            _after_walk = {}
            _floor_asked = square
            floor_tapped.emit(square)


## Walk the character to `square`, then go through to `to` — or lie down, for
## "" (LLM-1226). Asleep, the walk wakes them first (the engine's move_inside).
## Already standing there they go at once; a bed with no floor free beside it
## they lie down on from where they are.
func _walk_there_then(square: Vector2i, to: String) -> void:
    _after_walk = {"square": square, "to": to, "left": AFTER_WALK_SECONDS}
    if square == Vector2i(-1, -1):
        # Only a bed lies down from where they are; a way with no square to
        # stand on is not gone through.
        if to == "":
            _go_now()
        else:
            _after_walk = {}
        return
    if not asleep and _standing_on(square):
        _go_now()
        return
    floor_tapped.emit(square)


## The engine would not walk them there (main.gd, a refused move_inside):
## someone stands on the door or the stairs. They stay; the line says why,
## where they tapped, and a tap once the way is clear tries again.
func walk_refused() -> void:
    if _after_walk.is_empty():
        return
    _after_walk = {}
    show_line(WAY_BLOCKED)


## Each frame in a room: once the character's walk has brought them to the
## square, do what waits on it. A walk that never shows (a frame lost) stops
## waiting after AFTER_WALK_SECONDS (_walk_not_seen).
func _walk_then(delta: float) -> void:
    if _after_walk.is_empty():
        return
    _after_walk["left"] = float(_after_walk["left"]) - delta
    if bool(_after_walk.get("opening", false)):
        # Still at the door when it has opened: through it. Moved off it in the
        # meantime: they stay, and the door shuts on its own.
        if float(_after_walk["left"]) <= 0.0:
            if _standing_on(_after_walk["square"]):
                _go_now()
            else:
                _after_walk = {}
        return
    if _standing_on(_after_walk["square"]):
        _go_now()
    elif float(_after_walk["left"]) <= 0.0:
        _walk_not_seen()


## The engine says the player may dance on `square`, which they walk to now.
func ask_dance_at(square: Vector2i) -> void:
    if square == _floor_asked and _music_on():
        _dance_ask = {"square": square, "left": AFTER_WALK_SECONDS}


func _ask_to_dance(delta: float) -> void:
    if not _music_on():
        _dance_ask = {}
    if _dance_ask.is_empty():
        return
    _dance_ask["left"] = float(_dance_ask["left"]) - delta
    if _standing_on(_dance_ask["square"]):
        _dance_ask = {}
        dance_offered.emit()
    elif float(_dance_ask["left"]) <= 0.0:
        _dance_ask = {}


## The walk was not seen to reach the square in time (LLM-1395). When the
## engine has them on it all the same, they go — with no door swung for a
## figure not drawn there. Else they stay, and a line says so, so the player
## knows to tap again.
func _walk_not_seen() -> void:
    var square: Vector2i = _after_walk["square"]
    var me: Variant = world.placed_npcs.get(pc_actor_id, null) if world != null else null
    if is_instance_valid(me) and bool(me.get_meta("inside", false)) \
            and str(me.get_meta("inside_structure_id", "")) == structure_id \
            and str(me.get_meta("room", "")) == room_name and me.has_meta("room_square") \
            and InteriorRooms.square_of(me.get_meta("room_square")) == square:
        _after_walk["opening"] = true
        _go_now()
        return
    _after_walk = {}
    show_line(WALK_NOT_SEEN)


## What a hover or tap at a stage-local point tags: the person or good there,
## else the way (door, stairs) under it. Their own character names them, except
## standing on a way, which it would hide (LLM-1226).
func _hover_thing(local: Vector2) -> Dictionary:
    var thing := thing_at(local)
    var way := _way_tag(local)
    if thing.is_empty() or (_other_than_me(thing).is_empty() and not way.is_empty()):
        return way
    return thing


## A tap or hover on the player's own character is on what is under them —
## the door they stand in, the bed they lie in (LLM-1226). Their own figure
## would otherwise hide the way out and the bed that wakes them.
func _other_than_me(thing: Dictionary) -> Dictionary:
    if pc_actor_id != "" and str(thing.get("kind", "")) == "person" and str(thing.get("id", "")) == pc_actor_id:
        return {}
    return thing


func _go_now() -> void:
    var to := str(_after_walk.get("to", ""))
    # A hall door opens before they step through it (LLM-1227).
    # (The blanket not for one who will be turned away: they would see in.)
    if _swings(to) and not bool(_after_walk.get("opening", false)) \
            and (not _is_blanket(to) or (_lit_behind_blanket() and not _player_behind_blanket())):
        _swing_open(to)
        _after_walk = {"to": to, "square": _after_walk.get("square", Vector2i(-1, -1)),
            "opening": true, "left": HALL_DOOR_SWING}
        return
    _after_walk = {}
    if to == "":
        bed_tapped.emit()
    elif to == TRAY:
        if _tray_lies():
            tray_tapped.emit()
    else:
        room_tapped.emit(to)


## Whether the player's character is drawn standing still on `square`: not
## walking, at the place a person on it is drawn.
func _standing_on(square: Vector2i) -> bool:
    var holder := _holder(pc_actor_id)
    if holder == null or holder.has_meta("walking") or holder.has_meta("bed"):
        return false
    var spot := InteriorRooms.spot_at(room, square)
    if spot.is_empty():
        return false
    return holder.position.distance_to(Vector2(int(spot["x"]), int(spot["y"]))) <= 1.0


## The hall's open doors (LLM-801): a vacant room's stands open, and one
## swings open while someone goes through it (LLM-1227) — the open door over
## the closed one, at its way's tap rect, part of the wall and under the
## pointer on the player's own door. Redraws only the doors.
func _draw_open_doors() -> void:
    for child in _anims.get_children():
        if child.has_meta("hall_door"):
            child.free()
    _draw_near_door()
    _draw_court_door()
    _hang_blanket()
    var open_door := _texture(str(room.get("door_open", ""))) if room.has("door_open") else null
    if open_door == null:
        return
    var at := 0
    for spot in room.get("spots", []):
        var tap = spot.get("tap", null)
        var to := str(spot.get("leads", ""))
        if tap is Rect2 and (vacant_rooms.has(to) or _door_open_left.has(to)):
            var door := Sprite2D.new()
            door.centered = false
            door.texture = open_door
            door.scale = Vector2.ONE / _density()
            door.position = (tap as Rect2).position + Vector2(2, 2)
            door.set_meta("hall_door", to)
            _anims.add_child(door)
            _anims.move_child(door, at)
            at += 1


## Whether the way to `to` is a door of the hall that swings (LLM-1227): one
## with an open picture, off the hall's walkway. Not the stairs.
func _swings(to: String) -> bool:
    if to == "":
        return false
    if room.has("near_door") and str(room.get("door", {}).get("leads", "")) == to:
        return true
    if to == COURT_DOOR:
        return room.has("court_art")
    if _is_blanket(to):
        return true
    if not room.has("door_open"):
        return false
    for spot in room.get("spots", []):
        if str(spot.get("leads", "")) == to and spot.get("tap", null) is Rect2:
            return true
    return false


## Whether the way to `to` is behind the blanket on the Tavern's stage (LLM-1702).
func _is_blanket(to: String) -> bool:
    return to != "" and str(room.get("blanket", {}).get("leads", "")) == to


## Whether somebody of the village is in the room behind the blanket: their candle is lit.
## Not for a player who is still in there, as the engine opens it for nobody then (mayEnterStore).
func _lit_behind_blanket() -> bool:
    var to := str(room.get("blanket", {}).get("leads", ""))
    if to == "" or world == null:
        return false
    return world.placed_npcs.values().any(func(c: Variant) -> bool:
        return is_instance_valid(c) and bool(c.get_meta("inside", false)) and str(c.get_meta("room", "")) == to \
            and str(c.get_meta("inside_structure_id", "")) == structure_id and str(c.get_meta("actor_kind", "")) != "pc")


## Another player is in there: one at a time may be.
func _player_behind_blanket() -> bool:
    var to := str(room.get("blanket", {}).get("leads", ""))
    for id: String in world.placed_npcs:
        var c: Variant = world.placed_npcs[id]
        if id != pc_actor_id and is_instance_valid(c) and bool(c.get_meta("inside", false)) and str(c.get_meta("room", "")) == to \
                and str(c.get_meta("inside_structure_id", "")) == structure_id and str(c.get_meta("actor_kind", "")) == "pc":
            return true
    return false


## The blanket as it hangs now: drawn aside while somebody goes through, and lit from behind.
func _hang_blanket() -> void:
    if _blanket != null and is_instance_valid(_blanket):
        _blanket.hang(_lit_behind_blanket(), _door_open_left.has(str(room.get("blanket", {}).get("leads", ""))))


func _draw_blanket() -> void:
    if _blanket != null and is_instance_valid(_blanket):
        _blanket.free()
    _blanket = null
    if not room.has("blanket"):
        return
    var cloth := _texture(str(room["blanket"]["sheet"]))
    var light := _texture(str(room["blanket"]["light"]))
    if cloth == null or light == null:
        return
    _blanket = StageBlanket.new()
    _blanket.setup(room["blanket"], cloth, light, _density())
    _anims.add_child(_blanket)
    _hang_blanket()


## The game on the table in the store room (LLM-1702): it lies there while somebody of the
## village is in the room, whose it is.
func _draw_tray() -> void:
    _tray = null
    var sheet := _texture(str(room["tray"]["sheet"])) if room.has("tray") else null
    if sheet == null:
        return
    _tray = _piece(sheet, int(room["tray"]["x"]), int(room["tray"]["y"]), int(room["tray"]["sort_y"]))
    _people.add_child(_tray)
    _tray.visible = _tray_lies()


func _tray_lies() -> bool:
    return room.has("tray") and world != null and world.placed_npcs.values().any(func(c: Variant) -> bool:
        return is_instance_valid(c) and bool(c.get_meta("inside", false)) and str(c.get_meta("room", "")) == room_name \
            and str(c.get_meta("inside_structure_id", "")) == structure_id and str(c.get_meta("actor_kind", "")) != "pc")


func _at_tray(art: Vector2) -> bool:
    return room.has("tray") and (room["tray"]["tap"] as Rect2).has_point(art) and _tray_lies()


## Where the player sits at it: where they sit already, else the first free seat.
func _tray_seat() -> Vector2i:
    var held := _held_squares()
    for seat: Vector2i in room["tray"]["seats"]:
        if _standing_on(seat):
            return seat
    for seat: Vector2i in room["tray"]["seats"]:
        if not held.has(seat):
            return seat
    return Vector2i(-1, -1)


## The room's one candle (LLM-1702): a round glow over its flame, under everyone.
func _draw_candle() -> void:
    _candle_glow = null
    if not room.has("candle"):
        return
    var ramp := Gradient.new()
    ramp.set_color(0, Color(1.0, 0.72, 0.36))
    ramp.set_color(1, Color(0, 0, 0))
    var round := GradientTexture2D.new()
    round.gradient = ramp
    round.fill = GradientTexture2D.FILL_RADIAL
    round.fill_from = Vector2(0.5, 0.5)
    round.fill_to = Vector2(1.0, 0.5)
    _candle_glow = Sprite2D.new()
    _candle_glow.texture = round
    _candle_glow.scale = Vector2.ONE * CANDLE_GLOW * 2.0 / round.width
    _candle_glow.position = room["candle"]["flame"]
    var add := CanvasItemMaterial.new()
    add.blend_mode = CanvasItemMaterial.BLEND_MODE_ADD
    _candle_glow.material = add
    _anims.add_child(_candle_glow)


## Each frame in a room with one candle: it flickers, and everybody is as bright as the light
## that reaches them, as tavern_store.py lights the room itself.
func _by_candle() -> void:
    if not room.has("candle"):
        return
    var high := StageBlanket.flame(Time.get_ticks_msec() / 1000.0)
    if _candle_glow != null and is_instance_valid(_candle_glow):
        _candle_glow.modulate.a = CANDLE_GLOW_ALPHA * clampf(high, 0.0, 1.0)
    for holder in _people.get_children():
        var spr := _sprite_of(holder) if not holder.has_meta("piece") else null
        if spr != null:
            var lit := candle_light(room, holder.position) * (1.0 + 0.08 * (high - 0.46))
            # On the whole figure: the clothes are layers over the body.
            spr.modulate = Color(CANDLE_LIGHT.r * lit, CANDLE_LIGHT.g * lit, CANDLE_LIGHT.b * lit) \
                * (RESTING_DIM if holder.has_meta("resting") else Color.WHITE)


## How bright somebody is whose feet are at `feet`, in a room with one candle: about 1 at its
## table, a third in the corners.
static func candle_light(of: Dictionary, feet: Vector2) -> float:
    var size := Vector2(of["size"])
    var off := (feet + Vector2(0, -12) - (of["candle"]["at"] as Vector2)) / size
    return 0.86 * clampf(1.22 - 1.25 * maxf(0.0, Vector2(off.x, off.y * 0.85).length() - 0.06), 0.36, 1.18)


## The hall door to `to` swings open, or stays open HALL_DOOR_HOLD longer. It
## creaks as it opens; a vacant room's door is open already.
func _swing_open(to: String) -> void:
    if not _swings(to):
        return
    var shut: bool
    if _is_near_door(to):
        # The near door swings through its frames (_shut_doors), not at once.
        shut = _near_swing <= 0.0 and _near_hold <= 0.0 and not _keeper_holds_near_door()
        _near_hold = HALL_DOOR_HOLD
    elif to == COURT_DOOR:
        shut = _court_swing <= 0.0 and _court_hold <= 0.0
        _court_hold = HALL_DOOR_HOLD
    else:
        shut = not _door_open_left.has(to) and not vacant_rooms.has(to)
        _door_open_left[to] = HALL_DOOR_HOLD
        if shut:
            _draw_open_doors()
    # Cloth makes no creak.
    if shut and not _is_blanket(to):
        var sound := get_node_or_null("/root/Sound")
        if sound != null and visible:
            sound.play(HALL_DOOR_SOUND)


## Each frame in a room: a swung door shuts once its hold runs out (LLM-1227).
func _shut_doors(delta: float) -> void:
    # Whoever has stopped in a doorway lets its door shut; whoever is still going
    # through comes after them, and holds it open.
    for stopped in [true, false]:
        for holder in _people.get_children():
            if holder.has_meta(THROUGH) and _stopped_leaving(holder) == stopped:
                _go_through(holder, delta)
    _swing_near_door(delta)
    _swing_court_door(delta)
    _swing_flap(delta)
    if _door_open_left.is_empty():
        return
    var shut := false
    for to in _door_open_left.keys():
        _door_open_left[to] = float(_door_open_left[to]) - delta
        if float(_door_open_left[to]) <= 0.0:
            _door_open_left.erase(to)
            shut = true
    if shut:
        _draw_open_doors()


## After a redraw: someone now in this room on the square of the door to the
## room they were in came out of it, and someone who stood on a door's square
## here and is now in the room behind it went in (LLM-1227). Their door swings.
## The engine puts someone coming out on their door's square, and takes
## someone going in from it. A square lost or found without a change of room
## swings nothing.
func _note_doorways() -> void:
    # Who is in this building now: id -> {room, drawn square}.
    var now := {}
    for id in world.placed_npcs:
        var c: Node2D = world.placed_npcs[id]
        if not is_instance_valid(c) or not bool(c.get_meta("inside", false)) \
                or str(c.get_meta("inside_structure_id", "")) != structure_id:
            continue
        var drawn: Dictionary = _spot_of.get(id, {})
        now[id] = {"room": str(c.get_meta("room", "")), "square": drawn.get("square", Vector2i(-1, -1))}
    if _doorway_primed:
        # Someone who was not in the building and is now on its front door's
        # square came in by it; someone who stood on it and is no longer in the
        # building went out by it (LLM-1233). Within the building, a change of
        # room through the door between them (LLM-1227).
        var outside := InteriorRooms.OUTSIDE
        for id in now:
            var here: Dictionary = now[id]
            if not _doorway_seen.has(id):
                if str(here["room"]) == room_name and _door_leading_from(here["square"]) == outside:
                    _swing_open(outside)
                continue
            var was: Dictionary = _doorway_seen[id]
            if str(was["room"]) == str(here["room"]):
                continue
            if str(here["room"]) == room_name and _door_leading_from(here["square"]) == str(was["room"]):
                _swing_open(str(was["room"]))
            elif str(was["room"]) == room_name and _door_leading_from(was["square"]) == str(here["room"]):
                _swing_open(str(here["room"]))
        for id in _doorway_seen:
            var was: Dictionary = _doorway_seen[id]
            if not now.has(id) and str(was["room"]) == room_name and _door_leading_from(was["square"]) == outside:
                _swing_open(outside)
    _doorway_seen = now
    _doorway_primed = true


## The room the door on `square` leads to, "" for none: a hall's doors, or
## the room's own door — the front door out, a guest room's to the hall.
func _door_leading_from(square: Vector2i) -> String:
    var door: Dictionary = room.get("door", {})
    if door.get("square", Vector2i(-1, -1)) == square and str(door.get("leads", "")) != "":
        return str(door["leads"])
    for spot in room.get("spots", []):
        if spot.get("square", Vector2i(-1, -1)) == square and str(spot.get("leads", "")) != "":
            return str(spot["leads"])
    return ""


## Whether `to` is where the room's near-wall door leads (LLM-1233).
func _is_near_door(to: String) -> bool:
    return to != "" and room.has("near_door") and str(room.get("door", {}).get("leads", "")) == to


## The door in the near wall (LLM-1233): its floor shadow and the door, in
## the gap the room's sheet cuts in the wall's beam, centred on the plan's
## door, at the room's bottom edge; the frame for how far open it is. Part of
## the wall, under everyone.
func _draw_near_door() -> void:
    for node in [_near_shade, _near_door]:
        if node != null and is_instance_valid(node):
            node.free()
    _near_door = null
    _near_shade = null
    var door: Dictionary = room.get("door", {})
    if not room.has("near_door") or door.is_empty():
        return
    var art := _texture(str(room["near_door"]))
    if art == null:
        return
    var size: Vector2i = room.get("size", Vector2i(128, 112))
    var at := Vector2(int(door.get("x", 0)) - InteriorRooms.NEAR_DOOR_FRAME.x / 2.0,
        size.y - InteriorRooms.NEAR_DOOR_FRAME.y)
    var shade := _texture(InteriorRooms.NEAR_DOOR_SHADE)
    for pair in [[shade, "_near_shade"], [art, "_near_door"]]:
        if pair[0] == null:
            continue
        var spr := Sprite2D.new()
        spr.centered = false
        spr.texture = pair[0]
        spr.hframes = InteriorRooms.NEAR_DOOR_FRAMES
        spr.scale = Vector2.ONE / _density()
        spr.position = at
        _anims.add_child(spr)
        set(pair[1], spr)
    _near_frame()


## Each frame in a room: the near door swings open while it is held open (by
## someone going through, or by the keeper being in) and shuts after, through
## its frames over HALL_DOOR_SWING seconds.
func _swing_near_door(delta: float) -> void:
    var kept := _keeper_holds_near_door()
    if _near_hold <= 0.0 and _near_swing <= 0.0 and not kept:
        return
    _near_hold = maxf(0.0, _near_hold - delta)
    _near_swing = move_toward(_near_swing, 1.0 if _near_hold > 0.0 or kept else 0.0, delta / HALL_DOOR_SWING)
    _near_frame()


## The bar's flap (LLM-1480): a piece among the people, so the keeper is behind it
## at their place and in front of it on the floor.
func _draw_flap() -> void:
    _flap = null
    var sheet := _texture(str(room["flap_sheet"])) if room.has("flap") else null
    if sheet == null:
        return
    var at: Dictionary = room["flap"]
    _flap = _piece(sheet, int(at["x"]), int(at["y"]), int(at["sort_y"]))
    _flap.hframes = InteriorRooms.FLAP_FRAMES
    _flap.set_meta("flap", true)
    _people.add_child(_flap)
    _flap_frame()


## Each frame in a room: the flap lifts while someone is about to go through it
## or is in it, and drops once they are clear.
func _swing_flap(delta: float) -> void:
    if not room.has("flap"):
        return
    var up := false
    for holder in _people.get_children():
        up = up or _at_flap(holder)
    if up and _flap_swing <= 0.0:
        var sound := get_node_or_null("/root/Sound")
        if sound != null and visible:
            sound.play(FLAP_SOUND)
    _flap_swing = move_toward(_flap_swing, 1.0 if up else 0.0, delta / FLAP_SWING)
    _flap_frame()


## Whether `holder` holds the flap up: the next point of their walk is the way
## through it, or, with it lifted, they are walking clear of it. A step along the
## bar at their work (chore_step) is no way out.
func _at_flap(holder: Node2D) -> bool:
    if not holder.has_meta("walking") or holder.has_meta("chore_step"):
        return false
    var through := _flap_point()
    var left: Array = holder.get_meta("route_left", [])
    if not left.is_empty() and left[0] == through:
        return true
    return _flap_swing > 0.0 and absf(holder.position.x - through.x) < InteriorRooms.SQUARE_PX / 2.0 \
        and holder.position.y > through.y - FLAP_CLEAR.x and holder.position.y < through.y + FLAP_CLEAR.y


func _flap_frame() -> void:
    if _flap != null and is_instance_valid(_flap):
        _flap.frame = clampi(roundi(_flap_swing * (InteriorRooms.FLAP_FRAMES - 1)), 0, InteriorRooms.FLAP_FRAMES - 1)


## The Magistrate's door (LLM-1326), over the shut one the room's sheet has in its
## back wall: part of the wall, under everyone, and shown only while it is open.
func _draw_court_door() -> void:
    if _court_door != null and is_instance_valid(_court_door):
        _court_door.free()
    _court_door = null
    var art: Dictionary = room.get("court_art", {})
    var strip := _texture(str(art.get("door", ""))) if not art.is_empty() else null
    if strip == null:
        return
    _court_door = Sprite2D.new()
    _court_door.centered = false
    _court_door.texture = strip
    _court_door.hframes = InteriorRooms.COURT_DOOR_FRAMES
    _court_door.scale = Vector2.ONE / _density()
    _court_door.position = Vector2(art["door_at"])
    _anims.add_child(_court_door)
    _court_frame()


## Each frame in a room: his door opens while it is held, and shuts after.
func _swing_court_door(delta: float) -> void:
    if _court_hold <= 0.0 and _court_swing <= 0.0:
        return
    _court_hold = maxf(0.0, _court_hold - delta)
    _court_swing = move_toward(_court_swing, 1.0 if _court_hold > 0.0 else 0.0, delta / HALL_DOOR_SWING)
    _court_frame()


func _court_frame() -> void:
    if _court_door == null or not is_instance_valid(_court_door):
        return
    var last := InteriorRooms.COURT_DOOR_FRAMES - 1
    _court_door.frame = clampi(roundi(_court_swing * last), 0, last)
    _court_door.visible = _court_door.frame > 0


## Whether the room's near door is the building's door its keeper holds open
## (building_doors.gd keeper_holds_open: Lewis in his Workshop) (LLM-1293).
func _keeper_holds_near_door() -> bool:
    return room.has("near_door") and world != null and world.building_doors.keeper_holds_open(structure_id)


func _near_frame() -> void:
    var f := clampi(roundi(_near_swing * (InteriorRooms.NEAR_DOOR_FRAMES - 1)), 0, InteriorRooms.NEAR_DOOR_FRAMES - 1)
    for spr in [_near_shade, _near_door]:
        if spr != null and is_instance_valid(spr):
            spr.frame = f


## Whether the player's character stands on the room's door square — just in
## from the village (LLM-1233).
func _pc_on_door() -> bool:
    if world == null or pc_actor_id == "" or not world.placed_npcs.has(pc_actor_id):
        return false
    var c: Node2D = world.placed_npcs[pc_actor_id]
    # In this building and this room: a room square means nothing elsewhere.
    if not is_instance_valid(c) or not bool(c.get_meta("inside", false)) \
            or str(c.get_meta("inside_structure_id", "")) != structure_id or str(c.get_meta("room", "")) != room_name:
        return false
    var square := InteriorRooms.square_of(c.get_meta("room_square") if c.has_meta("room_square") else null)
    return square != Vector2i(-1, -1) and square == room.get("door", {}).get("square", Vector2i(-2, -2))


## The tag a door or the stairs under a stage-local point shows (LLM-1226):
## where it goes. {} for none, and in a stall.
func _way_tag(local: Vector2) -> Dictionary:
    if is_stall():
        return {}
    var art := _art_at(local)
    var text := "A tray with tiles" if _at_tray(art) else way_label(InteriorRooms.way_at(room, art), room_name)
    if text == "":
        return {}
    return {"kind": "line", "text": text, "at": art}


## What a way leading to `to` from the room `from` ("" the common room) says.
static func way_label(to: String, from: String) -> String:
    if to == "":
        return ""
    if to == InteriorRooms.OUTSIDE:
        return "Outside"
    if to == "common":
        return "Back to the Tavern" if from == "store" else "Downstairs"
    if to == "hall":
        return "Upstairs" if from == "" else "To the hall"
    if to == "keeper_quarters":
        return "The keeper's room"
    if to.begins_with("bedroom_"):
        return "Room " + to.trim_prefix("bedroom_")
    return ""



## Whether the room shown is the player's own home — their pitched tent
## (LLM-798): its bed is theirs to sleep in, as their room upstairs at the inn is.
func _in_own_home() -> bool:
    if world == null or pc_actor_id == "" or structure_id == "":
        return false
    var me = world.placed_npcs.get(pc_actor_id, null)
    return me != null and str(me.get_meta("home_structure_id", "")) == structure_id


## A door or stair that would not let them through says why (LLM-801): the
## line shows a while, where they tapped.
func show_line(text: String) -> void:
    if text == "" or not visible:
        return
    _show_tag({"kind": "line", "text": text, "at": _way_tap}, TAG_SECONDS * 1.5)


## The bedrooms nobody has taken (LLM-801): their doors stand open in the hall.
## Redraws the room's furniture only when the list changed.
func set_vacant_rooms(list: Array) -> void:
    var sorted := list.duplicate()
    sorted.sort()
    if sorted == vacant_rooms:
        return
    vacant_rooms = sorted
    if visible and not room.is_empty():
        _draw_anims()


## The bedroom the player holds here (LLM-847): a pointer pulses on its door in
## the hall. Redraws only when it changed.
func set_my_room(room_name_held: String) -> void:
    if room_name_held == my_room:
        return
    my_room = room_name_held
    if visible and not room.is_empty():
        _draw_anims()


## The squares the people drawn in the room stand on, the player's character
## left out — a tap on furniture walks to a free place beside it.
func _held_squares() -> Dictionary:
    var held := {}
    for h in _hits:
        var id := str(h["id"])
        var c: Node2D = world.placed_npcs.get(id, null)
        if id != pc_actor_id and c != null and c.has_meta("room_square"):
            held[InteriorRooms.square_of(c.get_meta("room_square"))] = true
    return held


func _on_stage_mouse_exited() -> void:
    if _tag_left <= 0.0:
        hide_tag()


## What is under `local` (stage coordinates), front to back: {kind: "person",
## id, holder} or {kind: "good", node, item}, or {}. At a stall the customers
## stand in front of the counter goods (and goods being handed over), those
## in front of the keeper and hands, and they in front of the floor piles; in
## a room what lies on the bar and tables is drawn over the people.
func thing_at(local: Vector2) -> Dictionary:
    var art := _art_at(local)
    var layers: Array = [_people, _goods_front, _handoff, _staff, _goods_back] if is_stall() else [_handoff, _people]
    for layer in layers:
        var found := _person_in(layer, art) if layer == _people or layer == _staff else _good_in(layer, art)
        if not found.is_empty():
            return found
    return {}


## The front-most drawn person in `layer` whose hit box holds `art`.
func _person_in(layer: Node2D, art: Vector2) -> Dictionary:
    var best: Dictionary = {}
    var best_y := -INF
    for h in _hits:
        var holder: Node2D = h["holder"]
        if not is_instance_valid(holder) or holder.get_parent() != layer:
            continue
        var r := Rect2(holder.position + HIT_BOX.position, HIT_BOX.size)
        if r.has_point(art) and r.end.y > best_y:
            best = {"kind": "person", "id": str(h["id"]), "holder": holder}
            best_y = r.end.y
    return best


## The front-most good in `layer` whose box holds `art` — the lower part of
## its cell, widened for a good drawn two or more times.
func _good_in(layer: Node2D, art: Vector2) -> Dictionary:
    var children := layer.get_children()
    children.reverse()
    for node in children:
        if not node.has_meta("item") or node.is_queued_for_deletion() or (node as CanvasItem).modulate.a < 0.5:
            continue
        var r := Rect2((node as Node2D).position + GOOD_BOX.position, GOOD_BOX.size)
        var copies := node.get_child_count()
        if copies > 1:
            r.size.x += StallScenes.FEW_STEP.x * (copies - 1)
        if r.has_point(art):
            return {"kind": "good", "node": node, "item": str(node.get_meta("item"))}
    return {}


## Show the tag on `thing` (from thing_at), or hide it for {}; `seconds` > 0
## keeps it up that long (a tap — and a tap on nothing takes a tag down), 0
## while hovered.
func _show_tag(thing: Dictionary, seconds: float) -> void:
    if thing.is_empty():
        if seconds > 0.0 or _tag_left <= 0.0:
            hide_tag()
        return
    var lines := tag_lines(thing)
    if str(lines[0]) == "":
        hide_tag()
        return
    tag_name.text = str(lines[0])
    tag_role.text = str(lines[1])
    tag_role.visible = str(lines[1]) != ""
    # Only a tap opens a good's description; a hover shows its name alone.
    var description := ""
    if seconds > 0.0 and str(thing.get("kind", "")) == "good":
        description = good_description(str(thing["item"]))
    tag_text.text = description
    tag_text.visible = description != ""
    if description != "":
        seconds = INF
    _tag_on = thing
    _tag_left = seconds
    tag.visible = true
    tag.reset_size()
    _place_tag()


func hide_tag() -> void:
    _tag_on = {}
    _tag_left = 0.0
    if tag != null:
        tag.visible = false


## [name, second line]: a person's name and role (a villager's first
## attribute, as the village popup shows it; a player's name alone), or a
## good's name.
func tag_lines(thing: Dictionary) -> Array:
    if str(thing.get("kind", "")) == "good":
        return [good_label(str(thing["item"])), ""]
    if str(thing.get("kind", "")) == "line":
        return [str(thing.get("text", "")), ""]
    var c: Node2D = world.placed_npcs.get(str(thing.get("id", "")), null) if world != null else null
    if c == null:
        return ["", ""]
    var role := ""
    var attrs = c.get_meta("attributes", [])
    if str(c.get_meta("llm_memory_agent", "")) != "" and attrs is Array and not attrs.is_empty():
        var slug := str(attrs[0])
        role = slug.substr(0, 1).to_upper() + slug.substr(1)
    return [str(c.get_meta("display_name", "")), role]


## A good's name: the label the stall's shelf carries, else its kind made
## readable ("fried_meat" → "Fried meat").
func good_label(item: String) -> String:
    for w in _wares:
        if str(w.get("item", "")) == item and str(w.get("display_label", "")) != "":
            return str(w["display_label"])
    var words := item.replace("_", " ")
    return words.substr(0, 1).to_upper() + words.substr(1)


## The first drawing of `item` on the shelf, or null when it is not drawn.
func _good_node(item: String) -> Node2D:
    if item == "":
        return null
    for layer in [_goods_back, _goods_front]:
        for node in layer.get_children():
            if str(node.get_meta("item", "")) == item and not node.is_queued_for_deletion():
                return node
    return null


## A good's description from the stall's shelf (LLM-894), "" when it has none.
func good_description(item: String) -> String:
    for w in _wares:
        if str(w.get("item", "")) == item:
            return str(w.get("description", "")).strip_edges()
    return ""


## Keep the tag over what it is on — a person may be walking — and take a
## tap's tag down when its time is up, or when its person or good is gone.
func _update_tag(delta: float) -> void:
    if _tag_on.is_empty():
        return
    if _tag_left > 0.0:
        _tag_left -= delta
        if _tag_left <= 0.0:
            hide_tag()
            return
    _place_tag()


## Put the tag centred above its person's head or its good, inside the window.
func _place_tag() -> void:
    var anchor: Vector2
    if str(_tag_on.get("kind", "")) == "person":
        var holder := _holder(str(_tag_on["id"]))
        if holder == null:
            hide_tag()
            return
        _tag_on["holder"] = holder
        anchor = holder.position + Vector2(0, HIT_BOX.position.y - 2)
    elif str(_tag_on.get("kind", "")) == "line":
        anchor = _tag_on.get("at", Vector2.ZERO)
    else:
        # Untyped first: a typed variable refuses a freed instance.
        var held = _tag_on.get("node", null)
        var node: Node2D = null
        if is_instance_valid(held) and not held.is_queued_for_deletion():
            node = held
        if node == null:
            # The shelf is redrawn on every wares read: a tag on a good still
            # sold moves to its new drawing, so an open description stays.
            node = _good_node(str(_tag_on.get("item", "")))
            if node == null:
                hide_tag()
                return
            _tag_on["node"] = node
        anchor = node.position + Vector2(GOOD_BOX.size.x / 2.0, GOOD_BOX.position.y - 2)
    # Canvas coordinates throughout: the scene's point, the clamp to the
    # screen, and the tag's own global position.
    var at: Vector2 = _scene.get_global_transform() * anchor
    var size := tag.size
    var view := get_viewport().get_visible_rect().size if is_inside_tree() else Vector2(1e6, 1e6)
    tag.global_position = Vector2(clampf(at.x - size.x / 2.0, 4.0, maxf(4.0, view.x - size.x - 4.0)),
        clampf(at.y - size.y, 4.0, maxf(4.0, view.y - size.y - 4.0)))


## A tap or click on the dimmed village around the window leaves (LLM-1392):
## dismiss() closes a stall's window, and walks the player out of a room's
## building as its front door does. Asleep, the walk wakes them first (the
## engine's pc/move); from a room upstairs it takes them down and out, as the
## window's × did (LLM-787). Known on release: a press that moves DRAG_START
## on the way is no tap, nor is one that goes down or comes up on the top
## bar's strip (the bar is over the backdrop) or comes up on the
## window. The click is taken either way, so it does not reach the village
## under the window. Esc closes a stall's window alone.
func _on_backdrop_input(event: InputEvent) -> void:
    if event is InputEventMouseMotion and _backdrop_press != Vector2.INF:
        if ((event.position - _backdrop_press) * _stretch).length() >= DRAG_START:
            _backdrop_press = Vector2.INF
    elif event is InputEventMouseButton and event.button_index == MOUSE_BUTTON_LEFT:
        if event.pressed:
            _backdrop_press = event.position if event.position.y >= top_bar_height() else Vector2.INF
        elif _backdrop_press != Vector2.INF:
            var moved: Vector2 = event.position - _backdrop_press
            _backdrop_press = Vector2.INF
            if (moved * _stretch).length() < DRAG_START and event.position.y >= top_bar_height() \
                    and not sheet.get_global_rect().has_point(event.position):
                dismiss()
        get_viewport().set_input_as_handled()


## Two fingers on the screen pinch the room (LLM-1400): whole steps of zoom
## about the point between them. Godot's web build sends a pinch as two
## InputEventScreenDrag streams, never as InputEventMagnifyGesture, so the
## window follows the fingers itself, as camera.gd does for the village
## (LLM-704). In _input, so every finger is counted whatever is under it.
func _input(event: InputEvent) -> void:
    if event is InputEventScreenTouch:
        if event.pressed:
            _touches[event.index] = event.position
        else:
            _touches.erase(event.index)
            # Once a finger of it lifts, the pinch zooms no more: another
            # finger's span is not measured from its start. It still holds
            # off taps until the last finger lifts.
            if not _pinch.is_empty():
                _pinch["over"] = true
        if _touches.is_empty():
            _pinch = {}
        elif _touches.size() >= 2 and _pinch.is_empty() and visible:
            _pinch = {"k": k, "span": _touch_span()}
            # The first finger's press is no tap or drag now.
            _press = {}
            hide_tag()
    elif event is InputEventScreenDrag and _touches.has(event.index):
        _touches[event.index] = event.position
        if not _pinch.is_empty() and not _pinch.has("over") and _touches.size() >= 2 and visible:
            var to := pinch_scale(int(_pinch["k"]), float(_pinch["span"]), _touch_span())
            if to != k:
                zoom_to(to - _fit_k, _touch_centre() - stage.global_position)
            get_viewport().set_input_as_handled()


## Between the first two fingers down: the distance, and the point halfway.
func _touch_span() -> float:
    var points: Array = _touches.values()
    return (points[0] as Vector2).distance_to(points[1]) if points.size() >= 2 else 0.0


func _touch_centre() -> Vector2:
    var points: Array = _touches.values()
    return ((points[0] as Vector2) + (points[1] as Vector2)) / 2.0


func _unhandled_input(event: InputEvent) -> void:
    if visible and is_stall() and event.is_action_pressed("ui_cancel"):
        dismiss()
        get_viewport().set_input_as_handled()


## Put the room's pictures on: the backdrop, the counter (a stall's, or a
## room's desk) and the animated pieces (the goods redraw from their own
## sheet). A picture still downloading leaves its layer blank until it lands.
func _apply_textures() -> void:
    _background.texture = _texture(str(room.get("sheet", "")))
    _daylight.texture = _texture(str(room.get("daylight", ""))) if room.has("daylight") else null
    _light_windows(0.0)
    var bellows: Dictionary = room.get("bellows_art", {})
    _bellows_art.texture = _texture(str(bellows.get("sheet", "")))
    _bellows_art.position = Vector2(int(bellows.get("x", 0)), int(bellows.get("y", 0)))
    _side_door.texture = _texture(str(room.get("door_art", "")))
    _flames.texture = _texture(str(room.get("flames", {}).get("sheet", "")))
    var work_sheet := _texture(str(room.get("work", {}).get("sheet", "")))
    _fire_tongs.texture = work_sheet
    (_held.get_node("Tongs") as Sprite2D).texture = work_sheet
    _side_door.position = Vector2(room.get("size", Vector2i.ZERO).x - StallScenes.DOORWAY["frame"].x, 0)
    _counter.texture = _texture(str(room.get("counter", ""))) if room.has("counter") else null
    var shrink := Vector2.ONE / _density()
    for spr in [_background, _daylight, _bellows_art, _side_door, _counter, _flames, _fire_tongs, _held.get_node("Tongs")]:
        spr.scale = shrink
    _draw_anims()


## How many art pixels a room's sheets have per room pixel (LLM-969): 1 for
## the pack rooms, 2 for the painted ones (twice the detail at the same
## size). Everything about the room — its size, pieces, covers, anims, spots
## and floor plan — stays in room pixels; only the room's own sheets are
## denser, so each sprite cut from one is drawn at 1/density, its region and
## its offset (in the sheet's pixels) times density.
func _density() -> int:
    return maxi(1, int(room.get("density", 1)))


## A room's furniture (`pieces`, cut from its `pieces_sheet`) and animated
## pieces (`anims`), once their pictures have landed. A piece goes in the
## people's layer, sorted by its `sort_y` — the line where it stands — so
## someone behind the bar is drawn under it and someone in front over it
## (LLM-767): the sprite sits at (x, sort_y) and its picture is offset up to
## its top. An anim with a `sort_y` is such a piece; one without (the fire in
## the fireplace) is part of the wall, drawn under everyone.
func _draw_anims() -> void:
    for child in _anims.get_children():
        child.free()
    for child in _people.get_children():
        if child.has_meta("piece"):
            child.free()
    var sheet := _texture(str(room.get("pieces_sheet", "")))
    if sheet != null:
        for p in room.get("pieces", []):
            var spr := _piece(sheet, int(p.get("x", 0)), int(p.get("y", 0)), int(p.get("sort_y", 0)))
            spr.region_enabled = true
            spr.region_rect = _sheet_rect(int(p.get("x", 0)), int(p.get("y", 0)), int(p.get("w", 0)), int(p.get("h", 0)))
            if p.has("when"):
                spr.set_meta("when", p["when"])
            if p.has("piece"):
                spr.set_meta("of", str(p["piece"]))
                spr.set_meta("sort_y", int(p.get("sort_y", 0)))
            _people.add_child(spr)
    _draw_flap()
    _draw_tapped_keg()
    _draw_court_pieces()
    _set_for_occasion()
    _draw_seats()
    # Sleepers drawn before the sheet landed get their covers now.
    for child in _people.get_children():
        if child.has_meta("bed"):
            _tuck_in(child)
    _draw_blanket()
    _draw_tray()
    _draw_candle()
    _draw_open_doors()
    # The player's own room (LLM-847): a pointer on its door (LLM-855), its tip
    # at the door's middle, so a guest finds it among the shut doors. Only a
    # hall's doors lead to a bedroom, so it shows nowhere else.
    if my_room != "":
        for spot in room.get("spots", []):
            var tap = spot.get("tap", null)
            if tap is Rect2 and str(spot.get("leads", "")) == my_room:
                _anims.add_child(Pointer.on(tap as Rect2))
    for anim in room.get("anims", []):
        var strip := _texture(str(anim.get("sheet", "")))
        if strip == null:
            continue
        if str(anim.get("kind", "")) == "fire":
            var fire := HearthFire.new()
            fire.setup(strip, anim, _density(), Rect2(Vector2.ZERO, Vector2(room.get("size", Vector2i(128, 112)))))
            _anims.add_child(fire)
            continue
        var sorted: bool = anim.has("sort_y")
        var spr := _piece(strip, int(anim.get("x", 0)), int(anim.get("y", 0)), int(anim.get("sort_y", anim.get("y", 0))))
        if not sorted:
            spr.remove_meta("piece")
        var frames := maxi(1, int(anim.get("frames", 1)))
        # A long one lies in rows ("across"): some phones hold no picture wider than 4096.
        spr.hframes = int(anim.get("across", frames))
        spr.vframes = ceili(frames / float(spr.hframes))
        spr.set_meta("frames", frames)
        if anim.has("kegs_each"):
            spr.set_meta("kegs_each", int(anim["kegs_each"]))     # it shows how many, and does not move
            spr.frame = _keg_frame(spr)
        else:
            spr.set_meta("fps", float(anim.get("fps", 6.0)))
        # The cider press (LLM-1561) moves only as somebody works it.
        if anim.has("worked_at"):
            spr.set_meta("worked_at", str(anim["worked_at"]))
            spr.set_meta("hold", anim.get("hold", []))
            spr.frame = _worked_frame.get(str(anim["worked_at"]), 0)
        # The Mill's gearing (LLM-1258) turns with the wheel outside, not on
        # its own clock.
        if anim.has("turns_with"):
            spr.set_meta("turns_with", str(anim["turns_with"]))
        (_people if sorted else _anims).add_child(spr)
    _animate(0.0)


## The court's pieces of the room with a sheet of their own: the rail of the
## pulpit's stair (LLM-1534), and the front of the pulpit with the court's papers
## on it (LLM-1326; _set_for_occasion shows it).
func _draw_court_pieces() -> void:
    var art: Dictionary = room.get("court_art", {})
    for piece in ["rail", "papers"]:
        var sheet := _texture(str(art.get(piece, ""))) if not art.is_empty() else null
        if sheet == null:
            continue
        var at: Vector2i = art[piece + "_at"]
        var spr := _piece(sheet, at.x, at.y, int(art[piece + "_sort"]))
        if piece == "papers":
            spr.set_meta("when", "court")
        _people.add_child(spr)


## The room's chairs and benches (InteriorRooms `seats`): what is behind the
## sitter sorts just above their feet, what is in front of them just below.
func _draw_seats() -> void:
    var sheet := _texture(InteriorRooms.SEATS_SHEET) if room.has("seats") else null
    if sheet == null:
        return
    for seat in room["seats"]:
        # A chair is drawn at its station (LLM-1385): none until the plan lands.
        if not seat.has("x"):
            continue
        var art: Dictionary = InteriorRooms.SEATS[seat["kind"]]
        var feet := Vector2(int(seat["x"]), int(seat["y"]))
        for i in 2:
            var spr := Sprite2D.new()
            spr.centered = false
            spr.texture = sheet
            spr.region_enabled = true
            spr.region_rect = Rect2(art["rect"].position + Vector2(art["rect"].size.x * i, 0), art["rect"].size)
            spr.flip_h = bool(seat.get("west", false))
            spr.scale = Vector2.ONE / InteriorRooms.SEATS_DENSITY
            var sort := Vector2(0, -1 if i == 0 else 1)
            spr.position = feet + sort
            spr.offset = art["offset"] - sort * InteriorRooms.SEATS_DENSITY
            spr.set_meta("piece", true)
            spr.set_meta("seat", true)
            # A near bench's front is over a sitter lifted over a dish (_eat);
            # a far one's is behind its table.
            spr.z_index = i if seat["kind"] == "bench" and not seat.has("far") else 0
            _people.add_child(spr)


## A sleeper lies in their bed (LLM-782): the bed's cover — `covers` on the
## pieces sheet, by the bed's id (holder meta `bed`) — is drawn again over
## them, so only their head shows on the pillow. Again when the sheet lands
## (_draw_anims); nothing until then.
func _tuck_in(holder: Node2D) -> void:
    var old := holder.get_node_or_null("Cover")
    if old != null:
        old.free()
    var rect: Dictionary = room.get("covers", {}).get(str(holder.get_meta("bed")), {})
    var sheet := _texture(str(room.get("pieces_sheet", "")))
    if rect.is_empty() or sheet == null:
        return
    var cover := Sprite2D.new()
    cover.name = "Cover"
    cover.centered = false
    cover.texture = sheet
    cover.region_enabled = true
    cover.region_rect = _sheet_rect(int(rect["x"]), int(rect["y"]), int(rect["w"]), int(rect["h"]))
    cover.scale = Vector2.ONE / _density()
    cover.position = Vector2(int(rect["x"]), int(rect["y"])) - (holder.get_meta("home") as Vector2)
    holder.add_child(cover)


## A picture from one of the room's sheets whose top-left is at (x, y) in
## room pixels, placed at (x, sort_y) for sorting; drawn at the room's
## density (the offset is in the sheet's own pixels, so it is scaled up as
## the sprite is scaled down).
func _piece(texture: Texture2D, x: int, y: int, sort_y: int) -> Sprite2D:
    var d := _density()
    var spr := Sprite2D.new()
    spr.centered = false
    spr.texture = texture
    spr.position = Vector2(x, sort_y)
    spr.offset = Vector2(0, (y - sort_y) * d)
    spr.scale = Vector2.ONE / d
    spr.set_meta("piece", true)
    return spr


## A rect given in room pixels, in the room's sheet pixels.
func _sheet_rect(x: int, y: int, w: int, h: int) -> Rect2:
    var d := _density()
    return Rect2(x * d, y * d, w * d, h * d)


func _animate(delta: float) -> void:
    _anim_time += delta
    for spr in _anims.get_children() + _people.get_children():
        if spr.has_meta("turns_with"):
            spr.frame = world.building_doors.wheel_step(structure_id, spr.hframes) if world != null else 0
        elif spr.has_meta("worked_at"):
            _run_worked(spr, delta)
        elif spr.has_meta("fps"):
            spr.frame = int(_anim_time * float(spr.get_meta("fps"))) % int(spr.get_meta("frames", spr.hframes))


## A piece that moves as somebody works it (its "worked_at" is the plan's chore): it
## goes on while they are at the motion and stands while they pause, talk or are away.
## "hold" says where the thing in their hands is on each frame, room px from the first:
## the worker goes with it.
func _run_worked(spr: Sprite2D, delta: float) -> void:
    var chore := str(spr.get_meta("worked_at"))
    for entry in _hits:
        var holder: Node2D = entry["holder"]
        var spot: Dictionary = _spot_of.get(str(entry["id"]), {})
        if not is_instance_valid(holder) or str(holder.get_meta("chore", "")) != chore:
            continue
        var who := _sprite_of(holder)
        if who == null:
            continue
        if not who.has_meta("hold_base"):
            who.set_meta("hold_base", who.position)
        var working: bool = String(who.animation) == "%s_%s" % [spot.get("facing", ""), spot.get("do", "")] and not holder.has_meta("walking")
        if working:
            var frames := int(spr.get_meta("frames"))
            _worked_time[chore] = fposmod(float(_worked_time.get(chore, 0.0)) + delta, frames / float(spr.get_meta("fps")))
            spr.frame = mini(int(float(_worked_time[chore]) * float(spr.get_meta("fps"))), frames - 1)
            _worked_frame[chore] = spr.frame
        var hold: Array = spr.get_meta("hold", [])
        who.position = (who.get_meta("hold_base") as Vector2) + (hold[spr.frame] if working and spr.frame < hold.size() else Vector2.ZERO)
        return

## The kegs that stand here (pc/stall `kegs`), on the rack's own frame for so many: one
## drawn for each "kegs_each", and one as soon as there is any.
func _set_kegs(kegs: int) -> void:
    _kegs = kegs
    for spr in _people.get_children():
        if spr is Sprite2D and spr.has_meta("kegs_each"):
            spr.frame = _keg_frame(spr)


func _keg_frame(spr: Sprite2D) -> int:
    return clampi(ceili(_kegs / float(spr.get_meta("kegs_each"))), 0, int(spr.get_meta("frames")) - 1)

var _kegs := 0

## The keg that cider is drawn from here (pc/stall `tapped`): "full" while there is cider,
## "empty" when it has run out and only the stand is left, "" where none is tapped.
func _set_tapped(tapped: String) -> void:
    if tapped == _tapped:
        return
    _tapped = tapped
    _draw_tapped_keg()


func _draw_tapped_keg() -> void:
    if _tapped_keg != null and is_instance_valid(_tapped_keg):
        _tapped_keg.free()
    _tapped_keg = null
    var at: Dictionary = StallScenes.TAPPED_KEG if is_stall() else room.get("tapped_keg", {})
    var sheet := _texture(InteriorRooms.TAPPED_KEG) if _tapped != "" and not at.is_empty() else null
    if sheet == null:
        return
    _tapped_keg = _piece(sheet, int(at["x"]), int(at["y"]), int(at["sort_y"]))
    _tapped_keg.name = "TappedKeg"
    _tapped_keg.hframes = 2
    _tapped_keg.frame = 0 if _tapped == "full" else 1
    _people.add_child(_tapped_keg)

var _tapped := ""
var _tapped_keg: Sprite2D = null
## chore id -> how far its piece is, kept when the room is drawn again.
var _worked_time := {}
var _worked_frame := {}


## The room's hearth fires (HearthFire, LLM-1262) run on, lit by the day in
## the windows and kept by the hearth's own fire: the building's
## hearth_lit_until (object_hearth_changed) on the engine clock. While the
## building is not placed, or placed without that meta yet, its hearth is not
## known (-1), not out: finding it again with the same time is no stoke.
func _tend_hearths(delta: float) -> void:
    var lit_until := -1.0
    var now := 0.0
    if world != null:
        var node = world.placed_objects.get(structure_id, null)
        if node != null and is_instance_valid(node):
            lit_until = float(node.get_meta("hearth_lit_until", -1.0))
        if world.has_method("engine_now_unix"):
            now = world.engine_now_unix()
    var daylight := _daylight.modulate.a if _daylight != null and _daylight.texture != null else 0.0
    # A home's fire is kept by its villagers: with none of them in, it is out
    # (LLM-1277), a player alone in the room or not. Without wood it is out too
    # (LLM-1581).
    var home := _is_home()
    var out: bool = home and world != null and world.has_method("villager_home") \
            and (not world.villager_home(structure_id) or world.has_method("home_fire_out") and world.home_fire_out(structure_id))
    for fire in _hearths():
        # The Meeting House's fire is out while it has no wood (LLM-1580). When its hearth
        # is not known just now, the time last seen counts.
        if room.get("fire_goes_out", false):
            var until: float = fire.last_known(lit_until)
            out = until <= 0.0 or (now > 0.0 and now >= until)
        fire.fed = not home
        fire.put_out(out)
        fire.tick(delta, daylight, lit_until, now)


## Whether the room open is a home's: its plan is a house type's (it lists the
## house types it is for), not one building's own.
func _is_home() -> bool:
    var plan: Dictionary = Catalog.room_plan(structure_id, room_name)
    return not (plan.get("assets", []) as Array).is_empty()


## The hearth fires drawn in the room.
func _hearths() -> Array:
    var out := []
    if _anims == null:
        return out
    for child in _anims.get_children():
        if child is HearthFire:
            out.append(child)
    return out


## Someone set to work at `at` (room px) over a fire — stirring the pot hung
## in it — pokes it: the nearest hearth fire within POKE_REACH flares a
## little.
func _poke_hearth(at: Vector2) -> void:
    var nearest: HearthFire = null
    for fire in _hearths():
        if fire.coals().distance_to(at) <= POKE_REACH and (nearest == null or fire.coals().distance_to(at) < nearest.coals().distance_to(at)):
            nearest = fire
    if nearest != null:
        nearest.poke()


## The goods on the stall's shelf changed (or their sheet arrived): lay them
## out again. Each is a cell of the goods sheet — a pile on the floor, or one
## or two of the good on the counter (StallScenes.lay_out).
func set_wares(wares: Array) -> void:
    _wares = wares
    _draw_goods()


func _draw_goods() -> void:
    for layer in [_goods_back, _goods_front]:
        for child in layer.get_children():
            child.free()
    if not is_stall():
        return
    var sheet := _texture(StallScenes.GOODS_SHEET)
    if sheet == null:
        return
    for slot in StallScenes.lay_out(_wares, room, _tapped != ""):
        var cell := AtlasTexture.new()
        cell.atlas = sheet
        cell.region = StallScenes.cell_rect(int(slot["cell"]))
        var layer: Node2D = _goods_back if int(slot["cell"]) % 2 == 1 else _goods_front
        for i in int(slot["count"]):
            var spr := Sprite2D.new()
            spr.centered = false
            spr.texture = cell
            spr.scale = Vector2.ONE / StallScenes.GOODS_DENSITY
            spr.position = Vector2(slot["at"] + StallScenes.FEW_STEP * i)
            spr.name = "%s_%d" % [slot["item"], i]
            spr.set_meta("item", str(slot["item"]))
            layer.add_child(spr)


## A sale settled (the world's pay_resolved, LLM-756). Over a stall's counter
## it is handed across, one handoff at a time (queued in _handoffs): when the
## one tending the stall sells, they walk along the counter to the buyer, set
## the good down in front of them when they get there, and after a moment it
## goes to the buyer; when they buy from someone at the counter, the good lies
## in front of the seller until they come and take it up. Only goods that can
## be drawn: a goods picture, or for a sale anything on the shelf (a service
## has neither). Trades between customers, and offers that fell through, pass
## the counter by. The shelf is re-read at once.
##
## A room with a bar (the Tavern, LLM-757) hands a sale across its bar the
## same way: the keeper steps to the bar's front and sets the good down, and
## it is served — a good eaten here (consume_now) to the table in front of a
## seated buyer, where it stays until they are done and the keeper clears it
## (LLM-758); anything else toward the buyer, standing, seated or the player's
## character at the door. A good the keeper buys lies on the bar until they
## take it. A sale that names who gets it (consumer_ids: someone paid for
## another, or for a few) goes to each of them, not to the one who paid
## (LLM-1520). A good that is still to be made (still_to_come) is not drawn.
func on_pay_resolved(data: Dictionary) -> void:
    if not visible or not (is_stall() or room.has("bar")) or str(data.get("terminal_state", "")) != "accepted":
        return
    if bool(data.get("still_to_come", false)):
        return
    var keeper := _tending()
    if keeper == null:
        return
    var keeper_id := str(keeper.name)
    var selling := str(data.get("seller_id", "")) == keeper_id
    if not selling and str(data.get("buyer_id", "")) != keeper_id:
        return
    # A bundle (several goods taken on one quote, LLM-770) names its goods in
    # `lines`, with no single item; they change hands together.
    var lines: Array = []
    var bundle = data.get("lines", null)
    if bundle is Array and not bundle.is_empty():
        for line in bundle:
            if line is Dictionary:
                lines.append({"item": str(line.get("item", "")), "qty": int(line.get("qty", 1))})
    else:
        lines.append({"item": str(data.get("item", "")), "qty": int(data.get("qty", 1))})
    lines = lines.filter(func(line): return StallScenes.GOODS.has(line["item"]) or (selling and _on_shelf(line["item"])))
    if lines.is_empty():
        return
    if is_stall():
        _request_wares(true)
    # With the goods sheet still downloading the sale waits in line; its
    # arrival starts it (_on_texture_arrived, LLM-772).
    var others: Array = [str(data.get("seller_id", ""))]
    if selling:
        others = [str(data.get("buyer_id", ""))]
        var receivers = data.get("consumer_ids", null)
        if receivers is Array and not receivers.is_empty():
            others = receivers
    for other in others:
        _handoffs.append({"item": str(lines[0]["item"]) if lines.size() == 1 else "", "qty": int(lines[0]["qty"]),
            "lines": lines, "selling": selling, "other": str(other),
            "eaten": bool(data.get("consume_now", false))})
    if _handoff_now.is_empty():
        _next_handoff()


## Start the next handoff in line; with none left the keeper bustles again.
func _next_handoff() -> void:
    _handoff_now = {}
    if _handoffs.is_empty() or not visible:
        _bustle_left = _bustle_rng.randf_range(BUSTLE_MIN, BUSTLE_MAX)
        return
    # A sale needs the goods sheet to be drawn: it stays in line until the
    # sheet arrives (LLM-772). Clearing a dish already drawn does not.
    if not (_handoffs.front() as Dictionary).has("clear") and _texture(StallScenes.GOODS_SHEET) == null:
        return
    var h: Dictionary = _handoffs.pop_front()
    var keeper := _serving_keeper()
    if h.has("clear"):
        if not is_instance_valid(h["clear"]):
            _next_handoff()
            return
        h["good"] = h["clear"]
        h["stop"] = _spot_point(room.get("reach", room["keeper"]))
        h["facing"] = str(room["keeper"].get("facing", "south"))
        # With a way out from behind the counter the keeper walks to the
        # table for it (LLM-769); one on the bar is taken back across it.
        var fetch := _waiter_stand(_cell_bottom((h["good"] as Node2D).position)) \
            if keeper != null and not (h["good"] as Node2D).has_meta("at_bar") else {}
        if not fetch.is_empty():
            h["stop"] = fetch["stand"]
            h["facing"] = fetch["facing"]
            h["fetch"] = true
        h["keeper"] = str(keeper.name) if keeper != null else ""
        h["arrived"] = false
        _handoff_now = h
        _handoff_walk()
        return
    var at: Vector2
    if is_stall():
        # Where along the counter: in front of the other party, or the middle
        # when they are not drawn.
        var size: Vector2i = room.get("size", StallScenes.SIZE)
        var x := float(room["keeper"].get("x", size.x / 2.0))
        var customer := _people.get_node_or_null(NodePath(str(h["other"]))) as Node2D
        if customer != null:
            x = clampf(customer.position.x, float(room.get("counter_from", 0)) + 10.0, size.x - 10.0)
        at = Vector2(roundf(x), StallScenes.COUNTER_Y)
        h["stop"] = Vector2(at.x, (keeper.get_meta("home") as Vector2).y if keeper != null else 0.0)
        h["facing"] = "south"
    else:
        at = _spot_point(room["bar"])
        h["stop"] = _spot_point(room.get("reach", room["keeper"]))
        h["facing"] = str(room["keeper"].get("facing", "south"))
        h["serve"] = _serve_to(str(h["other"]), at, bool(h["eaten"]))
    h["keeper"] = str(keeper.name) if keeper != null else ""
    var good := _handoff_goods(h.get("lines", [{"item": h["item"], "qty": h["qty"]}]), at)
    if good == null:
        _next_handoff()
        return
    # A good the keeper buys lies there from the start; one they sell
    # appears when they set it down.
    good.modulate.a = 0.0 if bool(h["selling"]) else 1.0
    h["good"] = good
    h["arrived"] = false
    _handoff_now = h
    _handoff_walk()


## A spot's {x, y} as a point.
func _spot_point(spot: Dictionary) -> Vector2:
    return Vector2(int(spot.get("x", 0)), int(spot.get("y", 0)))


## Where a sale on a room's bar is served to `buyer` (the good's bottom
## middle), and whether it stays there: the table in front of a seated buyer
## when it is `eaten` here (it stays); otherwise most of the way toward the
## buyer, standing, seated or the player's character at the door (it fades as
## it goes). {} for a buyer not drawn: it stays on the bar a moment and goes.
func _serve_to(buyer: String, bar: Vector2, eaten: bool) -> Dictionary:
    var spot: Dictionary = _spot_of.get(buyer, {})
    if spot.is_empty():
        return {}
    if eaten and spot.has("serve"):
        return {"to": _spot_point(spot["serve"]), "stay": true}
    var person := _spot_point(spot) + Vector2(0, -6)
    return {"to": bar.lerp(person, 0.6).round(), "stay": false}


## The good for a handoff: its goods picture, one of it or two for more,
## standing at `at` (its bottom middle) — hidden until it is shown. Null
## without the goods sheet.
func _handoff_good(item: String, qty: int, at: Vector2) -> Node2D:
    var good := _good_picture(item, qty)
    if good == null:
        return null
    good.position = _cell_at(at)
    _handoff.add_child(good)
    return good


## The goods of one handoff (`lines`: [{item, qty}]) standing at `at`: one
## good as _handoff_good; a bundle's (LLM-770) side by side, BUNDLE_STEP art px
## apart, in one node (meta `lines`) that moves as one, each good its own child
## — on a table they become a dish each (_on_table). Null without the sheet.
func _handoff_goods(lines: Array, at: Vector2) -> Node2D:
    if lines.size() == 1:
        return _handoff_good(str(lines[0]["item"]), int(lines[0]["qty"]), at)
    if _texture(StallScenes.GOODS_SHEET) == null:
        return null
    var group := Node2D.new()
    group.name = "handoff_bundle"
    group.set_meta("lines", true)
    group.position = _cell_at(at)
    for i in lines.size():
        var good := _good_picture(str(lines[i]["item"]), int(lines[i]["qty"]))
        good.position = Vector2(roundf((i - (lines.size() - 1) / 2.0) * BUNDLE_STEP), 0)
        group.add_child(good)
    _handoff.add_child(group)
    return group


## A good's picture — one of it, or two for more — as a node not yet placed.
## Null without the goods sheet.
func _good_picture(item: String, qty: int) -> Node2D:
    var sheet := _texture(StallScenes.GOODS_SHEET)
    if sheet == null:
        return null
    var good := Node2D.new()
    good.name = "handoff_" + item
    good.set_meta("item", item)
    var cell := AtlasTexture.new()
    cell.atlas = sheet
    cell.region = StallScenes.cell_rect(2 * StallScenes.goods_index(item))
    for i in (1 if qty <= 1 else 2):
        var spr := Sprite2D.new()
        spr.centered = false
        spr.texture = cell
        spr.scale = Vector2.ONE / StallScenes.GOODS_DENSITY
        spr.position = Vector2(StallScenes.FEW_STEP * i)
        good.add_child(spr)
    return good


## Send the keeper along the counter to the handoff in hand; there (at once
## when nobody is behind the counter) the good changes hands. A redraw of the
## keeper calls this again, so the walk resumes from where they had got to.
func _handoff_walk() -> void:
    var keeper := _serving_keeper()
    if keeper == null:
        _handoff_arrived()
        return
    if keeper.has_meta("walking"):
        (keeper.get_meta("walking") as Tween).kill()
        keeper.remove_meta("walking")
    # A sale calls them from the forge work, or the way there.
    _leave_work(keeper)
    _walk(keeper, _handoff_now["stop"], WALK_SPEED, str(_handoff_now["facing"]), "stand", _handoff_arrived)


## A good's cell position (top-left) for a good standing at `at` (its bottom
## middle).
func _cell_at(at: Vector2) -> Vector2:
    return Vector2(at.x - StallScenes.CELL.x / 2.0, at.y - StallScenes.CELL.y)


## The keeper is at the handoff: a good sold is set down and lies a moment;
## at a stall it then goes toward the buyer (down, out of the stall), in a
## room it is served (_serve_to) — a meal to the table, where it stays
## (_on_table) while the next handoff begins. A good bought is taken up toward
## the keeper. In a room the keeper then steps back to their spot.
func _handoff_arrived() -> void:
    if _handoff_now.is_empty() or bool(_handoff_now["arrived"]):
        return
    _handoff_now["arrived"] = true
    var good: Node2D = _handoff_now["good"]
    if not is_instance_valid(good):
        _next_handoff()
        return
    if _handoff_now.has("clear"):
        _clear_arrived(good)
        return
    var selling := bool(_handoff_now["selling"])
    var t := good.create_tween()
    if selling:
        t.tween_property(good, "modulate:a", 1.0, 0.15)
        # A room's keeper with a way out takes it to the buyer (LLM-769).
        if not is_stall() and _serving_keeper() != null and not _waiter_target().is_empty():
            t.tween_interval(PICK_UP_HOLD)
            t.tween_callback(_take_up)
            good.set_meta("tween", t)
            return
        t.tween_interval(HANDOFF_HOLD)
    else:
        t.tween_interval(0.3)
    _serve_across(good, t)


## The rest of a handoff once the good is down or taken up, on tween `t`: in a
## room the keeper steps back, and a sold good is served across (_serve_to) —
## a meal slid to the table, anything else toward the buyer, fading — or
## fades on the bar; at a stall it goes toward the buyer, or up to the keeper.
func _serve_across(good: Node2D, t: Tween) -> void:
    var selling := bool(_handoff_now["selling"])
    if not is_stall():
        t.tween_callback(_keeper_back.bind(str(_handoff_now["keeper"])))
    var serve: Dictionary = _handoff_now.get("serve", {})
    if selling and serve.has("to"):
        var to := _cell_at(serve["to"])
        var seconds := maxf(good.position.distance_to(to) / SERVE_SPEED, 0.2)
        t.tween_property(good, "position", to, seconds)
        if bool(serve["stay"]):
            # On the table: the counter is free for the next one meanwhile.
            # The bar is freed first: _on_table may clear the dish at once,
            # which stops this tween.
            t.tween_callback(_next_handoff)
            t.tween_callback(_on_table.bind(good, str(_handoff_now["other"]), str(_handoff_now["item"])))
            good.set_meta("tween", t)
            return
        t.parallel().tween_property(good, "modulate:a", 0.0, seconds)
    elif selling and not is_stall():
        # Sold to someone not drawn: it fades where it lies on the bar.
        t.tween_property(good, "modulate:a", 0.0, HANDOFF_AWAY)
    else:
        var away := Vector2(0, HANDOFF_SLIDE) if selling else Vector2(0, -HANDOFF_SLIDE)
        if not is_stall():
            away = Vector2(HANDOFF_SLIDE, 0)
        t.tween_property(good, "position", good.position + away, HANDOFF_AWAY)
        t.parallel().tween_property(good, "modulate:a", 0.0, HANDOFF_AWAY)
    t.tween_callback(func():
        good.queue_free()
        _next_handoff())
    good.set_meta("tween", t)


## Where the keeper stands to set a good down at `at` (room art px), and the
## way they face there: {stand, facing}, or {} when the room has no way out
## from behind its counter. A square someone else holds is avoided where it
## can be.
func _waiter_stand(at: Vector2) -> Dictionary:
    var keeper := _tending()
    var taken := {}
    for id in _spot_of:
        if keeper == null or id != str(keeper.name):
            taken[(_spot_of[id] as Dictionary).get("square", Vector2i(-1, -1))] = true
    var square := InteriorRooms.serve_square(room, at, taken)
    if square == Vector2i(-1, -1):
        return {}
    var stand := _spot_point(InteriorRooms.spot_at(room, square))
    var facing := "south" if stand.distance_to(at) < 0.5 else str(world.facing_from_vec(at - stand))
    return {"stand": stand, "facing": facing}


## Where the keeper takes the good in hand to its buyer (LLM-769): {stand,
## facing, put, stay} — `put` on the table in front of a seated buyer eating
## it here (it stays), else into the buyer's hands — or {} when the buyer is
## not drawn or the keeper cannot get out from behind the counter.
func _waiter_target() -> Dictionary:
    var spot: Dictionary = _spot_of.get(str(_handoff_now.get("other", "")), {})
    # At the bar it goes across the bar, not round it (LLM-781).
    if spot.is_empty() or _bar_place(spot):
        return {}
    var on_table := bool(_handoff_now.get("eaten", false)) and spot.has("serve")
    var put := _spot_point(spot["serve"]) if on_table else _spot_point(spot) + Vector2(0, -CARRY_LIFT)
    var target := _waiter_stand(put if on_table else _spot_point(spot))
    if target.is_empty():
        return {}
    target["put"] = put
    target["stay"] = on_table
    return target


## The keeper takes the good up off the bar and sets off with it to the buyer,
## who may have sat down meanwhile. Nowhere to take it now (the buyer gone, or
## the keeper called away): it is served across as before.
func _take_up() -> void:
    if _handoff_now.is_empty():
        return
    var good: Node2D = _handoff_now["good"]
    var keeper := _serving_keeper()
    var target := _waiter_target() if keeper != null and str(keeper.name) == str(_handoff_now["keeper"]) else {}
    if target.is_empty():
        _handoff_now["serve"] = _serve_to(str(_handoff_now["other"]), _spot_point(room["bar"]), bool(_handoff_now["eaten"]))
        var t := good.create_tween()
        t.tween_interval(maxf(HANDOFF_HOLD - PICK_UP_HOLD, 0.01))
        _serve_across(good, t)
        return
    _handoff_now["carry"] = target
    _carry_walk()


## Whether the keeper is on their way with a good in hand.
func _carrying() -> bool:
    return _handoff_now.has("carry") and not bool(_handoff_now.get("landed", false))


## The keeper walks the good in hand to where it goes, from where they are —
## so a redraw carries on. A keeper the engine has walked away (to the fire)
## drops the errand: the good is where it goes at once.
func _carry_walk() -> void:
    var keeper := _serving_keeper()
    if keeper == null or str(keeper.name) != str(_handoff_now["keeper"]):
        _carry_landed()
        return
    if keeper.has_meta("walking"):
        (keeper.get_meta("walking") as Tween).kill()
        keeper.remove_meta("walking")
    var c: Dictionary = _handoff_now["carry"]
    _walk(keeper, c["stand"], WALK_SPEED, str(c["facing"]), "stand", _carry_landed)
    _carry_follow()


## The good in hand goes along with the keeper (each frame, from _process). It
## rides on the keeper's own node, so it sorts with them among the room's
## people and furniture: behind their sprite when they face away (north) —
## their body hides it — in front of it otherwise, and CARRY_SIDE to the side
## they face east or west (LLM-775). Drawn over everyone, it read as a
## backpack on a keeper walking away.
func _carry_follow() -> void:
    if not _carrying():
        return
    var keeper := _holder(str(_handoff_now["keeper"]))
    var good: Node2D = _handoff_now["good"]
    if keeper == null or not is_instance_valid(good):
        return
    if good.get_parent() != keeper:
        good.get_parent().remove_child(good)
        keeper.add_child(good)
    var facing := _facing_of(keeper)
    var side: float = {"east": CARRY_SIDE, "west": -CARRY_SIDE}.get(facing, 0.0)
    good.position = _cell_at(Vector2(side, -CARRY_LIFT))
    keeper.move_child(good, 0 if facing == "north" else -1)


## A good carried on the keeper's node goes back to the goods layer, where it
## was drawn — before it is set down, before a redraw frees the keeper's node,
## and when the window reopens.
func _carry_drop(good: Node2D) -> void:
    if not is_instance_valid(good) or good.get_parent() == _handoff:
        return
    var at := _handoff.to_local(good.global_position)
    good.get_parent().remove_child(good)
    _handoff.add_child(good)
    good.position = at


## Where a drawn person faces, from the animation their sprite plays.
func _facing_of(holder: Node2D) -> String:
    var spr := _sprite_of(holder)
    if spr != null:
        var facing := str(spr.animation).get_slice("_", 0)
        if facing in ["north", "south", "east", "west"]:
            return facing
    return "south"


## The keeper is there with the good: it goes down on the table, where it
## stays and the bar is free for the next; or into the buyer's hands and is
## gone; or, a dish being cleared, onto the bar and away. The keeper walks
## back to their spot.
func _carry_landed() -> void:
    if not _carrying():
        return
    _carry_follow()
    _handoff_now["landed"] = true
    var h := _handoff_now
    var c: Dictionary = h["carry"]
    var good: Node2D = h["good"]
    _carry_drop(good)
    var keeper_id := str(h["keeper"])
    if not is_instance_valid(good):
        _keeper_back(keeper_id)
        _next_handoff()
        return
    var to := _cell_at(c["put"])
    var t := good.create_tween()
    t.tween_property(good, "position", to, maxf(good.position.distance_to(to) / SERVE_SPEED, 0.15))
    if bool(c["stay"]):
        # As in _handoff_arrived: the bar is freed before _on_table, which
        # may clear the dish at once.
        t.tween_callback(_keeper_back.bind(keeper_id))
        t.tween_callback(_next_handoff)
        t.tween_callback(_on_table.bind(good, str(h["other"]), str(h["item"])))
        good.set_meta("tween", t)
        return
    if h.has("clear"):
        t.tween_callback(_keeper_back.bind(keeper_id))
        t.tween_property(good, "modulate:a", 0.0, HANDOFF_AWAY)
    else:
        t.parallel().tween_property(good, "modulate:a", 0.0, HANDOFF_AWAY)
        t.tween_callback(_keeper_back.bind(keeper_id))
    t.tween_callback(func():
        good.queue_free()
        _next_handoff())
    good.set_meta("tween", t)


## A good's bottom middle, from its cell position (the inverse of _cell_at).
func _cell_bottom(cell: Vector2) -> Vector2:
    return Vector2(cell.x + StallScenes.CELL.x / 2.0, cell.y + StallScenes.CELL.y)


## A dish set on `buyer`'s table stays while their meal of `item` runs, until
## world.npc_meal_ended (_on_meal_ended); with no meal running (ale, bread, or
## a meal already over) it stays TABLE_SECONDS, then shows its empty picture
## when it has one (ale, fried meat, a journeycake: LLM-773). A buyer gone before it lands
## leaves it to be cleared at once. A second helping of the same good: the
## first bowl is cleared.
func _on_table(dish: Node2D, buyer: String, item: String) -> void:
    # A bundle (LLM-770) lands as one; on the table each good is its own dish.
    if dish.has_meta("lines"):
        var at := dish.position
        for good in dish.get_children():
            dish.remove_child(good)
            _handoff.add_child(good)
            good.position = at + good.position
            _on_table(good, buyer, str(good.get_meta("item")))
        dish.queue_free()
        return
    for old in _dishes():
        if str(old.get_meta("buyer")) == buyer and str(old.get_meta("item")) == item:
            _clear_dish(old)
    dish.set_meta("buyer", buyer)
    dish.set_meta("item", item)
    if _bar_place(_spot_of.get(buyer, {})):
        dish.set_meta("at_bar", true)
    if _holder(buyer) == null:
        _clear_dish(dish)
        return
    if dish.has_meta("meal_over"):
        _show_empty(dish)
        _clear_dish(dish)
        return
    if world != null and world.has_method("meal_of") and world.meal_of(buyer, structure_id) == item:
        dish.remove_meta("tween")
        return
    var t := dish.create_tween()
    t.tween_interval(TABLE_SECONDS)
    t.tween_callback(_show_empty.bind(dish))
    t.tween_callback(_clear_dish.bind(dish))
    dish.set_meta("tween", t)


## The dishes on the tables, not yet being cleared.
func _dishes() -> Array:
    var out: Array = []
    for child in _handoff.get_children():
        if child.has_meta("buyer") and not child.has_meta("clearing") and not child.is_queued_for_deletion():
            out.append(child)
    return out


## Clear a dish from its table: the keeper comes to the bar's front and the
## dish goes back across to the bar and away — in turn with the handoffs, so
## the keeper is never on two errands at once.
func _clear_dish(dish: Node2D) -> void:
    if not is_instance_valid(dish) or dish.has_meta("clearing"):
        return
    dish.set_meta("clearing", true)
    if dish.has_meta("tween"):
        (dish.get_meta("tween") as Tween).kill()
        dish.remove_meta("tween")
    _handoffs.append({"clear": dish})
    if _handoff_now.is_empty():
        _next_handoff()


## The keeper is at the bar's front for a dish: it slides back to the bar,
## the keeper steps back, and it fades. Nobody behind the bar: it fades where
## it is.
func _clear_arrived(dish: Node2D) -> void:
    var keeper_id := str(_handoff_now["keeper"])
    # At the table (LLM-769): the keeper carries it back to the bar.
    if bool(_handoff_now.get("fetch", false)) and keeper_id != "":
        _handoff_now["carry"] = {"stand": _spot_point(room.get("reach", room["keeper"])),
            "facing": str(room["keeper"].get("facing", "south")), "put": _spot_point(room["bar"]), "stay": false}
        _carry_walk()
        return
    var t := dish.create_tween()
    if keeper_id != "":
        var to := _cell_at(_spot_point(room["bar"]))
        t.tween_property(dish, "position", to, maxf(dish.position.distance_to(to) / SERVE_SPEED, 0.2))
        t.tween_callback(_keeper_back.bind(keeper_id))
    t.tween_property(dish, "modulate:a", 0.0, HANDOFF_AWAY)
    t.tween_callback(func():
        dish.queue_free()
        _next_handoff())
    dish.set_meta("tween", t)


## The village was loaded again under an open window (a reconnect): everyone was
## taken away and put back, and their dishes cleared with them.
func _on_world_ready() -> void:
    # A change of wear missed while the world was reloading (LLM-1263,
    # LLM-1265).
    on_condition_changed(structure_id)
    if visible and not is_stall():
        refresh()
        _lay_running_meals()


## Lay the dish of every running meal (world.meals) at the table of whoever
## is seated eating it — the window opened partway through.
func _lay_running_meals() -> void:
    if not room.has("bar") or world == null or not world.has_method("meal_of"):
        return
    for entry in _hits:
        var id := str(entry["id"])
        var spot: Dictionary = _spot_of.get(id, {})
        var item: String = world.meal_of(id, structure_id)
        if not spot.has("serve") or not StallScenes.GOODS.has(item):
            continue
        if _dishes().any(func(d): return str(d.get_meta("buyer")) == id and str(d.get_meta("item")) == item):
            continue
        var dish := _handoff_good(item, 1, _spot_point(spot["serve"]))
        if dish != null:
            dish.set_meta("buyer", id)
            dish.set_meta("item", item)
            if _bar_place(spot):
                dish.set_meta("at_bar", true)


## A meal is over (world.npc_meal_ended): its dish, emptied, is cleared.
func _on_meal_ended(actor_id: String, item: String) -> void:
    for dish in _dishes():
        if str(dish.get_meta("buyer")) == actor_id and str(dish.get_meta("item")) == item:
            _show_empty(dish)
            _clear_dish(dish)
    # Over before its dish reached the table (still on the bar, carried, or
    # landing): it is empty and cleared as it lands (_on_table).
    var good = _handoff_now.get("good", null)
    if _handoff_now.has("clear") or not is_instance_valid(good) or str(_handoff_now.get("other", "")) != actor_id:
        return
    if good.has_meta("lines"):
        for line in good.get_children():
            if str(line.get_meta("item", "")) == item:
                line.set_meta("meal_over", true)
    elif str(_handoff_now.get("item", "")) == item:
        good.set_meta("meal_over", true)


## A finished dish shows its empty picture (EMPTY_DISH), when it has one.
func _show_empty(dish: Node2D) -> void:
    var empty := str(EMPTY_DISH.get(str(dish.get_meta("item")), ""))
    if empty == "" or not StallScenes.GOODS.has(empty):
        return
    for spr in dish.get_children():
        if spr is Sprite2D and spr.texture is AtlasTexture:
            var cell := (spr.texture as AtlasTexture).duplicate() as AtlasTexture
            cell.region = StallScenes.cell_rect(2 * StallScenes.goods_index(empty))
            spr.texture = cell


## Everyone with a dish in front of them eats it (_meal_motion); whoever has no
## drawn motion for it stays still.
func _eat() -> void:
    var served := {}
    for dish in _dishes():
        served[str(dish.get_meta("buyer"))] = dish
    var in_hand := {}
    for entry in _hits:
        var holder: Node2D = entry["holder"]
        if not is_instance_valid(holder):
            continue
        var spr := _sprite_of(holder)
        if spr == null:
            continue
        var id := str(entry["id"])
        var anim := _meal_motion(holder, spr, id, served[id]) if served.has(id) else ""
        # Someone sitting with their back to us is nearer than the dishes past
        # them, which otherwise lie over everyone (the bench's near side is
        # nearer still).
        holder.z_index = 1 if anim == "north_eat" or _before_a_dish(holder, id, served) or _before_a_near_bench(holder) else 0
        if anim != "":
            holder.set_meta("eating", true)
            if spr.animation != anim:
                spr.play(anim)
            if anim.ends_with("_drink"):
                in_hand[served[id]] = true
        elif holder.has_meta("eating"):
            # Done (or walked off): they stand or sit as their place has them.
            holder.remove_meta("eating")
            if not holder.has_meta("walking"):
                var spot: Dictionary = _spot_of.get(id, {})
                _pose(spr, str(spot.get("facing", "south")), str(spot.get("pose", "stand")))
    # A drink in hand is off the bar; every other dish shows (the empty once
    # it is done).
    for child in _handoff.get_children():
        if child.has_meta("buyer"):
            child.visible = not in_hand.has(child)


## Whether someone stands in front of a near bench (LLM-1356: the Tavern's strip
## of floor below its long table). The bench's front is drawn over everyone at
## z 0 (_draw_seats), so they go up beside it, where the people's layer sorts
## them by their feet: in front of it, their legs over its seat and legs.
func _before_a_near_bench(holder: Node2D) -> bool:
    var half: float = InteriorRooms.SEATS["bench"]["rect"].size.x / InteriorRooms.SEATS_DENSITY / 2.0
    for seat in room.get("seats", []):
        if str(seat["kind"]) != "bench" or seat.has("far"):
            continue
        if holder.position.y > float(seat["y"]) + 1.0 and absf(holder.position.x - float(seat["x"])) < half + 8.0:
            return true
    return false


## Whether someone sits with their back to us in front of a dish: their own, or
## one served across the table.
func _before_a_dish(holder: Node2D, id: String, served: Dictionary) -> bool:
    var spot: Dictionary = _spot_of.get(id, {})
    if str(spot.get("pose", "")) != "seat" or str(spot.get("facing", "")) != "north" or holder.has_meta("walking"):
        return false
    for buyer in served:
        var theirs: Dictionary = _spot_of.get(buyer, {})
        if theirs.has("serve"):
            var dish := _spot_point(theirs["serve"])
            if absf(dish.x - float(spot["x"])) < 16.0 and dish.y < float(spot["y"]):
                return true
    return false


## How someone eats what is in front of them, facing it: a drink standing at the
## bar is held and drunk, food there is eaten from the hand (`snack`), food at a
## table with a spoon (`eat`). "" on the move, elsewhere, or with a sprite that
## lacks the motion.
func _meal_motion(holder: Node2D, spr: AnimatedSprite2D, id: String, dish: Node2D) -> String:
    var spot: Dictionary = _spot_of.get(id, {})
    var item := str(dish.get_meta("item"))
    var motion := ""
    if str(spot.get("pose", "")) == "seat":
        motion = "" if DRINKS.has(item) else "eat"
    elif _bar_place(spot) and dish.has_meta("at_bar"):
        motion = "drink" if BAR_DRINKS.has(item) else "" if DRINKS.has(item) else "snack"
    if motion == "" or spr.sprite_frames == null or holder.has_meta("walking")             or holder.has_meta("entering") or holder.has_meta("leaving"):
        return ""
    var anim := "%s_%s" % [spot.get("facing", "east"), motion]
    return anim if spr.sprite_frames.has_animation(anim) else ""


## Whoever the engine has dancing dances while the fiddle plays here, once the other
## one of the couple is beside them (LLM-1217, LLM-1355); anyone else who was dancing
## stands still. The two face each other, so the couple's middle is ahead of them.
func _dance() -> void:
    var music := _music_on()
    if _music_here and not music:
        dance_over.emit()
    _music_here = music
    for holder in _people.get_children():
        var spot: Dictionary = _spot_of.get(str(holder.name), {})
        if not music or not spot.has("dance") or _dance_busy(holder) or not _partner_there(spot):
            if holder.has_meta("dancing"):
                _stop_dancing(holder, spot)
            continue
        var spr := holder.get_child(0) as AnimatedSprite2D
        if spr == null or spr.sprite_frames == null:
            continue
        if not holder.has_meta("dancing"):
            holder.set_meta("dancing", spr.position.y)
        var west := str(spot["dance"]) == "dance_west"
        var middle: Vector2 = (holder.get_meta("home") as Vector2) + Vector2(Dance.PLACE if west else -Dance.PLACE, 0)
        # Each couple is at its own point in the dance.
        var step := Dance.step(Time.get_unix_time_from_system() + middle.x, west)
        holder.position = middle + step["at"]
        spr.position.y = float(holder.get_meta("dancing")) - float(step["hop"])
        var anim := str(step["facing"]) + "_walk"
        if spr.sprite_frames.has_animation(anim) and (spr.animation != anim or not spr.is_playing()):
            spr.play(anim, Dance.WALK_SPEED)


## The fiddle plays in this room.
func _music_on() -> bool:
    return world != null and structure_id != "" and str(world.music_at) == structure_id


func _dance_busy(holder: Node2D) -> bool:
    return holder.has_meta("walking") or holder.has_meta("entering") or holder.has_meta("leaving") \
        or holder.has_meta("eating") or holder.has_meta("piece")


## Whether the other one of the couple stands beside `spot`, ready to dance.
func _partner_there(spot: Dictionary) -> bool:
    var west := str(spot["dance"]) == "dance_west"
    var beside: Vector2i = spot["square"] + (Vector2i(1, 0) if west else Vector2i(-1, 0))
    for id in _spot_of:
        var other: Dictionary = _spot_of[id]
        if str(other.get("dance", "")) == ("dance_east" if west else "dance_west") and other.get("square") == beside:
            var holder := _holder(id)
            return holder != null and not _dance_busy(holder)
    return false


## The hop ends at once. What they do next has its own place and pose: a walk starts
## from where they danced, a meal is eaten at their place.
func _stop_dancing(holder: Node2D, spot: Dictionary) -> void:
    var spr := holder.get_child(0) as AnimatedSprite2D
    if spr != null:
        spr.position.y = float(holder.get_meta("dancing"))
    holder.remove_meta("dancing")
    if holder.has_meta("walking") or holder.has_meta("entering") or holder.has_meta("leaving"):
        return
    holder.position = holder.get_meta("home")
    if spr != null and not holder.has_meta("eating"):
        _pose(spr, str(spot.get("facing", "south")), str(spot.get("pose", "stand")))


## Whether `spot` is a place to stand at the bar (LLM-781).
func _bar_place(spot: Dictionary) -> bool:
    var use = spot.get("use", [])
    return use is Array and (use as Array).has("drink")


## A new meal of another good takes the place of the one running: the old
## dish, left waiting on a meal that will now send no end, is cleared.
func _on_meal_started(actor_id: String, item: String) -> void:
    for dish in _dishes():
        if str(dish.get_meta("buyer")) == actor_id and str(dish.get_meta("item")) != item \
                and not dish.has_meta("tween"):
            _clear_dish(dish)


## A room's keeper steps back to their spot after a handoff — the keeper
## who made it (`keeper_id`), redrawn or not; never someone who has taken
## their place since, nor one the engine has walked away (_serving_keeper).
## A walk they are on is stopped for it; with a way out from behind the
## counter they walk back by it (_route).
func _keeper_back(keeper_id: String) -> void:
    var keeper := _serving_keeper()
    if keeper == null or str(keeper.name) != keeper_id:
        return
    if keeper.has_meta("walking"):
        (keeper.get_meta("walking") as Tween).kill()
        keeper.remove_meta("walking")
    var spot: Dictionary = room.get("keeper", {})
    _walk(keeper, keeper.get_meta("home"), WALK_SPEED, str(spot.get("facing", "south")), str(spot.get("pose", "stand")))


func _on_shelf(item: String) -> bool:
    for w in _wares:
        if str(w.get("item", "")) == item:
            return true
    return false


## Ask the engine what is on this stall's shelf. `fresh`: a sale just
## settled, so a request already under way (asked before the sale) is
## restarted rather than reused.
func _request_wares(fresh := false) -> void:
    var sid := structure_id
    if wares_hook.is_valid():
        # A hook may answer the shelf alone, or {wares, making} as the server.
        var got = wares_hook.call(sid)
        if got is Dictionary:
            _making = got.get("making", [])
            _making_progress = got.get("making_progress", {})
            _last_made = got.get("last_made", {})
            _set_kegs(int(got.get("kegs", 0)))
            _set_tapped(str(got.get("tapped", "")))
            set_wares(got.get("wares", []))
        else:
            set_wares(got)
        return
    if _http_wares == null:
        _http_wares = HTTPRequest.new()
        add_child(_http_wares)
        _http_wares.request_completed.connect(_on_wares)
    elif _http_wares.get_http_client_status() != HTTPClient.STATUS_DISCONNECTED:
        # Already asking about this stall: that answer will do, unless a sale
        # has settled since. A request for the stall the window just left is
        # dropped for this one.
        if str(_http_wares.get_meta("structure_id", "")) == sid and not fresh:
            return
        _http_wares.cancel_request()
    _http_wares.set_meta("structure_id", sid)
    _http_wares.request(Auth.api_base + "/api/village/pc/stall?structure_id=" + sid.uri_encode(),
        Auth.auth_headers(false), HTTPClient.METHOD_GET)


func _on_wares(result: int, code: int, _headers: PackedStringArray, body: PackedByteArray) -> void:
    # An answer for a stall the window has since left is dropped.
    if str(_http_wares.get_meta("structure_id", "")) != structure_id or not _asks_wares():
        return
    if result != HTTPRequest.RESULT_SUCCESS or code != 200:
        return
    var data = JSON.parse_string(body.get_string_from_utf8())
    if data is Dictionary and data.get("making", null) is Array:
        _making = data["making"]
    if data is Dictionary and data.get("making_progress", null) is Dictionary:
        _making_progress = data["making_progress"]
    if data is Dictionary and data.get("last_made", null) is Dictionary:
        _last_made = data["last_made"]
    if data is Dictionary:
        _set_kegs(int(data.get("kegs", 0)))
        _set_tapped(str(data.get("tapped", "")))
    if data is Dictionary and data.get("wares", null) is Array:
        set_wares(data["wares"])


## A picture by its path: cached, else fetched from the server's tileset
## folder (null until it lands; _apply_textures puts it on then). A
## res:// path is art packed into the client (LLM-969: our own painted
## rooms): loaded at once, never fetched, and only a PNG under res://assets/
## (Catalog.packed_sheet_path, the rule the catalog's packed sheets follow).
## A res:// path that is not one, or a packed sheet that is missing, is
## refused with a warning and remembered as null so it is not tried again.
func _texture(path: String) -> Texture2D:
    if path == "":
        return null
    if texture_hook.is_valid():
        return texture_hook.call(path)
    if _textures.has(path):
        return _textures[path]
    if path.begins_with("res://"):
        var packed: String = Catalog.packed_sheet_path(path)
        var tex: Texture2D = load(packed) as Texture2D if packed != "" and ResourceLoader.exists(packed) else null
        if tex == null:
            push_warning("Interior sheet is not packed art: %s" % path)
        _textures[path] = tex
        return tex
    _fetch(path)
    return null


## While a sale waits for the goods sheet, try it again: a download that
## failed asks again, one in flight is left alone (_fetch), and one that has
## come starts the sale. The wait doubles from SHEET_RETRY_SECONDS up to
## SHEET_RETRY_MAX; after SHEET_RETRY_LIMIT tries the waiting sales are
## dropped from the window — the engine has settled them, only the picture is
## lost — and any clearing behind them goes on (LLM-772).
func _retry_sheet(delta: float) -> void:
    if not _handoff_now.is_empty() or _handoffs.is_empty():
        _sheet_retries = 0
        _sheet_retry_left = SHEET_RETRY_SECONDS
        return
    _sheet_retry_left -= delta
    if _sheet_retry_left > 0.0:
        return
    if _sheet_retries >= SHEET_RETRY_LIMIT:
        var dropped := _handoffs.filter(func(h): return not h.has("clear"))
        push_warning("Goods sheet never came: %d sale(s) not shown" % dropped.size())
        _handoffs = _handoffs.filter(func(h): return h.has("clear"))
        _sheet_retries = 0
        _sheet_retry_left = SHEET_RETRY_SECONDS
        _next_handoff()
        return
    _sheet_retries += 1
    _sheet_retry_left = minf(SHEET_RETRY_SECONDS * pow(2.0, _sheet_retries), SHEET_RETRY_MAX)
    _next_handoff()


## A sheet has come down: redraw with it, and when it is the goods sheet start
## any sale that was waiting for it (LLM-772).
func _on_texture_arrived(path: String) -> void:
    if not visible:
        return
    _apply_textures()
    _draw_goods()
    if path == StallScenes.GOODS_SHEET and _handoff_now.is_empty() and not _handoffs.is_empty():
        _next_handoff()


## A download has finished. It is no longer in flight either way, so a later
## _texture asks again; a picture that came is cached and put on.
func _on_fetch_done(path: String, result: int, code: int, body: PackedByteArray) -> void:
    _fetching.erase(path)
    if result != HTTPRequest.RESULT_SUCCESS or code != 200:
        push_warning("Interior sheet download failed: %s code=%d" % [path, code])
        return
    var img := Image.new()
    if img.load_png_from_buffer(body) != OK:
        push_warning("Interior sheet is not a PNG: %s" % path)
        return
    _textures[path] = ImageTexture.create_from_image(img)
    _on_texture_arrived(path)


func _fetch(path: String) -> void:
    if _fetching.has(path):
        return
    if fetch_hook.is_valid():
        _fetching[path] = null
        fetch_hook.call(path)
        return
    var http := HTTPRequest.new()
    http.accept_gzip = false
    add_child(http)
    _fetching[path] = http
    http.request_completed.connect(func(result: int, code: int, _h, body: PackedByteArray):
        http.queue_free()
        _on_fetch_done(path, result, code, body))
    if http.request(Auth.api_base + path) != OK:
        http.queue_free()
        _fetching.erase(path)
