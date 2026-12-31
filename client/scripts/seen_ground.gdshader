shader_type canvas_item;
// No lamp shines on the dark: a light in a place that nobody has seen would show
// where it is. So the tint of the night does not reach it either, and seen_ground.gd
// puts it into colour.
render_mode unshaded;

// The dark where the player has not been (LLM-1693). open comes from seen_ground.gd,
// one texel a tile: 1 where he sees the village, 0 where it is dark. Past the map a
// place is as the nearest tile of it.

uniform sampler2D open : filter_linear, repeat_disable;
uniform vec2 grid;
uniform vec2 first;
uniform vec4 colour = vec4(0.0, 0.0, 0.0, 1.0);

varying vec2 world_pos;

void vertex() {
    world_pos = VERTEX;
}

void fragment() {
    vec2 at = (world_pos / 32.0 - first) / grid;
    vec2 off = 1.5 / grid;
    float lit = 0.25 * texture(open, at).r;
    lit += 0.125 * (texture(open, at + vec2(off.x, 0.0)).r + texture(open, at - vec2(off.x, 0.0)).r
        + texture(open, at + vec2(0.0, off.y)).r + texture(open, at - vec2(0.0, off.y)).r);
    lit += 0.0625 * (texture(open, at + off).r + texture(open, at - off).r
        + texture(open, at + vec2(off.x, -off.y)).r + texture(open, at + vec2(-off.x, off.y)).r);
    // At the line between a seen tile and a dark one lit is a half. The dark is full
    // there and fades on the seen side, so nothing of a dark tile shines through.
    // But one between open ones on three sides or more would: its own tile says it.
    ivec2 tile = clamp(ivec2(floor(at * grid)), ivec2(0), ivec2(grid) - 1);
    COLOR = vec4(colour.rgb, max(1.0 - smoothstep(0.5, 1.0, lit), 1.0 - texelFetch(open, tile, 0).r));
}
