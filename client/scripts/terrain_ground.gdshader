shader_type canvas_item;

// The village ground (LLM-967), drawn per world pixel over one rect that
// covers the map. terrain_renderer.gd sets every uniform.
//
// Each map tile's corners are the four map cells around it (a dual grid). The
// terrains are layers, ranked bottom to top. At a pixel, the lowest corner
// rank is the base; each higher rank covers the pixel when its field is above
// zero: the bilinear blend of which corners are that rank or above, plus a
// shared wobble. A rank whose corners equal the next rank's is absent from the
// tile and is skipped, so it never draws a band between the terrains there.
//
// Each terrain's texture is sampled by world position and wraps, so tiles
// show no grid. A road that steps diagonally from cell to cell always joins
// across the corner the two cells share (saddle_pull). Edges get blade tips
// past grass, a shadow cast down and to the right by higher ground, and a
// darker outermost pixel. Water lies below the
// land: under a shore with land above it on screen, the bank's earth face
// shows (banks, a painted strip) and shades the water at its foot; every
// shore gets a darker margin and a broken line of foam a little way out.

#include "res://scripts/terrain_layers.gdshaderinc"

uniform sampler2D sparkles : filter_nearest;
uniform sampler2D banks : filter_nearest;      // bank faces, a band per season
uniform int bank_rows = 7;
uniform int bank_band = 0;
// Bit r set: rank r is soft (no shadow or rim against another soft rank) / sparkles.
uniform int soft_ranks = 0;
uniform int sparkle_ranks = 0;
uniform int sparkle_cols = 4;
uniform int sparkle_frames = 12;
uniform float sparkle_seconds = 0.6;

// World pixels between a pixel and the one that casts its shadow, or the
// land that edges it.
const int STEP = 2;
const float SHADOW = 0.72;
const float RIM = 0.85;
const float TIP = 0.82;
// The bank face is BANK_MIN to bank_rows world pixels tall, varying along the
// shore. Below its foot the water is in its shadow for BANK_SHADE pixels, then
// foam; beside or above land, the first pixel of water is shaded and the
// foam is FOAM_AT out. SCAN_UP must reach past the tallest face, its shadow
// and its foam.
const int BANK_MIN = 4;
const int BANK_SHADE = 2;
const float BANK_SHADOW = 0.74;
const float SHORE_SHADE = 0.86;
const int FOAM_AT = 2;
const float FOAM_CHANCE = 0.65;
const int SCAN_UP = 12;

varying vec2 world;

void vertex() {
    // The node sits at the world origin, so its local space is world space.
    world = VERTEX;
}

// Whether ground_at pulls up a rank on the diagonal a-b (c-d the other one):
// both are roads and both rank above c and d, so some rank's corners are
// exactly a and b.
bool road_joins(int a, int b, int c, int d) {
    return has_bit(road_ranks, a) && has_bit(road_ranks, b) && min(a, b) > max(c, d);
}

// Which of the 4x4 map cells around tile t are land: bit (dy + 2) * 4 +
// (dx + 2) for the cell at offset (dx, dy), -2..1, from t's BR corner. Those
// are the corners of t and the eight tiles around it, every tile the bank and
// shore scans reach. Read once per pixel, so each probe of the scans costs one
// noise read, not a full ground_at.
// y: which of those nine tiles has a road diagonal that saddle_pull joins in
// ground_at (road_joins): bit k for TL-BR, bit 9 + k for TR-BL, where
// k = (ty + 1) * 3 + tx + 1 for the tile at offset (tx, ty) from t.
ivec2 land_cells(ivec2 t) {
    ivec2 tile = t + pad;
    int bits = 0;
    int r[16];
    for (int dy = -2; dy <= 1; dy++) {
        for (int dx = -2; dx <= 1; dx++) {
            int i = (dy + 2) * 4 + dx + 2;
            r[i] = rank_at(tile + ivec2(dx, dy));
            if (!has_bit(water_ranks, r[i])) {
                bits |= 1 << i;
            }
        }
    }
    int joins = 0;
    for (int ty = -1; ty <= 1; ty++) {
        for (int tx = -1; tx <= 1; tx++) {
            int i = (ty + 1) * 4 + tx + 1;
            int k = (ty + 1) * 3 + tx + 1;
            if (road_joins(r[i], r[i + 5], r[i + 1], r[i + 4])) {
                joins |= 1 << k;
            }
            if (road_joins(r[i + 1], r[i + 4], r[i], r[i + 5])) {
                joins |= 1 << (9 + k);
            }
        }
    }
    return ivec2(bits, joins);
}

// Whether land is drawn at world pixel q, which lies in tile t or one of the
// eight around it; cells is land_cells(t). Land ranks all lie above water, and
// a higher rank's corners are a subset of a lower one's, so without
// saddle_pull every land rank's field is at most the field of all the land
// corners. A joined road diagonal can reach past that (cobbles on a diagonal
// beside grass and water, code_review LLM-990), so land is drawn where either
// field is above zero: ground_at's rule, without walking the ranks.
bool land_at(ivec2 q, ivec2 t, ivec2 cells) {
    ivec2 qt = ivec2(floor(vec2(q) / float(tile_px)));
    // The TL corner of tile qt, in cells' 4x4 grid.
    int i = (qt.y - t.y + 1) * 4 + (qt.x - t.x + 1);
    int mask = ((cells.x >> i) & 1) | (((cells.x >> (i + 1)) & 1) << 1) | (((cells.x >> (i + 5)) & 1) << 2) | (((cells.x >> (i + 4)) & 1) << 3);
    if (mask == 0 || mask == 15) {
        return mask == 15;
    }
    vec2 uv = (vec2(q - qt * tile_px) + 0.5) / float(tile_px);
    ivec2 np = ivec2(wrap(q.x, texture_px), wrap(q.y, texture_px));
    float n = (texelFetch(edge_noise, np, 0).r - 0.5) * edge_wobble;
    int k = (qt.y - t.y + 1) * 3 + (qt.x - t.x + 1);
    float field = corner_blend(mask, uv);
    if (((cells.y >> k) & 1) == 1) {
        field = max(field, corner_blend(5, uv) + saddle_pull(5, true, false, uv));
    }
    if (((cells.y >> (9 + k)) & 1) == 1) {
        field = max(field, corner_blend(10, uv) + saddle_pull(10, true, false, uv));
    }
    return field + n - 0.5 > 0.0;
}

// The bank face's height under column x: the edge noise read along one row,
// so it rises and falls smoothly along the shore.
int bank_height(int x) {
    float n = texelFetch(edge_noise, ivec2(wrap(x, texture_px), 200), 0).r;
    int span = bank_rows - BANK_MIN + 1;
    return clamp(BANK_MIN + int(floor((n - 0.3) / 0.45 * float(span))), BANK_MIN, bank_rows);
}

void fragment() {
    ivec2 p = ivec2(floor(world));
    vec3 water;
    vec4 here = ground_at(p, true, water);
    int top = int(here.x);
    int under = int(here.y);
    int fringe = int(here.w);
    ivec2 tp = ivec2(wrap(p.x, texture_px), wrap(p.y, texture_px));

    vec3 col = texel(top, tp);
    if (fringe > top) {
        // A blade tip past the grass edge; shaded, unless the ground under it
        // is soft too (it would draw a line through snow).
        col = texel(fringe, tp) * (has_bit(soft_ranks, top) ? 1.0 : TIP);
    } else if (has_bit(water_ranks, top) && water.x != NO_WATER_BLEND) {
        col = water_between(water, tp);
    }
    float k = 1.0;
    bool bank = false;

    // Inside a one-terrain tile, away from its edge, every pixel STEP away is
    // the same terrain: no shadow and no shore line to look for. Water looks
    // further, up to SCAN_UP above for a bank and FOAM_AT to the sides.
    ivec2 t = ivec2(floor(vec2(p) / float(tile_px)));
    ivec2 local = p - t * tile_px;
    bool water_here = has_bit(water_ranks, top);
    ivec2 reach_lo = water_here ? ivec2(FOAM_AT, SCAN_UP) : ivec2(STEP);
    ivec2 reach_hi = water_here ? ivec2(FOAM_AT) : ivec2(STEP);
    bool interior = under == -2 && all(greaterThanEqual(local, reach_lo)) && all(lessThan(local, ivec2(tile_px) - reach_hi));
    // Water with no land in reach skips the scans, as in a wide lake whose
    // shallows blend into the deep (those tiles are never one terrain).
    ivec2 cells = !interior && water_here ? land_cells(t) : ivec2(0);
    if (cells.x != 0) {
        // Land above this water on screen: the bank's face, then its shadow.
        int h = bank_height(p.x);
        int up = 0;
        for (int d = 1; d <= SCAN_UP; d++) {
            if (land_at(p - ivec2(0, d), t, cells)) {
                up = d;
                break;
            }
        }
        if (up > 0 && up <= h) {
            // The face ends on the wet line, however tall it is.
            int row = up < h ? up - 1 : bank_rows - 1;
            col = texelFetch(banks, ivec2(wrap(p.x, texture_px), bank_band * bank_rows + row), 0).rgb;
            bank = true;
        } else {
            int below_bank = up > 0 ? up - h : SCAN_UP;
            int side = FOAM_AT + 1;
            for (int d = 1; d <= FOAM_AT; d++) {
                if (land_at(p + ivec2(-d, 0), t, cells) || land_at(p + ivec2(d, 0), t, cells) || land_at(p + ivec2(0, d), t, cells)) {
                    side = d;
                    break;
                }
            }
            if (below_bank <= BANK_SHADE) {
                k *= BANK_SHADOW;
            } else if (side == 1) {
                k *= SHORE_SHADE;
            }
            // Foam: broken, in short runs, where the water first laps clear
            // of the shore; never on the shaded pixel beside land, where a
            // bank's foam line meets a side shore at an inside corner.
            bool foam_line = side != 1 && (below_bank == BANK_SHADE + 1 || (side == FOAM_AT && below_bank > BANK_SHADE + 1));
            if (foam_line && hash01(p / 3) < FOAM_CHANCE) {
                col = col * 0.6 + vec3(0.9) * 0.4;
            }
        }
    } else if (!interior && !water_here) {
        // Higher ground up and to the left casts a shadow, except soft on soft.
        vec3 unused;
        int caster = int(ground_at(p - ivec2(STEP), false, unused).x);
        bool both_soft = has_bit(soft_ranks, caster) && has_bit(soft_ranks, top);
        if (caster > top && !both_soft) {
            k *= SHADOW;
        }
        // The outermost pixel of raised ground is a shade darker, except soft
        // on soft and land on water: the land's edge there is the top of the
        // bank, not a step down.
        if (here.z < 0.05 && top > 0 && !(has_bit(soft_ranks, top) && has_bit(soft_ranks, under)) && !has_bit(water_ranks, under)) {
            k *= RIM;
        }
    }

    if (has_bit(sparkle_ranks, top) && !bank) {
        int start = int(hash(t + ivec2(7, 13)) % uint(sparkle_frames));
        int frame = (int(TIME / sparkle_seconds) + start) % sparkle_frames;
        ivec2 cell = ivec2((frame % sparkle_cols) * tile_px, (frame / sparkle_cols) * tile_px);
        vec4 glint = texelFetch(sparkles, cell + local, 0);
        col = mix(col, glint.rgb, glint.a);
    }

    COLOR = vec4(col * k, 1.0);
}
