shader_type canvas_item;

// Low fog over the woods at night (LLM-878). Drawn on a sprite whose texture
// is the woods mask from night_shade.gd: one texel per map tile, alpha 1 near
// trees, fading out at the wood's edge. The node is scaled to tile size and
// centred like the WoodsDark light, so the mask lies over the same ground.
//
// Two layers of value noise drift slowly in different directions, so long low
// streaks of grey fog form, move and part. The fog is smooth on purpose: drawn
// in pixel steps it read as snow lying on the ground (Jeff, 2026-12-14).
//
// No noise texture: the noise is computed here, so the shader needs no
// generated resource (NoiseTexture2D builds on a thread) and runs on the Web
// gl_compatibility renderer.

// 0..1, set each frame by night_shade.gd: night, time since dusk, weather.
uniform float strength = 0.0;
// A dull grey: a blue-white fog read as snow.
uniform vec4 fog_color : source_color = vec4(0.706, 0.722, 0.737, 1.0);
// How much brighter than fog_color the fog is drawn. Everything in the world
// is multiplied by the night tint and the woods dark takes light away from the
// fog as well, so at 1 the fog would come out barely lighter than the ground.
// Over 1 lets it stand out pale against the night; lamp light on it shows
// stronger too.
uniform float brightness = 2.0;
// The alpha of the thickest fog at full strength.
uniform float max_alpha = 0.35;
// World pixels per second the first layer moves; the second crosses it.
uniform vec2 drift = vec2(5.0, 1.2);
// The size of a fog bank in world pixels: long and low, so it lies in streaks.
uniform vec2 bank_px = vec2(640.0, 110.0);
// Where the noise reads as fog: below cover_low clear, above cover_high full.
// A wide band gives thin, soft edges.
uniform float cover_low = 0.35;
uniform float cover_high = 0.85;

varying vec2 world_pos;

float hash(vec2 p) {
    p = fract(p * vec2(123.34, 456.21));
    p += dot(p, p + 45.32);
    return fract(p.x * p.y);
}

float value_noise(vec2 p) {
    vec2 i = floor(p);
    vec2 f = fract(p);
    vec2 u = f * f * (3.0 - 2.0 * f);
    return mix(mix(hash(i), hash(i + vec2(1.0, 0.0)), u.x),
               mix(hash(i + vec2(0.0, 1.0)), hash(i + vec2(1.0, 1.0)), u.x), u.y);
}

// Three octaves of value noise, 0..1.
float fbm(vec2 p) {
    float v = 0.0;
    float a = 0.5;
    for (int k = 0; k < 3; k++) {
        v += a * value_noise(p);
        p = p * 2.03 + vec2(17.1, 9.2);
        a *= 0.5;
    }
    return v / 0.875;
}

void vertex() {
    world_pos = (MODEL_MATRIX * vec4(VERTEX, 0.0, 1.0)).xy;
}

void fragment() {
    // The sprite's texture is the mask, so its own UV finds the texel. Most of
    // the map is clear of woods: skip the noise there.
    float m = texture(TEXTURE, UV).a;
    if (m <= 0.0) {
        discard;
    }
    float n1 = fbm((world_pos + drift * TIME) / bank_px);
    float n2 = fbm((world_pos - vec2(drift.y, -drift.x) * 0.7 * TIME) / (bank_px * 0.55) + 5.0);
    float body = smoothstep(cover_low, cover_high, n1 * 0.65 + n2 * 0.35);
    COLOR = vec4(fog_color.rgb * brightness, clamp(m * body * strength, 0.0, 1.0) * max_alpha);
}
