shader_type canvas_item;
// No lamp shines on the dark: a light in a place that nobody has seen would show
// where it is. So the tint of the night does not reach it either, and seen_ground.gd
// puts it into colour and tint.
render_mode unshaded;

// The dark where the player has not been (LLM-1693). There the bare land lies, very
// dark and without colour, over all that stands on it: he can tell where a road goes,
// but not what is there. The village fades into it over many tiles, and near the open ground
// the land in the dark is lighter and has some of its colour (LLM-1698).

#include "res://scripts/terrain_layers.gdshaderinc"

// From seen_ground.gd. One texel a tile: 1 where a building stands that he has not seen.
uniform sampler2D hidden : filter_linear, repeat_disable;
// One texel for CELL x CELL tiles. r: how much of them is open, g: how much is thick woods,
// b: how near the open ground is.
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
// How light the land in the dark is right beside the open ground.
const float NEAR_LIGHT = 0.55;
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
vec3 wide_at(vec2 at) {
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
    vec3 sum = vec3(0.0);
    for (int y = 0; y < 3; y++) {
        for (int x = 0; x < 3; x++) {
            sum += pair[x].x * pair[y].y * texture(wide, vec2(place[x].x, place[y].y)).rgb;
        }
    }
    vec2 all = pair[0] + pair[1] + pair[2];
    return sum / (all.x * all.y);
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
    vec3 around = wide_at(at / CELL);
    float dark = 1.0 - smoothstep(NO_LIGHT, ALL_LIGHT, around.r);
    // A half on the sides of the building's tiles and a quarter at their corners.
    dark = max(dark, smoothstep(0.0, 0.25, texture(hidden, at / grid).r));
    vec3 shown = colour;
    float bare = (1.0 - smoothstep(0.3, 0.7, around.g)) * (1.0 - smoothstep(0.0, PAST, past));
    if (dark * bare * land_light > 0.0) {
        // As in a photograph through a coloured glass.
        vec3 land = land_here();
        float grey = max(dot(land, glass), 0.0);
        vec3 far_off = colour * 0.7 + grey * land_light * tint * vec3(0.93, 0.98, 1.0);
        shown = mix(colour, mix(far_off, land * NEAR_LIGHT * tint * vec3(0.9, 0.97, 1.05), around.b), bare);
    }
    COLOR = vec4(shown, dark);
}
