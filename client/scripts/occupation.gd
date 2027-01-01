class_name Occupation
extends RefCounted
## What a villager is called under their name (LLM-1717): on the village popup
## (actor_tooltip.gd) and on the name tag in a room (interior_panel.gd).

## Attributes that say what a villager can do, or how the engine treats them,
## not what they are. The engine sends the attributes in alphabetical order, so
## without this list "fiddler" or "businessowner" hides the real occupation.
const NOT_OCCUPATIONS := ["businessowner", "fiddler", "forage_range"]


## The label for a villager's container node, "" for none: their own role
## ("wright") when they have one, else their first attribute that is an
## occupation.
static func label(container: Node) -> String:
    var role := str(container.get_meta("role", ""))
    if role == "":
        var attrs = container.get_meta("attributes", [])
        if attrs is Array:
            for slug in attrs:
                if not NOT_OCCUPATIONS.has(str(slug)):
                    role = str(slug)
                    break
    role = role.replace("_", " ")
    return role.substr(0, 1).to_upper() + role.substr(1)
