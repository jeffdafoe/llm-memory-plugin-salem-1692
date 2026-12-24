shader_type canvas_item;
// The Bloomery's blaze (furnace_flare.gd): the night picture where it differs
// from the day one, which is the fire and its light, and nothing of the stone
// round it, so the patch has no edge.

// From the night picture back to the day one on the sheet, in UV.
uniform vec2 day_shift;

void fragment() {
    if (distance(texture(TEXTURE, UV), texture(TEXTURE, UV + day_shift)) < 0.01) {
        COLOR.a = 0.0;
    }
}
