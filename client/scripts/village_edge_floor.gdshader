shader_type canvas_item;

// The dark ground under the woods round the village (LLM-1564). Both textures
// come from village_edge.gd, one texel a tile: the depth in the woods, and the way
// to the nearest tile that is not woods. Under the trees the light
// goes at once, on a road or water between them only further in.

uniform sampler2D depth : filter_linear, repeat_disable;
uniform sampler2D into_woods : filter_linear, repeat_disable;
uniform vec2 grid;
uniform vec2 pad;
uniform vec4 colour : source_color = vec4(0.0, 0.0, 0.0, 1.0);
uniform float darkest = 0.86;

varying vec2 world_pos;

void vertex() {
    world_pos = VERTEX;
}

void fragment() {
    vec2 at = (world_pos / 32.0 + pad) / grid;
    float dark = max(smoothstep(0.0, 7.0, texture(into_woods, at).r), 0.92 * smoothstep(3.5, 12.5, texture(depth, at).r));
    COLOR = vec4(colour.rgb, darkest * dark);
}
