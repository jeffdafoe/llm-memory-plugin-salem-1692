shader_type canvas_item;
// No lamp shines on the dark: a light in a place that nobody has seen would show
// where it is. So the tint of the night does not reach it either, and seen_ground.gd
// puts it into colour and tint.
render_mode unshaded;

// The dark where the player has not been (LLM-1693). There the bare land lies, very
// dark and without colour, over all that stands on it: he can tell where a road goes,
// but not what is there. The village fades into it over many tiles.

#include "res://scripts/terrain_layers.gdshaderinc"

// From seen_ground.gd. One texel a tile: 1 where he sees the village, 0 where not.
uniform sampler2D open : filter_linear, repeat_disable;
// One texel a tile: 1 where a building stands that he has not seen.
uniform sampler2D hidden : filter_linear, repeat_disable;
// One texel for CELL x CELL tiles. r: how much of them is open, g: how much is thick woods.
uniform sampler2D wide : filter_linear, repeat_disable;
uniform vec2 grid;
uniform vec2 first;
// The end of the woods round the village (village_edge_end.gdshader), with the hour's tint.
uniform vec3 colour = vec3(0.0);
uniform vec3 tint = vec3(1.0);
// How light the land is in the dark. 0: not drawn, only colour.
uniform float land_light = 0.0;
// How much of its red, green and blue the land keeps in its grey.
uniform vec3 glass = vec3(0.9, 0.1, 0.0);

const float CELL = 3.0;
// He sees nothing of the village where wide has this much light, and all of it from
// ALL_LIGHT on. At a straight line between seen and dark ground it has a half.
const float NO_LIGHT = 0.52;
const float ALL_LIGHT = 0.97;
// Tiles past the map until only colour is left.
const float PAST = 6.0;

varying vec2 world;

void vertex() {
    world = VERTEX;
}

// How much a texel of wide counts at this distance from its middle, in texels: less
// and less, and nothing from three on.
vec2 weight(vec2 distance_to) {
    vec2 near = 1.0 - distance_to * distance_to / 9.0;
    return near * near;
}

// wide, blurred over 6 x 6 texels. One read between two texels gives both, each with
// its share, so nine reads are enough.
vec2 wide_at(vec2 at) {
    vec2 size = vec2(textureSize(wide, 0));
    vec2 texel_at = floor(at - 0.5);
    vec2 part = at - 0.5 - texel_at;
    vec2 pair[3];
    vec2 place[3];
    for (int i = 0; i < 3; i++) {
        float left = float(2 * i - 2);
        vec2 b = weight(left + 1.0 - part);
        pair[i] = weight(left - part) + b;
        place[i] = (texel_at + 0.5 + left + b / pair[i]) / size;
    }
    vec2 sum = vec2(0.0);
    for (int y = 0; y < 3; y++) {
        for (int x = 0; x < 3; x++) {
            sum += pair[x].x * pair[y].y * texture(wide, vec2(place[x].x, place[y].y)).rg;
        }
    }
    vec2 all = pair[0] + pair[1] + pair[2];
    return sum / (all.x * all.y);
}

// open, blurred over the 4 x 4 tiles round the place (a cubic B-spline in four reads).
float open_at(vec2 at) {
    vec2 tile = floor(at - 0.5);
    vec2 f = at - 0.5 - tile;
    vec2 g = 1.0 - f;
    vec2 w0 = g * g * g / 6.0;
    vec2 w1 = 2.0 / 3.0 - 0.5 * f * f * (2.0 - f);
    vec2 w3 = f * f * f / 6.0;
    vec2 w2 = 1.0 - w0 - w1 - w3;
    vec2 low = w0 + w1;
    vec2 high = w2 + w3;
    vec2 a = (tile - 0.5 + w1 / low) / grid;
    vec2 b = (tile + 1.5 + w3 / high) / grid;
    return low.y * (low.x * texture(open, a).r + high.x * texture(open, vec2(b.x, a.y)).r)
        + high.y * (low.x * texture(open, vec2(a.x, b.y)).r + high.x * texture(open, b).r);
}

// The bare land without its small things: no banks, no shadows, no glints.
vec3 land_here() {
    ivec2 p = ivec2(floor(world));
    vec3 water;
    vec4 here = ground_at(p, true, water);
    ivec2 tp = ivec2(wrap(p.x, texture_px), wrap(p.y, texture_px));
    int top = int(here.x);
    if (has_bit(water_ranks, top) && water.x != NO_WATER_BLEND) {
        return water_between(water, tp);
    }
    return texel(max(top, int(here.w)), tp);
}

void fragment() {
    vec2 at = world / 32.0 - first;
    float past = length(max(max(-at, at - grid), vec2(0.0)));
    at = clamp(at, vec2(0.0), grid);
    vec2 around = wide_at(at / CELL);
    // wide is too coarse for a small dark place between open ones, or a dark corner, so
    // open has a say too. At the line between a seen tile and a dark one it has a half.
    float dark = 1.0 - min(smoothstep(NO_LIGHT, ALL_LIGHT, around.r), smoothstep(0.45, 0.9, open_at(at)));
    // A half on the sides of the building's tiles and a quarter at their corners.
    dark = max(dark, smoothstep(0.0, 0.25, texture(hidden, at / grid).r));
    vec3 shown = colour;
    float bare = (1.0 - smoothstep(0.3, 0.7, around.g)) * (1.0 - smoothstep(0.0, PAST, past));
    if (dark * bare * land_light > 0.0) {
        // As in a photograph through a coloured glass.
        float grey = max(dot(land_here(), glass), 0.0);
        shown = mix(colour, colour * 0.7 + grey * land_light * tint * vec3(0.93, 0.98, 1.0), bare);
    }
    COLOR = vec4(shown, dark);
}
