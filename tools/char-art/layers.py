"""Layers of the character rig (LLM-966): the body and each wardrobe piece,
drawn from a pose. Each layer paints its parts nearest-last, every part cut
where a nearer body part covers it (rig.nearer_cover), in its slot's
placeholder ramp, then rig.finish shrinks, snaps and outlines it.

The stacking order (who covers whom) is the wardrobe's, not this file's:
body, stockings, shoes, breeches, shirt, waistcoat, hair — as the old rig's
numbered layer folders.
"""
import math

from PIL import ImageChops

import accessories as _A
import face as F
import hair as _H
import hats as _T
import outer as _O
import rig as R

# The face style (face.py); the review picks one.
FACE = "a"


def dressed(c, pose, parts, slot, inflate, band=2.2, light=1.2, clip=None):
    """Paint parts of pose (nearest last) as one garment in slot's ramp, each
    grown by inflate and cut by nearer parts. clip, if given, is a mask the
    garment is limited to (a waistcoat stops at the waist)."""
    ramp = R.ramp3(slot)
    for part in sorted(parts, key=lambda p: R.depth(pose, p)):
        m = R.shape(pose, part, inflate)
        m = ImageChops.subtract(m, R.nearer_cover(pose, part))
        if clip is not None:
            m = ImageChops.multiply(m, clip)
        c.fill(m, ramp, band, light)
        if part == "torso" and R.curved(pose):
            # The bust filled again over the torso: a shaded band on its lower
            # edge models it, with no lit band (a lit top edge reads as a
            # shelf) and no outline (rig.bust_shape).
            b = ImageChops.subtract(R.bust_shape(pose, inflate), R.nearer_cover(pose, part))
            if clip is not None:
                b = ImageChops.multiply(b, clip)
            c.fill(b, ramp, 1.0, 0.01)


def body(pose):
    c = R.Canvas()
    dressed(c, pose, R.PARTS, "skin", 0.0, 1.6, 1.0)
    img = R.finish(c.img, R.SLOTS["skin"] + [R.OUTLINE], R.darkest("skin"))
    return F.stamp(img, pose, FACE)


def hair_collar(pose):
    """Collar-length hair: a cap over the crown, falling to the jaw at the
    sides and to the nape at the back."""
    c = R.Canvas()
    h = pose.j["head"]
    m = R.Canvas.mask()
    if pose.facing == "south":
        R.ellipse(m, h[0], h[1] - 2.6, 10.4, 8.4)
        for k in (-1, 1):
            R.poly(m, [(h[0] + k * 10.4, h[1] - 2), (h[0] + k * 6.5, h[1] - 4), (h[0] + k * 7.6, h[1] + 6), (h[0] + k * 10.2, h[1] + 6.5)])
        face = R.Canvas.mask(); R.ellipse(face, h[0], h[1] + 3.0, 7.8, 8.0)
        m = ImageChops.subtract(m, face)
    elif pose.facing == "north":
        R.ellipse(m, h[0], h[1] - 0.5, 10.4, 10.6)
        R.poly(m, [(h[0] - 10.2, h[1]), (h[0] + 10.2, h[1]), (h[0] + 9.4, h[1] + 8.5), (h[0] - 9.4, h[1] + 8.5)])
    else:
        R.ellipse(m, h[0] - 1.2, h[1] - 2.4, 9.6, 8.6)
        R.poly(m, [(h[0] - 10.2, h[1] - 2), (h[0] + 1, h[1] - 4), (h[0] + 0.5, h[1] + 8.6), (h[0] - 8.6, h[1] + 8.8)])
        face = R.Canvas.mask(); R.ellipse(face, h[0] + 4.6, h[1] + 3.6, 5.4, 7.0)
        m = ImageChops.subtract(m, face)
    c.fill(m, R.ramp3("hair"), 2.4, 1.6)
    return R.finish(c.img, R.SLOTS["hair"] + [R.OUTLINE], R.darkest("hair"))


def shirt(pose):
    c = R.Canvas()
    dressed(c, pose, ["torso", "uarm_l", "farm_l", "uarm_r", "farm_r"], "c4", 0.5, 2.4, 1.0)
    return R.finish(c.img, R.SLOTS["c4"] + [R.OUTLINE], R.darkest("c4"))


def bodice(pose):
    """A woman's fitted bodice (c3) over the shirt (her shift) and the
    skirt's waistband: sleeves to the elbow, so the shift's lower sleeves
    show; a low rounded neckline showing the shift; laced up the front; the
    lower edge a little below the waist, dipping to a point at the front."""
    c = R.Canvas()
    j = pose.j
    p, ch = j["pelvis"], j["chest"]
    clip = R.Canvas.mask()
    if pose.facing == "south":
        R.poly(clip, [(0, 0), (R.CELL, 0), (R.CELL, p[1] + 0.5), (p[0] + 4.0, p[1] + 0.5), (p[0], p[1] + 4.0),
                      (p[0] - 4.0, p[1] + 0.5), (0, p[1] + 0.5)])
    elif pose.facing == "east":
        # Facing east the point is at the front edge of the waist.
        R.poly(clip, [(0, 0), (R.CELL, 0), (R.CELL, p[1] + 3.0), (p[0] + 2.0, p[1] + 0.5), (0, p[1] + 0.5)])
    else:
        R.poly(clip, [(0, 0), (R.CELL, 0), (R.CELL, p[1] + 0.5), (0, p[1] + 0.5)])
    if pose.facing == "south":
        # The front point, below the torso's own outline: painted first, so
        # the torso covers its top and only the dip shows over the skirt.
        point = R.Canvas.mask()
        R.poly(point, [(p[0] - 4.5, p[1] - 2.0), (p[0] + 4.5, p[1] - 2.0), (p[0], p[1] + 4.0)])
        point = ImageChops.subtract(point, R.nearer_cover(pose, "torso"))
        c.fill(point, R.ramp3("c3"), 1.4, 0.8)
    dressed(c, pose, ["torso", "uarm_l", "uarm_r"], "c3", 1.0, 2.8, 1.2, clip=clip)
    if pose.facing == "south":
        # The low neckline: the shift shows across the top of the chest.
        neck = R.Canvas.mask()
        R.ellipse(neck, ch[0], ch[1] - 1.8, 5.6, 4.6)
        c.img.paste((0, 0, 0, 0), (0, 0), neck)
        # The lacing, on whole art pixels so the shrink keeps it crisp: a
        # dark opening one pixel wide up the front, crossed by cord in the
        # bodice's own base colour (a light cord read as a ladder), only where
        # the bodice is painted (not over a nearer hand).
        alpha = c.img.getchannel("A")
        x0 = math.floor(ch[0] - 0.5)
        top, bottom = math.ceil(ch[1] + 4.0), math.floor(p[1])
        opening, lace = R.Canvas.mask(), R.Canvas.mask()
        R.poly(opening, [(x0, top), (x0 + 1, top), (x0 + 1, bottom), (x0, bottom)])
        for i, y in enumerate(range(top, bottom - 1, 2)):
            for x in ((x0 - 1, x0 + 1) if i % 2 == 0 else (x0,)):
                R.poly(lace, [(x, y), (x + 1, y), (x + 1, y + 1), (x, y + 1)])
        c.img.paste(R.darkest("c3") + (255,), (0, 0), ImageChops.multiply(opening, alpha))
        c.img.paste(R.ramp3("c3")[1] + (255,), (0, 0), ImageChops.multiply(lace, alpha))
    elif pose.facing == "east":
        neck = R.Canvas.mask()
        R.ellipse(neck, ch[0] + 4.0, ch[1] - 2.0, 3.4, 2.6)
        c.img.paste((0, 0, 0, 0), (0, 0), neck)
    return R.finish(c.img, R.SLOTS["c3"] + [R.OUTLINE], R.darkest("c3"))


def neckerchief(pose):
    """A linen neckerchief (c4) tied at the throat, over the shirt and any
    waistcoat or bodice: a band round the neck and, in front, the two ends
    hanging in a point from a small knot. Cut by the head and by nearer
    hands."""
    c = R.Canvas()
    j = pose.j
    n, ch = j["neck"], j["chest"]
    m = R.Canvas.mask()
    knot = R.Canvas.mask()
    if pose.facing == "south":
        R.poly(m, [(ch[0] - 5.4, ch[1] - 2.4), (ch[0] + 5.4, ch[1] - 2.4), (ch[0] + 3.4, ch[1] + 1.0),
                   (ch[0] - 3.4, ch[1] + 1.0)])
        R.poly(m, [(ch[0] - 2.8, ch[1] + 0.5), (ch[0] + 2.8, ch[1] + 0.5), (ch[0], ch[1] + 7.4)])
        R.ellipse(knot, ch[0], ch[1] + 0.8, 2.1, 1.6)
    elif pose.facing == "north":
        R.poly(m, [(ch[0] - 5.4, ch[1] - 2.6), (ch[0] + 5.4, ch[1] - 2.6), (ch[0] + 4.0, ch[1] + 0.4),
                   (ch[0] - 4.0, ch[1] + 0.4)])
    else:
        R.limb(m, (n[0] - 1.8, n[1] + 1.0), (ch[0] + 3.4, ch[1] - 1.2), 3.0, 3.0)
        # The ends hang a pixel forward of the chest, painted as their own
        # piece (the knot below) so their shaded edge parts them from it.
        R.poly(knot, [(ch[0] + 3.4, ch[1] - 0.4), (ch[0] + 6.4, ch[1] - 0.4), (ch[0] + 7.6, ch[1] + 4.6),
                      (ch[0] + 4.0, ch[1] + 5.4)])
        R.ellipse(knot, ch[0] + 4.6, ch[1] - 0.6, 1.6, 1.4)
    cover = ImageChops.lighter(R.shape(pose, "head", 1.0), R.nearer_cover(pose, "neck"))
    m = ImageChops.subtract(m, cover)
    c.fill(m, R.ramp3("c4"), 1.2, 0.8)
    c.fill(ImageChops.subtract(knot, cover), R.ramp3("c4"), 0.8, 0.6)
    return R.finish(c.img, R.SLOTS["c4"] + [R.OUTLINE], R.darkest("c4"))


def gloves(pose):
    """Leather gloves (c4) over the hands, with a short cuff over the end of
    the sleeve. Each hand is cut only by what is nearer than it."""
    c = R.Canvas()
    for s in sorted(("l", "r"), key=lambda s: R.depth(pose, "hand_" + s)):
        h, e = pose.j["ha_" + s], pose.j["el_" + s]
        cuff_top = (h[0] + (e[0] - h[0]) * 0.3, h[1] + (e[1] - h[1]) * 0.3)
        cuff = R.Canvas.mask()
        R.limb(cuff, cuff_top, h, 4.6 * (0.88 if R.curved(pose) else 1.0) + 1.4, 4.2)
        cuff = ImageChops.subtract(cuff, R.nearer_cover(pose, "farm_" + s))
        hand = ImageChops.subtract(R.shape(pose, "hand_" + s, 0.4), R.nearer_cover(pose, "hand_" + s))
        c.fill(cuff, R.ramp3("c4"), 1.0, 0.6)
        # A dark edge round the cuff's top, so the glove's end shows against
        # a sleeve of the same lightness.
        n = math.hypot(h[0] - cuff_top[0], h[1] - cuff_top[1]) or 1.0
        ux, uy = (h[0] - cuff_top[0]) / n, (h[1] - cuff_top[1]) / n
        edge = R.Canvas.mask()
        R.limb(edge, cuff_top, (cuff_top[0] + ux * 0.8, cuff_top[1] + uy * 0.8), 5.0, 5.0)
        edge = ImageChops.multiply(edge, cuff)
        c.img.paste(R.ramp3("c4")[2] + (255,), (0, 0), edge)
        c.fill(hand, R.ramp3("c4"), 1.0, 0.6)
    return R.finish(c.img, R.SLOTS["c4"] + [R.OUTLINE], R.darkest("c4"))


def belt(pose):
    """A leather belt (c3) at the waist, over the shirt and the breeches'
    waistband: a band round the torso just above the hips, cut by nearer
    arms and hands, with an iron buckle (tool_metal) at the front facing
    south and at the side facing east."""
    c = R.Canvas()
    p = pose.j["pelvis"]
    band = R.Canvas.mask()
    R.poly(band, [(0, p[1] - 3.6), (R.CELL, p[1] - 3.6), (R.CELL, p[1] - 0.8), (0, p[1] - 0.8)])
    dressed(c, pose, ["torso"], "c3", 1.2, 1.0, 0.6, clip=band)
    if pose.facing != "north":
        alpha = c.img.getchannel("A")
        bx = p[0] if pose.facing == "south" else p[0] + 3.5
        buckle, hole = R.Canvas.mask(), R.Canvas.mask()
        R.poly(buckle, [(bx - 1.5, p[1] - 4.0), (bx + 1.5, p[1] - 4.0), (bx + 1.5, p[1] - 0.4), (bx - 1.5, p[1] - 0.4)])
        R.poly(hole, [(bx - 0.5, p[1] - 3.0), (bx + 0.5, p[1] - 3.0), (bx + 0.5, p[1] - 1.4), (bx - 0.5, p[1] - 1.4)])
        # The buckle: an iron frame (the tool_metal ramp, so it dyes as the
        # tools' iron does), its middle the strap again; only where the belt
        # itself shows (not behind a nearer hand).
        iron = R.ramp3("tool_metal")
        frame = ImageChops.multiply(ImageChops.subtract(buckle, hole), alpha)
        c.img.paste(iron[1] + (255,), (0, 0), frame)
        lit = R.Canvas.mask()
        R.poly(lit, [(bx - 1.5, p[1] - 4.0), (bx + 1.5, p[1] - 4.0), (bx + 1.5, p[1] - 3.0), (bx - 1.5, p[1] - 3.0)])
        c.img.paste(iron[0] + (255,), (0, 0), ImageChops.multiply(lit, frame))
    return R.finish(c.img, R.SLOTS["c3"] + R.SLOTS["tool_metal"][1:4] + [R.OUTLINE], R.darkest("c3"))


def waistcoat(pose):
    c = R.Canvas()
    j = pose.j
    # Down to just below the waist.
    clip = R.Canvas.mask()
    R.poly(clip, [(0, 0), (R.CELL, 0), (R.CELL, j["pelvis"][1] + 1.5), (0, j["pelvis"][1] + 1.5)])
    dressed(c, pose, ["torso"], "c3", 1.0, 2.8, 1.2, clip=clip)
    if pose.facing == "south":
        ch = j["chest"]
        # The open neck: the shirt shows in a V; buttons down the front.
        v = R.Canvas.mask(); R.poly(v, [(ch[0] - 3.6, ch[1] - 1.5), (ch[0] + 3.6, ch[1] - 1.5), (ch[0], ch[1] + 6)])
        c.img.paste((0, 0, 0, 0), (0, 0), v)
        # Buttons only where the waistcoat is painted: not past the hem, not
        # over a nearer hand.
        buttons = R.Canvas.mask()
        for i in range(4):
            R.poly(buttons, [(ch[0] - 0.5, ch[1] + 7 + i * 4), (ch[0] + 0.5, ch[1] + 7 + i * 4),
                             (ch[0] + 0.5, ch[1] + 8 + i * 4), (ch[0] - 0.5, ch[1] + 8 + i * 4)])
        buttons = ImageChops.multiply(buttons, c.img.getchannel("A"))
        c.img.paste(R.darkest("c3") + (255,), (0, 0), buttons)
    return R.finish(c.img, R.SLOTS["c3"] + [R.OUTLINE], R.darkest("c3"))


def apron(pose):
    """A linen apron (c4) tied at the waist over the skirt or breeches and
    the foot of a bodice or waistcoat, hanging in front to just below the
    knees. From behind only its band and the tie show."""
    c = R.Canvas()
    j = pose.j
    p = j["pelvis"]
    ramp = R.ramp3("c4")
    curved = R.curved(pose)
    top = p[1] - 1.6
    band = R.Canvas.mask()
    R.poly(band, [(0, top), (R.CELL, top), (R.CELL, top + 1.6), (0, top + 1.6)])
    if pose.facing == "north":
        # The band round the back of the waist, and a small bow at its middle.
        waist = ImageChops.multiply(R.grow(R.shape(pose, "torso", 1.2), 0.2), band)
        bow = R.Canvas.mask()
        R.ellipse(bow, p[0] - 1.6, top + 0.8, 1.6, 1.2)
        R.ellipse(bow, p[0] + 1.6, top + 0.8, 1.6, 1.2)
        R.poly(bow, [(p[0] - 0.6, top + 1.0), (p[0] + 0.6, top + 1.0), (p[0] + 1.4, top + 4.4), (p[0] - 1.4, top + 4.4)])
        c.fill(waist, ramp, 1.0, 0.6)
        c.fill(ImageChops.subtract(bow, R.nearer_cover(pose, "torso")), ramp, 0.8, 0.6)
        return R.finish(c.img, R.SLOTS["c4"] + [R.OUTLINE], R.darkest("c4"))
    knees = [j["kn_l"], j["kn_r"]]
    hem_y = max(k[1] for k in knees) + 3.4
    if pose.facing == "south":
        hw = 5.6 + 1.4 * curved
        # Kneeling or sitting (hips well down, as skirt_shape's test), the
        # hem a pixel narrower each side, over the bent legs.
        low = p[1] >= R.FEET - 14
        reach = 2.6 if low else 3.6
        pts = [(p[0] - hw, top), (p[0] + hw, top)]
        for k in knees:
            pts += [(k[0] - reach, hem_y), (k[0] + reach, hem_y)]
        pts += [(p[0] - hw - (0.0 if low else 1.0), hem_y), (p[0] + hw + (0.0 if low else 1.0), hem_y)]
    else:
        # Facing east: hung from the front of the waist, over the leading
        # knee; the band runs back round the waist.
        front = max(k[0] for k in knees)
        x0 = p[0] - 0.6
        pts = [(x0, top), (p[0] + 4.6 + 0.6 * curved, top), (front + 4.2, hem_y), (x0 - 0.6, hem_y)]
    m = R.Canvas.mask()
    R.poly(m, R.hull(pts))
    # Cut by the arms and hands nearer than the hips (never by the legs it
    # covers), as the skirt is.
    d = R.depth(pose, "pelvis")
    cover = R.Canvas.mask()
    for other in R.PARTS:
        if other not in LEG_PARTS and other not in ("torso", "pelvis") and R.depth(pose, other) > d:
            cover = ImageChops.lighter(cover, R.shape(pose, other, 1.6))
    m = ImageChops.subtract(m, cover)
    c.fill(m, ramp, 1.8, 1.0)
    # The waistband: a darker strip across the top, round the waist.
    waist = ImageChops.subtract(ImageChops.multiply(R.grow(R.shape(pose, "torso", 1.2), 0.2), band), cover)
    c.img.paste(ramp[2] + (255,), (0, 0), waist)
    if pose.facing == "south":
        # One soft fold down the middle.
        fold = R.Canvas.mask()
        R.poly(fold, [(p[0] - 0.4, top + 4.0), (p[0] + 0.6, top + 4.0), (p[0] + 0.8, hem_y - 1.0), (p[0] - 0.2, hem_y - 1.0)])
        c.img.paste(ramp[2] + (255,), (0, 0), ImageChops.multiply(fold, m))
    return R.finish(c.img, R.SLOTS["c4"] + [R.OUTLINE], R.darkest("c4"))


def breeches(pose):
    c = R.Canvas()
    # The thighs, ending just below the knee.
    dressed(c, pose, ["pelvis", "thigh_l", "thigh_r"], "c3", 0.7, 2.2, 1.2)
    return R.finish(c.img, R.SLOTS["c3"] + [R.OUTLINE], R.darkest("c3"))


LEG_PARTS = ("thigh_l", "shin_l", "foot_l", "thigh_r", "shin_r", "foot_r")


def skirt_shape(pose, inflate=1.2):
    """A petticoat's silhouette: hung from the waist and falling to the
    ankles, the hull of the waist, the hips and both legs, so it swings with
    the stride and drapes the lap when sitting. At least an A-line down to
    the hem under the hips, so it never clings to a standing leg."""
    j = pose.j
    p = j["pelvis"]
    east = pose.facing == "east"
    hw = (6.6 if east else 8.0) + (0.5 if east else 2.6) * R.curved(pose) + inflate
    leg = 4.6 + inflate                     # the cloth's reach past a knee or ankle
    hem_y = max(j["an_l"][1], j["an_r"][1]) - 0.6
    pts = [(p[0] - hw, p[1] - 3.0), (p[0] + hw, p[1] - 3.0),
           (p[0] - hw - 0.8, p[1] + 3.0), (p[0] + hw + 0.8, p[1] + 3.0)]
    # Kneeling or sitting: the hips are well down from standing (68), and the
    # skirt pools round the knees instead of hanging as an A-line.
    low = p[1] >= R.FEET - 14
    if east:
        # Fuller behind than before, as the cloth falls from the hips.
        pts += [(p[0] - hw - 2.4, hem_y), (p[0] + hw + 1.6, hem_y)]
    elif not low:
        # The hem sways toward the planted leg as the other lifts: a pixel
        # either way across the stride, the lifted side's hem a little higher.
        lift = j["an_l"][1] - j["an_r"][1]
        sway = 0.45 * lift
        pts += [(p[0] - hw - 3.0 + sway, hem_y - (0.8 if lift < -1 else 0.0)),
                (p[0] + hw + 3.0 + sway, hem_y - (0.8 if lift > 1 else 0.0))]
    knee = leg * (0.8 if low and not east else 1.0)
    bottom = []
    for s in ("l", "r"):
        k, a = j["kn_" + s], j["an_" + s]
        # All round the knee (a bent knee juts out in any direction); at the
        # ankle only sideways and above, so the hem stops over the shoe.
        # Pooled on the ground, the cloth's outer edge sits a pixel in from
        # the knee ring, so the hem follows the knees and not a platform.
        kx = k[0] + (1.0 if k[0] < p[0] else -1.0) * (low and not east)
        ring = [(kx + knee * math.cos(t), k[1] + knee * math.sin(t)) for t in (i * math.pi / 4 for i in range(8))]
        pts += ring
        bottom += ring
        if east:
            # Facing east the stride is pulled in toward the hips, so the hem
            # sweeps after the leading foot instead of kicking out to it.
            ax = p[0] + (a[0] - p[0]) * 0.7
            pts += [(ax - leg * 0.8, a[1] - 0.6), (ax + leg * 0.8, a[1] - 1.4)]
        else:
            pts += [(a[0] - leg, a[1] - 0.6), (a[0] + leg, a[1] - 0.6)]
    if low and not east:
        # Gathered on the ground: the hem dips a little in the middle instead
        # of lying in one flat line.
        pts.append((p[0], max(y for _, y in bottom) + 0.8))
    m = R.Canvas.mask()
    R.poly(m, R.hull(pts))
    # A rounded waist, not a corner, where it meets the bodice.
    R.ellipse(m, p[0], p[1] - 1.0, hw, 2.6)
    return m


def skirt(pose):
    """A long petticoat (c3) from the waist to the ankles, over the shirt's
    tail and under a bodice. It is cut only by nearer arms and hands (and the
    head), never by the legs it covers."""
    c = R.Canvas()
    m = skirt_shape(pose)
    d = R.depth(pose, "pelvis")
    cover = R.Canvas.mask()
    for other in R.PARTS:
        if other not in LEG_PARTS and other not in ("torso", "pelvis") and R.depth(pose, other) > d:
            cover = ImageChops.lighter(cover, R.shape(pose, other, 1.6))
    m = ImageChops.subtract(m, cover)
    c.fill(m, R.ramp3("c3"), 2.6, 1.2)
    if pose.facing != "east":
        # Two soft folds falling from the hips to the hem.
        p = pose.j["pelvis"]
        hem_y = max(pose.j["an_l"][1], pose.j["an_r"][1]) - 1.0
        folds = R.Canvas.mask()
        for s in (-1, 1):
            R.poly(folds, [(p[0] + s * 3.0, p[1] + 5), (p[0] + s * 3.8, p[1] + 5),
                           (p[0] + s * 6.4, hem_y), (p[0] + s * 5.0, hem_y)])
        folds = ImageChops.multiply(folds, m)
        c.img.paste(R.ramp3("c3")[2] + (255,), (0, 0), folds)
    return R.finish(c.img, R.SLOTS["c3"] + [R.OUTLINE], R.darkest("c3"))


def stockings(pose):
    c = R.Canvas()
    dressed(c, pose, ["shin_l", "shin_r"], "c3", 0.3, 1.6, 1.0)
    return R.finish(c.img, R.SLOTS["c3"] + [R.OUTLINE], R.darkest("c3"))


def shoes(pose):
    c = R.Canvas()
    dressed(c, pose, ["foot_l", "foot_r"], "c4", 0.5, 1.2, 0.8)
    return R.finish(c.img, R.SLOTS["c4"] + [R.OUTLINE], R.darkest("c4"))


def buckled_shoes(pose):
    """Shoes (c4) with an iron buckle (tool_metal) on the instep: on top of
    the foot facing south, at its front facing east, not seen from behind."""
    c = R.Canvas()
    dressed(c, pose, ["foot_l", "foot_r"], "c4", 0.5, 1.2, 0.8)
    if pose.facing != "north":
        alpha = c.img.getchannel("A")
        iron = R.ramp3("tool_metal")
        for s in ("l", "r"):
            a = pose.j["an_" + s]
            x, y = (a[0] + 2.2, a[1] + 0.6) if pose.facing == "east" else (a[0], a[1] + 1.0)
            b = R.Canvas.mask()
            R.poly(b, [(x - 1.6, y - 0.8), (x + 1.6, y - 0.8), (x + 1.6, y + 1.0), (x - 1.6, y + 1.0)])
            b = ImageChops.multiply(ImageChops.subtract(b, R.nearer_cover(pose, "foot_" + s)), alpha)
            # A muted iron face with a dark lower edge, so it reads as metal
            # and not as the shoe's own highlight.
            c.img.paste(iron[1] + (255,), (0, 0), b)
            edge = R.Canvas.mask()
            R.poly(edge, [(x - 1.6, y + 0.2), (x + 1.6, y + 0.2), (x + 1.6, y + 1.0), (x - 1.6, y + 1.0)])
            c.img.paste(iron[2] + (255,), (0, 0), ImageChops.multiply(edge, b))
    return R.finish(c.img, R.SLOTS["c4"] + R.SLOTS["tool_metal"][1:4] + [R.OUTLINE], R.darkest("c4"))


def boots(pose, cuff=False):
    """Tall boots (c4) from the knee to the foot, worn over the breeches;
    with cuff, the tops turned down in a wider, lighter band (the lining
    showing)."""
    c = R.Canvas()
    ramp = R.ramp3("c4")
    w0, w1 = R.WIDTH["shin"]
    for s in sorted(("l", "r"), key=lambda s: R.depth(pose, "shin_" + s)):
        k, a = pose.j["kn_" + s], pose.j["an_" + s]
        top = (k[0] + (a[0] - k[0]) * 0.05, k[1] + (a[1] - k[1]) * 0.05)
        # The shaft and the foot each cut by what is nearer than it (the
        # foot is nearer than its own shin, so one cut would remove it).
        leg = R.Canvas.mask()
        R.limb(leg, top, a, w0 + 1.8, w1 + 1.4)
        leg = ImageChops.subtract(leg, R.nearer_cover(pose, "shin_" + s))
        foot = ImageChops.subtract(R.shape(pose, "foot_" + s, 0.8), R.nearer_cover(pose, "foot_" + s))
        # Cuffed boots: the shaft a step darker, so the light turned-down
        # band stands clear of it.
        full = R.SLOTS["c4"]
        c.fill(ImageChops.lighter(leg, foot), [full[1], full[2], full[3]] if cuff else ramp, 1.6, 1.0)
        if cuff:
            # A flat-ended strip across the boot top (a limb's round ends
            # would make so short a band a disc, read as a kneepad).
            # The shin is only a few pixels long at this scale, so the cuff
            # is a fixed 2.6 px high, riding from just over the knee.
            dx, dy = a[0] - k[0], a[1] - k[1]
            n = math.hypot(dx, dy) or 1.0
            ux, uy = dx / n, dy / n
            hi = (k[0] - ux * 1.0, k[1] - uy * 1.0)
            low = (hi[0] + ux * 2.6, hi[1] + uy * 2.6)
            px, py = -uy * (w0 + 3.2) / 2, ux * (w0 + 3.2) / 2
            band = R.Canvas.mask()
            R.poly(band, [(hi[0] + px, hi[1] + py), (low[0] + px, low[1] + py),
                          (low[0] - px, low[1] - py), (hi[0] - px, hi[1] - py)])
            band = ImageChops.subtract(band, R.nearer_cover(pose, "shin_" + s))
            # Lighter (the lining) with a dark fold line along its lower edge.
            c.fill(band, [full[0], full[0], full[3]], 1.0, 0.4)
    return R.finish(c.img, R.SLOTS["c4"] + [R.OUTLINE], R.darkest("c4"))


def cuffed_boots(pose):
    return boots(pose, cuff=True)


# Wardrobe order, bottom to top: the stacking contract, one entry per packed
# layer sheet. The cloak's back half is drawn under the body (an outfit marks
# it behind); the other hair styles, the accessories and the hats come from
# their own modules.
ORDER = ([("cloak_back", _O.cloak_back), ("body", body), ("stockings", stockings), ("shoes", shoes),
          ("buckled_shoes", buckled_shoes), ("breeches", breeches), ("boots", boots),
          ("cuffed_boots", cuffed_boots), ("shirt", shirt), ("belt", belt), ("skirt", skirt), ("bodice", bodice),
          ("waistcoat", waistcoat), ("apron", apron), ("cloak", _O.cloak), ("cape", _O.cape),
          ("neckerchief", neckerchief), ("gloves", gloves), ("beard", _H.beard), ("hair", hair_collar)]
         + [(name, _H.layer(style)) for name, style in _H.STYLES]
         + [("coif", _A.coif), ("spectacles", _A.spectacles)]
         + _T.STYLES)
