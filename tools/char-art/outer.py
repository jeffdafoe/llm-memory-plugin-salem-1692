"""Outer wear of the character rig (LLM-966): the cloak and the shoulder cape.

A cloak is two layers. cloak_back is the half behind the body (stacked
under the body layer, the old rig's "behind" layers); it shows only round
the body's silhouette: between the legs, beside the arms. cloak is the half
in front: the panels falling from the shoulders over the arms, open down the
middle facing south, the whole back facing north, the near side facing
east. A cape is a short cloak to the elbows, worn over the shoulders.
Both are c3, cut only by nearer hands and forearms.
"""
from PIL import ImageChops

import rig as R


def _hands_cover(pose):
    """Hands, and forearms held out in front, nearer than the cloak. A
    forearm hanging at the side (depth 0.6 facing south) stays inside it."""
    cover = R.Canvas.mask()
    for part in ("farm_l", "hand_l", "farm_r", "hand_r"):
        if R.depth(pose, part) > 0.65:
            cover = ImageChops.lighter(cover, R.shape(pose, part, 1.6))
    return cover


def _hem_y(pose):
    j = pose.j
    return max(j["kn_l"][1], j["kn_r"][1]) + 3.0


def _paint(masks, pose, slot="c3"):
    c = R.Canvas()
    cover = _hands_cover(pose)
    for m in masks:
        c.fill(ImageChops.subtract(m, cover), R.ramp3(slot), 2.4, 1.2)
    return R.finish(c.img, R.SLOTS[slot] + [R.OUTLINE], R.darkest(slot))


def cloak_back(pose):
    j = pose.j
    ch, p = j["chest"], j["pelvis"]
    hem = _hem_y(pose)
    m = R.Canvas.mask()
    if pose.facing == "south":
        R.poly(m, [(ch[0] - 12.0, ch[1] - 1.5), (ch[0] + 12.0, ch[1] - 1.5), (p[0] + 15.0, hem), (p[0] - 15.0, hem)])
    elif pose.facing == "east":
        # Facing east the cloak's far side shows a little in front of the
        # body, at the hem.
        R.poly(m, [(ch[0] + 1.0, ch[1]), (ch[0] + 4.0, ch[1] + 4.0), (p[0] + 7.0, hem), (p[0] - 2.0, hem)])
    else:
        return R.finish(R.Canvas().img, R.SLOTS["c3"] + [R.OUTLINE], R.darkest("c3"))
    return _paint([m], pose)


def cloak(pose):
    j = pose.j
    ch, p = j["chest"], j["pelvis"]
    hem = _hem_y(pose)
    masks = []
    if pose.facing == "south":
        for k in (-1, 1):
            panel = R.Canvas.mask()
            R.poly(panel, [(ch[0] + k * 3.2, ch[1] - 2.6), (ch[0] + k * 12.6, ch[1] - 0.6), (ch[0] + k * 14.4, ch[1] + 6.0),
                           (p[0] + k * 15.0, hem), (p[0] + k * 5.0, hem), (ch[0] + k * 4.6, ch[1] + 5.0)])
            masks.append(panel)
    elif pose.facing == "north":
        back = R.Canvas.mask()
        R.poly(back, [(ch[0] - 12.6, ch[1] - 2.0), (ch[0] + 12.6, ch[1] - 2.0), (p[0] + 15.0, hem), (p[0] - 15.0, hem)])
        masks.append(back)
    else:
        side = R.Canvas.mask()
        # Back far enough to take in the far arm's swing behind the back.
        R.poly(side, [(ch[0] + 2.0, ch[1] - 2.6), (ch[0] - 7.0, ch[1] - 1.6), (ch[0] - 9.6, ch[1] + 6.0),
                      (p[0] - 12.0, hem), (p[0] + 4.0, hem), (ch[0] + 4.4, ch[1] + 6.0)])
        masks.append(side)
    return _paint(masks, pose)


def cape(pose):
    """A shoulder cape to the elbows, over the cloak or the clothes: the hull
    of the shoulders, the elbows and a point at the centre front."""
    import layers as L
    j = pose.j
    ch = j["chest"]
    pts = [(ch[0] - 3.4, ch[1] - 3.0), (ch[0] + 3.4, ch[1] - 3.0)]
    if pose.facing == "east":
        for s in ("l",):
            pts += [(j["sh_" + s][0] + 3.0, j["sh_" + s][1]), (j["el_" + s][0] + 2.6, j["el_" + s][1] + 1.0),
                    (j["el_" + s][0] - 4.0, j["el_" + s][1] + 1.0)]
        pts += [(ch[0] - 7.0, ch[1] - 1.0), (ch[0] - 7.4, ch[1] + 8.0), (ch[0] + 5.0, ch[1] + 7.0)]
    else:
        for s in ("l", "r"):
            out = 1 if j["sh_" + s][0] > ch[0] else -1
            pts += [(j["sh_" + s][0] + out * 2.6, j["sh_" + s][1] + 0.5),
                    (j["el_" + s][0] + out * 2.4, j["el_" + s][1] + 0.5)]
        pts.append((ch[0], ch[1] + 10.0))
    m = R.Canvas.mask()
    R.poly(m, L.hull(pts))
    if pose.facing == "south":
        # The opening at the throat.
        v = R.Canvas.mask()
        R.poly(v, [(ch[0] - 2.4, ch[1] - 3.2), (ch[0] + 2.4, ch[1] - 3.2), (ch[0], ch[1] + 2.0)])
        m = ImageChops.subtract(m, v)
    return _paint([m], pose)
