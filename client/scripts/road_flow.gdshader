shader_type canvas_item;

// The brook on a washed-out road (LLM-1629). The picture stands still, and this lets its
// water run: "flow" is a second sheet with the same layout, whose red and green say which way
// the water goes (128 is nowhere) and whose blue says where there is water. Stones, banks and
// ice have none. Two copies of the water run on side by side, and each is faded out where it
// jumps back. The steps are whole texels, as in everything that is drawn here.

uniform sampler2D flow : filter_nearest;
uniform float reach = 13.0;     // texels that a copy runs before it jumps back
uniform float period = 1.8;     // seconds for that

varying vec4 tint;

void vertex() {
    tint = COLOR;       // in fragment() COLOR has the picture in it already
}

void fragment() {
    vec4 own = texture(TEXTURE, UV);
    vec4 here = texture(flow, UV);
    if (here.b > 0.5 && own.a > 0.0) {
        vec2 way = here.rg * 2.0 - 1.0;
        // Not the whole pool in one beat.
        vec2 tile = floor(UV / TEXTURE_PIXEL_SIZE / 4.0);
        float beat = TIME / period + 0.5 * sin(tile.x * 0.31) * cos(tile.y * 0.43);
        float a = fract(beat);
        float b = fract(beat + 0.5);
        // Upstream there can be a stone or the bank: there the water stays as it is.
        vec2 from_a = UV - way * floor(a * reach) * TEXTURE_PIXEL_SIZE;
        vec2 from_b = UV - way * floor(b * reach) * TEXTURE_PIXEL_SIZE;
        vec3 one = texture(flow, from_a).b > 0.5 ? texture(TEXTURE, from_a).rgb : own.rgb;
        vec3 two = texture(flow, from_b).b > 0.5 ? texture(TEXTURE, from_b).rgb : own.rgb;
        own.rgb = mix(two, one, smoothstep(0.2, 0.8, 1.0 - abs(2.0 * a - 1.0)));
    }
    COLOR = own * tint;
}
