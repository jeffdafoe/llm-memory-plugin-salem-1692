shader_type canvas_item;

// A tree of the woods round the village (LLM-1564). The deeper it stands, the
// less light reaches it: its colours sink to the dark of the season, the whole
// tree alike. village_edge.gd puts the share of light in the vertex colour's green.

uniform vec4 dark : source_color = vec4(0.0, 0.0, 0.0, 1.0);
uniform vec4 dim : source_color = vec4(0.5, 0.5, 0.5, 1.0);

varying float light;

void vertex() {
    light = COLOR.g;
}

void fragment() {
    vec4 tree = texture(TEXTURE, UV);
    float grey = dot(tree.rgb, vec3(0.3, 0.55, 0.15));
    vec3 sunk = mix(dark.rgb + grey * dim.rgb, tree.rgb * 0.42, 0.35);
    // COLOR comes in with the picture's alpha and the node's: thin trees in the editor.
    COLOR = vec4(mix(sunk, tree.rgb, light), COLOR.a);
}
