// Which terrain lies at a world pixel, and its texture (LLM-967). The ground
// (terrain_ground.gdshader) has it, and so has the land under the dark where the
// player has not been (seen_ground.gdshader, LLM-1693), so the two lie one on the
// other to the pixel. terrain_renderer.gd sets the uniforms.

uniform sampler2D ranks : filter_nearest;      // R8: layer rank per map cell
uniform sampler2D ground : filter_nearest;     // the season's atlas
uniform sampler2D edge_noise : filter_nearest; // grey wobble, 0.5 = none
uniform ivec2 map_size = ivec2(200, 180);
uniform ivec2 pad = ivec2(0, 0);
uniform int tile_px = 32;
uniform int texture_px = 512;
uniform int atlas_cols = 3;
uniform float edge_wobble = 0.6;
// Bit r set: rank r is grass (blade tips) / water / a road (joins on a diagonal).
uniform int grass_ranks = 0;
uniform int water_ranks = 0;
uniform int road_ranks = 0;

const float FRINGE_REACH = 0.09;
const float FRINGE_CHANCE = 0.45;
// Shallow and deep water fade into each other over this much of a tile either
// side of their boundary. Under 0.5, so the fade is done before a tile edge
// whose corners are one depth, and tiles join.
const float WATER_FADE = 0.45;
// ground_at's water.x where there is no fade between two depths of water.
const float NO_WATER_BLEND = 9.0;
// How far saddle_pull moves the field at a saddle tile's centre. More than
// the largest wobble (edge_wobble 0.6 x the noise's reach from 0.5), so the
// road's diagonal holds at every pixel along it.
const float SADDLE_PULL = 0.5;

bool has_bit(int bits, int r) {
    return r >= 0 && ((bits >> r) & 1) == 1;
}

// GLSL leaves % of a negative number undefined; world pixels left of or
// above the origin are negative.
int wrap(int v, int period) {
    return v - period * int(floor(float(v) / float(period)));
}

int rank_at(ivec2 cell) {
    cell = clamp(cell, ivec2(0), map_size - ivec2(1));
    return int(texelFetch(ranks, cell, 0).r * 255.0 + 0.5);
}

int corner_mask(int r, int tl, int tr, int br, int bl) {
    return (tl >= r ? 1 : 0) | (tr >= r ? 2 : 0) | (br >= r ? 4 : 0) | (bl >= r ? 8 : 0);
}

float corner_blend(int mask, vec2 uv) {
    float tl = float(mask & 1);
    float tr = float((mask >> 1) & 1);
    float br = float((mask >> 2) & 1);
    float bl = float((mask >> 3) & 1);
    return tl * (1.0 - uv.x) * (1.0 - uv.y) + tr * uv.x * (1.0 - uv.y) + br * uv.x * uv.y + bl * (1.0 - uv.x) * uv.y;
}

// A saddle tile has its corners in mask on one diagonal and the other two on
// the other. The blend there is 0.5 at the centre, so the wobble alone would
// decide whether the diagonal joins, and a road stepping diagonally from cell
// to cell would break into islands. own_road: both corners in mask are roads;
// other_road: both of the other two are. A road diagonal joins: the field is
// pulled up at the centre when own_road, else down when other_road. The pull
// is zero on the tile's edges, so the field still meets the next tile's.
float saddle_pull(int mask, bool own_road, bool other_road, vec2 uv) {
    if ((mask != 5 && mask != 10) || !(own_road || other_road)) {
        return 0.0;
    }
    float bump = 16.0 * uv.x * (1.0 - uv.x) * uv.y * (1.0 - uv.y);
    return (own_road ? SADDLE_PULL : -SADDLE_PULL) * bump;
}

uint hash(ivec2 p) {
    uint h = uint(p.x) * 374761393u + uint(p.y) * 668265263u;
    h = (h ^ (h >> 13u)) * 1274126177u;
    return h ^ (h >> 16u);
}

float hash01(ivec2 p) {
    return float(hash(p) & 65535u) / 65535.0;
}

// The ground at world pixel p:
//   x: the rank drawn
//   y: the rank under it, or -1; -2 when the whole tile is one terrain
//   z: how far inside its edge the drawn rank is (its field)
//   w: a grass rank whose blade tip reaches this pixel, or -1
// with_tips false skips the blade tips: the shadow and shore queries need
// only the rank drawn.
// water: when the tile's base is a water rank and the rank above it is water
// too, x is the field of the corners at that upper rank or higher (land
// counts), with no wobble (-0.5 .. 0.5); y is the base rank, z the upper one.
// It is computed whether or not the upper rank is at any corner, so two tiles
// sharing an edge agree on the fade along it (code_review). x is
// NO_WATER_BLEND otherwise.
vec4 ground_at(ivec2 p, bool with_tips, out vec3 water) {
    ivec2 t = ivec2(floor(vec2(p) / float(tile_px)));
    ivec2 tile = t + pad;
    int tl = rank_at(tile + ivec2(-1, -1));
    int tr = rank_at(tile + ivec2(0, -1));
    int br = rank_at(tile);
    int bl = rank_at(tile + ivec2(-1, 0));
    int lo = min(min(tl, tr), min(br, bl));
    int hi = max(max(tl, tr), max(br, bl));
    water = vec3(NO_WATER_BLEND, 0.0, 0.0);
    if (lo == hi) {
        return vec4(float(lo), -2.0, 1.0, -1.0);
    }
    vec2 uv = (vec2(p - t * tile_px) + 0.5) / float(tile_px);
    ivec2 np = ivec2(wrap(p.x, texture_px), wrap(p.y, texture_px));
    float n = (texelFetch(edge_noise, np, 0).r - 0.5) * edge_wobble;
    if (has_bit(water_ranks, lo) && has_bit(water_ranks, lo + 1)) {
        water = vec3(corner_blend(corner_mask(lo + 1, tl, tr, br, bl), uv) - 0.5, float(lo), float(lo + 1));
    }
    // Which diagonal pair is all road: TL and BR, and TR and BL.
    bool road_tlbr = has_bit(road_ranks, tl) && has_bit(road_ranks, br);
    bool road_trbl = has_bit(road_ranks, tr) && has_bit(road_ranks, bl);
    int top = lo;
    int under = -1;
    float field = 1.0;
    int fringe = -1;
    for (int r = lo + 1; r <= hi; r++) {
        int mask = corner_mask(r, tl, tr, br, bl);
        int above = r < hi ? corner_mask(r + 1, tl, tr, br, bl) : 0;
        if (mask == above) {
            continue;
        }
        float pull = mask == 5 ? saddle_pull(mask, road_tlbr, road_trbl, uv) : saddle_pull(mask, road_trbl, road_tlbr, uv);
        float g = corner_blend(mask, uv) + pull + n - 0.5;
        if (g > 0.0) {
            under = top;
            top = r;
            field = g;
        } else if (with_tips && has_bit(grass_ranks, r) && g > -FRINGE_REACH && hash01(p) < FRINGE_CHANCE) {
            fringe = r;
        }
    }
    return vec4(float(top), float(under), field, float(fringe));
}

vec3 texel(int r, ivec2 tp) {
    ivec2 origin = ivec2((r % atlas_cols) * texture_px, (r / atlas_cols) * texture_px);
    return texelFetch(ground, origin + tp, 0).rgb;
}

// Deep shades into shallow: no line between them. The fade follows the corners only
// (no wobble), so it is continuous from tile to tile. water is ground_at's.
vec3 water_between(vec3 water, ivec2 tp) {
    float t = smoothstep(-WATER_FADE, WATER_FADE, water.x);
    return mix(texel(int(water.y), tp), texel(int(water.z), tp), t);
}
