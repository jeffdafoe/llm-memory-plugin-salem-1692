shader_type canvas_item;
// A tree's picture turned about the cut (felled_tree.gd, LLM-1722). Every px that it
// draws is one px of the art's own grid, whatever the angle, so a falling tree is pixel
// art like the standing one. TEXTURE is the whole sheet; region is the tree's part of it.

uniform vec2 size;              // the quad, art px
uniform vec4 region;            // the picture: x, y, width, height on the sheet
uniform vec2 pivot;             // the edge of the cut that it turns on, px of the picture
uniform vec2 at;                // where that is, art px from the quad's middle
uniform float angle;            // clockwise; to the west it is negative
uniform float side = 1.0;       // 1 east, -1 west
uniform float axis;             // the trunk's middle, and half its thickness
uniform float half_trunk;
uniform float tall;             // the picture's height over the cut
uniform float bend = 0.0;       // how far the crown hangs back, px at the top
uniform float under = 1.0;      // the branches under it and over it, pressed to this much
uniform float over = 1.0;
uniform float kept = 1.0;       // how much of it is not cut up yet, from the foot
uniform int mode = 0;           // 0 the tree, 1 the shadow it casts, 2 the shadow painted at its foot
uniform float strength = 1.0;

const vec4 CUT_WOOD = vec4(0.894, 0.784, 0.588, 1.0);

// 0 to 1, smooth along x: how far the branches stand out at the cut.
float ragged(float x) {
    float i = floor(x);
    float f = smoothstep(0.0, 1.0, x - i);
    return mix(fract(sin(i * 91.7) * 4375.5), fract(sin((i + 1.0) * 91.7) * 4375.5), f);
}

void fragment() {
    vec2 p = floor(UV * size) + 0.5 - size * 0.5;
    vec4 px = vec4(0.0);
    if (mode == 2) {
        vec2 src = p + pivot;
        if (src.x >= 0.0 && src.y >= 0.0 && src.x < region.z && src.y < region.w) {
            px = texelFetch(TEXTURE, ivec2(region.xy + src), 0);
            px.a = px.a < 0.9 ? px.a * strength : 0.0;
        }
    } else {
        p -= at;
        float c = cos(angle);
        float s = sin(angle);
        vec2 r = vec2(c * p.x + s * p.y, -s * p.x + c * p.y);
        float up = -r.y;
        float h = max(up, 0.0) / tall;
        r.x += side * bend * h * h;
        float d = r.x - (axis - pivot.x);
        if (abs(d) > half_trunk) {
            d = sign(d) * (half_trunk + (abs(d) - half_trunk) / (d * side > 0.0 ? under : over));
        }
        vec2 src = vec2(axis + d, pivot.y + r.y);
        bool trunk = abs(d) <= half_trunk;
        float end = kept * tall;
        if (kept < 1.0 && !trunk) {
            // The branches are not sawn off in a line: they are lopped here and there.
            end -= 16.0 * ragged(d / 5.0) + 5.0 * ragged(d * 1.3) - 4.0;
            // Near the foot the far ends of them hang on nothing.
            if (abs(d) > half_trunk + 0.75 * end) { end = 0.0; }
        }
        if (up > 0.0 && up <= end && src.x >= 0.0 && src.y >= 0.0 && src.x < region.z) {
            px = texelFetch(TEXTURE, ivec2(region.xy + src), 0);
            px.a = px.a > 0.9 ? 1.0 : 0.0;      // not the shadow at its foot
            if (mode == 1) {
                px = vec4(vec3(18.0, 22.0, 14.0) / 255.0, px.a * 0.43 * strength);
            } else if (trunk && px.a > 0.0 && px.g < px.r + 0.03 && (up < 1.5 && abs(angle) > 0.9 || kept < 0.55 && up > end - 1.5)) {
                px = CUT_WOOD;      // the sawn ends, where no leaves hang over them
            }
        }
    }
    COLOR = px;
}
