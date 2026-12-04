shader_type canvas_item;

// Palette swap for Mana Seed farmer-base sheets (LLM-691). Each layer sheet is
// drawn in placeholder ramps; FarmerDoll fills swap_from with the placeholder
// colours the layer uses and swap_to with the chosen ramp, so one shared sheet
// renders in any colourway. Pixels matching no entry (outline, eye white) pass
// through unchanged.

const int MAX_SWAPS = 12;

uniform int swap_count = 0;
uniform vec3 swap_from[MAX_SWAPS];
uniform vec3 swap_to[MAX_SWAPS];

// Worn clothes (LLM-1067): the patches and torn hem of one garment, a cell of
// patches.png at patch_at, laid over the cloth. patch_from is where that cell
// lies on the garment's own sheet for this frame. Magenta is cloth gone,
// where torn. The dark outline is never patched.
const vec2 PATCH_CELL = vec2(64.0, 80.0);
uniform bool patched = false;
uniform bool torn = false;
uniform sampler2D patches : filter_nearest;
uniform vec2 patch_at;
uniform vec2 patch_from;

// COLOR in vertex() carries modulate * self_modulate. Overwriting COLOR in
// fragment() would drop it (the sleep dimming tints villagers through
// modulate), so it is carried across and re-applied.
varying vec4 modulate_color;

void vertex() {
    modulate_color = COLOR;
}

void fragment() {
    vec4 texel = texture(TEXTURE, UV);
    vec3 rgb = texel.rgb;
    for (int i = 0; i < MAX_SWAPS; i++) {
        if (i >= swap_count) {
            break;
        }
        if (distance(texel.rgb, swap_from[i]) < 0.01) {
            rgb = swap_to[i];
            break;
        }
    }
    if (patched) {
        vec2 at = floor(UV / TEXTURE_PIXEL_SIZE) - patch_from;
        if (at.x >= 0.0 && at.y >= 0.0 && at.x < PATCH_CELL.x && at.y < PATCH_CELL.y) {
            vec4 scrap = texelFetch(patches, ivec2(patch_at + at), 0);
            if (scrap.a > 0.5) {
                if (scrap.r > 0.9 && scrap.g < 0.1 && scrap.b > 0.9) {
                    texel.a = torn ? 0.0 : texel.a;
                } else if (rgb.r + rgb.g + rgb.b > 0.59) {
                    rgb = scrap.rgb;
                }
            }
        }
    }
    COLOR = vec4(rgb, texel.a) * modulate_color;
}
