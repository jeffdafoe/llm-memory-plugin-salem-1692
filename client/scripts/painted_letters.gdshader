shader_type canvas_item;

// Letters painted on the room window's wear sign (LLM-858), not printed over
// it: the paint is uneven, in blocks the size of the sign's art pixels —
// each block a shade lighter or darker, broader patches faded, a scatter of
// blocks worn thin so the wood shows through. The letter shapes themselves
// stay smooth, so the words read. The blocks are counted in the label's own
// coordinates plus `origin`, where the label sits on the sign, so they lie on
// the wood's pixel grid; interior_panel.gd sets it each frame.

// Window units per art px of the sign (WEAR_PLAQUE_PX).
uniform float block = 3.0;
// The label's top-left on the sign, in window units.
uniform vec2 origin = vec2(0.0);

// Share of the painted blocks worn thin, and how much paint is left on them.
uniform float wear = 0.08;
uniform float worn_alpha = 0.6;
// The paint over sound wood: a little thin.
uniform float paint_alpha = 1.0;
// How far a block's shade wanders from the paint's colour, darker or lighter.
uniform float shade_spread = 0.12;
// Patches PATCH blocks across, some faded to as little as this much paint.
uniform float patch_size = 4.0;
uniform float patch_fade = 0.85;

// The fragment's place in the label, in window units.
varying vec2 local;

void vertex() {
    local = VERTEX;
}

float hash(vec2 p) {
    return fract(sin(dot(p, vec2(127.1, 311.7))) * 43758.5453);
}

void fragment() {
    vec2 cell = floor((local + origin) / block);
    float paint = hash(cell) < wear ? worn_alpha : paint_alpha;
    // A patch of the sign: the paint there more or less weathered.
    float weathered = mix(patch_fade, 1.0, hash(floor(cell / patch_size) + vec2(41.0, 7.0)));
    // This block's shade: brushed on unevenly.
    float shade = 1.0 + (hash(cell + vec2(17.0, 3.0)) - 0.5) * 2.0 * shade_spread;
    // COLOR comes in as the glyph already sampled and tinted.
    COLOR = vec4(COLOR.rgb * shade, COLOR.a * paint * weathered);
}
