extends Node
## How loud the fiddle in the Tavern is for this player (LLM-1205): clear in the
## common room, muffled upstairs, and muffled outside, louder toward the door.
## Heard from where the player's character stands, not from the camera. The engine
## says where the music is (world.music_at); Sound has it played.

const REACH_TILES := 15.0
## The page fetches the music this much before it can be heard (LLM-1483).
const FETCH_TILES := 8.0
## Who plays. The engine knows one musician, who has a fiddle. The page can also play
## a recorder, a lute and a drum, for when others join him (LLM-1484).
const BAND := ["fiddle"]
const TILE_PX := 32.0
## Upstairs, against the muffled sound at the front door.
const UPSTAIRS := 0.35
## A door opening or closing, and the player falling asleep.
const FADE_SECONDS := 0.6
const SLEEP_FADE_SECONDS := 1.5

## Set by main.gd: the world, and whether the player's character is asleep.
var world: Node2D = null
var asleep := false
## Set by main.gd: whether the room window shows the fiddler still walking up to
## play (LLM-1222). The engine starts the music as he comes in.
var fiddler_on_the_way := func() -> bool: return false


func _process(_delta: float) -> void:
    if world == null:
        return
    var me: Node2D = world.placed_npcs.get(world.pc_actor_id, null)
    if me == null or not is_instance_valid(me):
        Sound.set_music([], Vector2.ZERO, FADE_SECONDS)
        return
    if asleep:
        Sound.set_music([], Vector2.ZERO, SLEEP_FADE_SECONDS)
    else:
        Sound.set_music(BAND if near(me) else [], levels(me), FADE_SECONDS)


## Whether a player at `me` hears the music or may soon.
func near(me: Node2D) -> bool:
    var house: Node2D = world.placed_objects.get(world.music_at, null)
    if house == null or not is_instance_valid(house):
        return false
    if bool(me.get_meta("inside", false)):
        return str(me.get_meta("inside_structure_id", "")) == world.music_at
    return _tiles_to_door(me, house) < REACH_TILES + FETCH_TILES


## x clear and y muffled, each 0..1, for a player awake at `me`.
func levels(me: Node2D) -> Vector2:
    var house: Node2D = world.placed_objects.get(world.music_at, null)
    if house == null or not is_instance_valid(house):
        return Vector2.ZERO
    if bool(me.get_meta("inside", false)):
        if str(me.get_meta("inside_structure_id", "")) != world.music_at:
            return Vector2.ZERO
        if str(me.get_meta("room", "")) != "":
            return Vector2(0.0, UPSTAIRS)
        # In the room the tune starts when he is at his place to play, not as he
        # walks in; outside nobody sees him walk.
        return Vector2.ZERO if fiddler_on_the_way.call() else Vector2(1.0, 0.0)
    return Vector2(0.0, db_to_linear(Sound.distance_db(_tiles_to_door(me, house), REACH_TILES)))


func _tiles_to_door(me: Node2D, house: Node2D) -> float:
    return me.global_position.distance_to(_door(house)) / TILE_PX


## The building's door, else its anchor.
func _door(house: Node2D) -> Vector2:
    var asset: Dictionary = Catalog.assets.get(str(house.get_meta("asset_id", "")), {})
    var at = world.door_note_local_position(house.position, asset)
    return house.global_position + (at if at != null else Vector2.ZERO)
