shader_type canvas_item;

// A hearth fire's flames (HearthFire, LLM-1262), drawn here rather than
// painted, so they never show the same beat twice. The fire's sheet holds
// LAYERS pictures of the firebox side by side, each `art` art px: the back
// (ash bed, the back logs, the andirons' rear), the embers (every glowing bit,
// in the fire's colours) and the front (the front log, the andirons' fronts, a
// pot hanging over the fire). The sprite shows the first; this draws the back,
// the embers breathing, the flames, then the front over them.
//
// The flames are worked out per art px, so they step as finely as the room's
// art, in the fire's own colours (FIRE, dark red to pale). They rise from the
// bed (`bed`, a share of the picture's height down from its top) no higher
// than `reach` of the picture's height: a broad body in the middle, its top
// rising and falling in slow tongues, swaying higher up, and noise rising
// through it that tears licks off its top. The script runs the time (`t`,
// faster in a flare), how high it burns (`burn`) and its slow swell (`swell`),
// which also drives the glow on the room. `alight` (LLM-1277) is how far the
// fire is burning at all: 1 as ever, 0 out, no flame left and the embers
// dulled, none brighter than a dull red (a home nobody is in).

const float LAYERS = 3.0;
const vec3 FIRE[7] = vec3[](
    vec3(0.353, 0.078, 0.016), vec3(0.557, 0.149, 0.031), vec3(0.761, 0.267, 0.055),
    vec3(0.910, 0.431, 0.102), vec3(0.965, 0.627, 0.196), vec3(0.988, 0.831, 0.408),
    vec3(1.0, 0.957, 0.769));
// About how far apart the tongues stand, in art px.
const float TONGUE = 3.6;
// The heat at which each colour starts, dark red up to pale.
const float STEPS[7] = float[](0.1, 0.24, 0.36, 0.5, 0.66, 0.84, 1.08);

uniform float t = 0.0;
uniform float burn = 1.0;
uniform float alight = 1.0;
uniform float swell = 1.0;
uniform float seed = 0.0;
uniform vec2 art = vec2(48.0, 36.0);
uniform float bed = 0.8;
uniform float reach = 0.74;

// COLOR in vertex() carries modulate; fragment() writes COLOR, so it is
// carried across and applied at the end (the fire dims when burning low).
varying vec4 modulate_color;

void vertex() {
    modulate_color = COLOR;
}

float hash(vec2 p) {
    p = fract(p * vec2(123.34, 456.21));
    p += dot(p, p + 45.32);
    return fract(p.x * p.y);
}

// Smooth value noise, 0..1.
float noise(vec2 p) {
    vec2 i = floor(p);
    vec2 f = fract(p);
    f = f * f * (3.0 - 2.0 * f);
    return mix(mix(hash(i), hash(i + vec2(1.0, 0.0)), f.x),
               mix(hash(i + vec2(0.0, 1.0)), hash(i + vec2(1.0, 1.0)), f.x), f.y);
}

// The fire colour a heat shows, or -1 below the darkest.
int level(float heat) {
    int k = -1;
    for (int i = 0; i < 7; i++) {
        if (heat >= STEPS[i]) {
            k = i;
        }
    }
    return k;
}

// The fire colour nearest `c`.
int nearest(vec3 c) {
    int best = 0;
    float d = 9.0;
    for (int i = 0; i < 7; i++) {
        vec3 e = c - FIRE[i];
        float dd = dot(e, e);
        if (dd < d) {
            d = dd;
            best = i;
        }
    }
    return best;
}

// The fire colour of the flames at art px `px`, or -1 where there is no
// flame. The script runs the time (`t`), the burn and the swell.
int flame(vec2 px) {
    // A neighbour off the picture has no flame.
    if (any(lessThan(px, vec2(0.0))) || any(greaterThanEqual(px, art))) {
        return -1;
    }
    vec2 c = (px + 0.5) / art;
    float tt = t + seed * 37.0;
    // v is the height over the bed, 1 at the reach.
    float v = (bed - c.y) / reach;
    float lean = (noise(vec2(v * 2.2 - tt * 0.7, seed + 7.0)) - 0.5) * 0.22 * max(v, 0.0);
    float u = c.x + lean;
    // Squared by hand: pow() is undefined for a negative base in GLSL.
    float side = (u - 0.5) / 0.32;
    float body = exp(-side * side);
    // The tongues: ridges along the width, about one every TONGUE art px,
    // each rising and sinking on its own, low between them so they stand
    // apart.
    float ridge = smoothstep(0.15, 0.85, noise(vec2(u * art.x / TONGUE + seed * 3.0, tt * 0.42)));
    float top = max(body * (0.3 + 0.8 * ridge) * swell * mix(0.42, 1.0, burn), 0.02);
    float rising = 0.6 * noise(vec2(u * 8.0, v * 4.0 - tt * 1.0))
                 + 0.4 * noise(vec2(u * 16.0 + 3.0, v * 9.0 - tt * 1.7));
    float inner = 1.0 - v / top;
    float heat = inner * (0.72 + 0.3 * body) + (rising - 0.5) * (0.25 + 1.1 * max(v, 0.0));
    // Streaks running up through the body, brighter and darker, so it is
    // never one smooth mass.
    heat += (noise(vec2(u * 13.0 + 11.0, v * 2.4 - tt * 1.25)) - 0.5) * 0.4 * clamp(inner * 2.0, 0.0, 1.0);
    // A pale heart low in the middle.
    float heart = (u - 0.5) / 0.1;
    heat += 0.3 * exp(-heart * heart) * clamp(1.0 - v * 3.0, 0.0, 1.0) * burn;
    // Thin at the firebox's sides, and gone under the bed.
    heat *= smoothstep(0.02, 0.14, c.x) * (1.0 - smoothstep(0.86, 0.98, c.x));
    heat *= clamp(1.0 + v * 4.0, 0.0, 1.0);
    // Going out, the flames sink into the bed and are gone.
    heat *= alight;
    int f = level(heat);
    // Up in the licks no darkest red: no dark rims floating.
    if (f >= 1 || (f == 0 && v < 0.35)) {
        return f;
    }
    return -1;
}

// Where picture k of the sheet has `at` (a share of one picture). TEXTURE is
// read in fragment() itself: a built-in sampler passed to a function does
// not compile everywhere.
vec2 layer(vec2 at, float k) {
    return vec2((at.x + k) / LAYERS, at.y);
}

void fragment() {
    // This art px, and its middle as a share of the picture.
    vec2 px = floor(vec2(UV.x * LAYERS, UV.y) * art);
    vec2 c = (px + 0.5) / art;
    float tt = t + seed * 37.0;
    vec4 col = texture(TEXTURE, layer(c, 0.0));

    // The embers breathe: each glowing px a colour or two up or down, slowly,
    // in patches; dimmer as the fire burns low.
    vec4 ember = texture(TEXTURE, layer(c, 1.0));
    if (ember.a > 0.5) {
        float breath = noise(px * 0.35 + vec2(tt * 0.45, -tt * 0.3)) + 0.25 * (burn - 1.0) - 0.6 * (1.0 - alight);
        // Going out, no ember glows brighter than a dull red: at alight 0
        // the hottest is FIRE[1].
        int hottest = int(round(mix(1.0, 5.0, alight)));
        int k = clamp(nearest(ember.rgb) + int(floor((breath - 0.5) * 3.2 + 0.5)), 0, hottest);
        col = vec4(FIRE[k], 1.0);
    }

    // The flames. A lone px with no flame beside it on any side is a fleck,
    // not fire: left out.
    int f = flame(px);
    if (f >= 0 && (flame(px + vec2(1.0, 0.0)) >= 0 || flame(px - vec2(1.0, 0.0)) >= 0
            || flame(px + vec2(0.0, 1.0)) >= 0 || flame(px - vec2(0.0, 1.0)) >= 0)) {
        col = vec4(FIRE[f], 1.0);
    }

    vec4 front = texture(TEXTURE, layer(c, 2.0));
    // Going out, the glowing end of the front log dulls with the embers: a
    // fire colour hotter than they may be is drawn at their hottest. Only
    // down among the logs, from a little over the bed: a brass kettle hung
    // over the fire has fire-coloured lights that stay.
    if (alight < 0.999 && front.a > 0.5 && c.y >= bed - 0.1) {
        int fk = nearest(front.rgb);
        vec3 e = front.rgb - FIRE[fk];
        int hot = int(round(mix(1.0, 5.0, alight)));
        if (dot(e, e) < 0.003 && fk > hot) {
            front.rgb = FIRE[hot];
        }
    }
    col = mix(col, vec4(front.rgb, 1.0), front.a);
    COLOR = col * modulate_color;
}
