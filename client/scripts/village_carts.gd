extends Node
## The carts of the village (LLM-1582), by the engine's names for them. world.gd hands on
## the world read's `carts`, and event_client.gd the cart_changed frames and the walks of
## those who lead one. Each cart is a village_cart.gd.

const VillageCart := preload("res://scripts/village_cart.gd")

var world: Node2D = null
var carts := {}


## All of them, as the world read has them.
func apply_all(states) -> void:
    var there := {}
    for state in states if states is Array else []:
        there[str(state.get("id", ""))] = state
    for id: String in carts.keys():
        if not there.has(id):
            changed(id, null)
    for id: String in there:
        changed(id, there[id])


## One of them, or null when the village does not have it any more.
func changed(id: String, state) -> void:
    var cart: Node = carts.get(id, null)
    if cart == null:
        if not (state is Dictionary):
            return
        cart = VillageCart.new()
        cart.world = world
        cart.id = id
        carts[id] = cart
        add_child(cart)
    cart.apply(state)
    if not (state is Dictionary):
        carts.erase(id)
        cart.queue_free()


## The cart that a villager is on the road with, null for none.
func led_by(npc_id: String) -> Node:
    for cart: Node in carts.values():
        if cart.leads(npc_id):
            return cart
    return null


func announce(container: Node2D, data: Dictionary) -> void:
    var cart := led_by(str(data.get("id", "")))
    VillageCart.announce(container, data, cart.kind if cart != null else "ox")
