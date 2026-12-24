shader_type canvas_item;

// The dark that the woods round the village end in (LLM-1564), over the trees
// and whoever walks there. depth comes from village_edge.gd, one texel a tile.

uniform sampler2D depth : filter_linear, repeat_disable;
uniform vec2 grid;
uniform vec2 pad;
uniform float begins = 10.0;
uniform float full = 23.0;
uniform vec4 colour : source_color = vec4(0.0, 0.0, 0.0, 1.0);

varying vec2 world_pos;

void vertex() {
    world_pos = VERTEX;
}

void fragment() {
    float at = texture(depth, (world_pos / 32.0 + pad) / grid).r;
    COLOR = vec4(colour.rgb, smoothstep(begins, full, at));
}
