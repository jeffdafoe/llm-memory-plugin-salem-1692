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

// How much a tile counts for a place at this distance from its middle, in tiles: less
// and less, and nothing from three tiles on.
vec2 weight(vec2 distance_to) {
    vec2 near = 1.0 - distance_to * distance_to / 9.0;
    return near * near;
}

void fragment() {
    vec2 at = world_pos / 32.0 - first;
    float here = texture(open, at / grid).r;
    // lit is the light of the 6 x 6 tiles round the place. One read between two tiles
    // gives both, each with its share, so nine reads are enough.
    vec2 tile = floor(at - 0.5);
    vec2 part = at - 0.5 - tile;
    vec2 pair[3];
    vec2 place[3];
    for (int i = 0; i < 3; i++) {
        float left = float(2 * i - 2);
        vec2 b = weight(left + 1.0 - part);
        pair[i] = weight(left - part) + b;
        place[i] = (tile + 0.5 + left + b / pair[i]) / grid;
    }
    float lit = 0.0;
    for (int y = 0; y < 3; y++) {
        for (int x = 0; x < 3; x++) {
            lit += pair[x].x * pair[y].y * texture(open, vec2(place[x].x, place[y].y)).r;
        }
    }
    vec2 all = pair[0] + pair[1] + pair[2];
    lit /= all.x * all.y;
    // At the line between seen and dark ground lit is a half, and at a corner where the
    // dark juts out three quarters. The dark is full nearly up to there and fades on the
    // seen side, within two tiles: so it runs in a curve past the steps of the tiles, and
    // hardly anything of a dark tile shines through. A single dark tile between open ones
    // is too little for lit; here says it, which is a half or less in it, but for its
    // corners.
    COLOR = vec4(colour.rgb, 1.0 - min(smoothstep(0.72, 0.96, lit), smoothstep(0.5, 1.0, here)));
}
