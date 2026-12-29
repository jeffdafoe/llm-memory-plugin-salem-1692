shader_type canvas_item;

// The village's map as a paper that has been folded and carried about (LLM-1615,
// village_map_view.gd): faint creases where it was folded, a few old stains, and an edge
// where the drawing has rubbed off, so that the sheet under it shows. The creases and the
// stains belong to the land and go along when it is zoomed; the rubbed edge goes round
// whatever part is in sight.

uniform sampler2D noise : repeat_enable, filter_linear;
// The control and the land in it, in its own pixels: x, y, width, height.
uniform vec4 land = vec4(0.0, 0.0, 1.0, 1.0);
uniform vec2 sheet = vec2(1.0);
// How far in from an edge the drawing is rubbed, in the control's pixels.
uniform float rub = 9.0;
uniform float wear : hint_range(0.0, 1.0) = 1.0;

const vec3 STAIN = vec3(0.78, 0.68, 0.52);
const vec3 BARE = vec3(0.93, 0.87, 0.74);

varying vec2 at;

void vertex() {
    at = VERTEX;
}

// A crease at `where` (0 to 1 across the land): x is how near, y the side of it.
vec2 crease(float across, float along, float where, float width) {
    float bent = where + (texture(noise, vec2(along * 0.7, where * 3.1)).r - 0.5) * 0.006;
    float away = (across - bent) / width;
    return vec2(exp(-away * away), sign(away));
}

// Something spilled round `middle`: faint inside, darker at its uneven rim.
float blot(vec2 place, vec2 middle, float radius, vec2 shape) {
    vec2 to = (place - middle) * shape;
    float uneven = radius * (0.75 + 0.6 * texture(noise, place * 1.3 + middle).r);
    float in_from_rim = uneven - length(to);
    return smoothstep(-0.004, 0.004, in_from_rim) * (0.35 + 0.65 * exp(-max(in_from_rim, 0.0) * 130.0));
}

void fragment() {
    vec4 drawn = COLOR;     // the picture is in it already
    vec2 place = (at - land.xy) / land.zw;
    float grain = texture(noise, place * vec2(5.0, 4.0)).r;
    float broad = texture(noise, place * vec2(0.9, 0.7) + 0.37).r;
    vec3 c = drawn.rgb;

    // Folded in half, in quarters, and once across: a thin shade, with the paper a little
    // lighter on one side of it and darker on the other. Not light itself, or it reads as a
    // road.
    vec2 folds = vec2(0.0);
    float light = 0.0;
    for (int i = 1; i < 4; i++) {
        vec2 f = crease(place.x, place.y, float(i) * 0.25, 0.0014);
        // The first fold, in the middle, is the deepest.
        float deep = i == 2 ? 1.0 : 0.65;
        folds.x += f.x * deep;
        light += exp(-abs(place.x - float(i) * 0.25) * 34.0) * f.y * (i == 2 ? -1.0 : 1.0) * deep;
    }
    vec2 h = crease(place.y, place.x + 0.3, 0.5, 0.0018);
    folds.y = h.x;
    light += exp(-abs(place.y - 0.5) * 30.0) * h.y;
    c *= 1.0 - light * 0.05 * wear;
    c = mix(c, c * vec3(0.72, 0.63, 0.50), max(folds.x, folds.y) * (0.45 + 0.5 * grain) * wear);
    // Where two folds cross, and here and there on one, the ink has come off.
    float cross = 0.0;
    for (int i = 1; i < 4; i++) {
        cross = max(cross, exp(-length((place - vec2(float(i) * 0.25, 0.5)) * vec2(land.z / land.w, 1.0)) * 95.0));
    }
    float worn = smoothstep(0.35, 0.9, cross + (grain - 0.5) * 0.9 * step(0.05, cross));
    worn = max(worn, max(folds.x, folds.y) * smoothstep(0.60, 0.70, grain) * 0.6);
    c = mix(c, BARE, worn * 0.75 * wear);

    // Three old stains, no more: many of them would read as land. And the paper has not
    // the same tone everywhere.
    vec2 shape = vec2(land.z / land.w, 1.0);
    float stains = blot(place, vec2(0.86, 0.17), 0.085, shape) + blot(place, vec2(0.13, 0.90), 0.13, shape) * 0.8;
    float cup = length((place - vec2(0.70, 0.13)) * shape) - 0.062;
    stains += exp(-cup * cup * 90000.0) * smoothstep(0.30, 0.62, texture(noise, place * 1.7 + 0.2).r) * 0.9;
    c = mix(c, c * STAIN, stains * 0.55 * wear);
    c *= 1.0 + ((grain - 0.5) * 0.08 + (broad - 0.5) * 0.14) * wear;

    // Rubbed off at the edge of the land, and of the part that is in sight.
    vec2 low = max(land.xy, vec2(0.0));
    vec2 high = min(land.xy + land.zw, sheet);
    vec2 in_from = min(at - low, high - at);
    float edge = min(in_from.x, in_from.y);
    float ragged = rub * (0.25 + 1.5 * texture(noise, at / 210.0).r * texture(noise, at / 57.0 + 0.5).r * 2.0);
    float left = smoothstep(ragged * 0.35, ragged, edge);
    c = mix(c * vec3(0.86, 0.78, 0.64), c, smoothstep(0.0, rub * 3.2, edge) * wear + 1.0 - wear);
    COLOR = vec4(c, drawn.a * mix(1.0, left, wear));
}
