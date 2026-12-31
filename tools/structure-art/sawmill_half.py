"""The half-sold stacks of the sawmill's yard (LLM-1669), out of the paintings of the full
and the nearly sold out one. They were painted in one place, so the pieces fit on each
other and nothing jumps from step to step. sawmill.py uses it.

Every shape is an outline on the paintings, px of the painting.
"""

import numpy as np
from PIL import Image, ImageChops, ImageDraw, ImageFilter


def outline(size, shapes, soft=0):
    m = Image.new("L", size, 0)
    d = ImageDraw.Draw(m)
    for s in shapes:
        d.polygon(s, fill=255)
    return m.filter(ImageFilter.GaussianBlur(soft)) if soft else m


def cut(im, shapes, soft=0):
    out = im.copy()
    out.putalpha(ImageChops.multiply(im.getchannel("A"), outline(im.size, shapes, soft)))
    return out


# ---------------------------------------------------------------- boards

LAYERS = 101                        # three layers of the full stack
# The top layer of the low stack with its sticks, without the timbers under it.
DECK = [(150, 560), (222, 525), (240, 500), (446, 418), (470, 400), (664, 312), (684, 300), (790, 270), (1010, 385), (1000, 413), (997, 414), (388, 711),
    (322, 692), (322, 683), (300, 684), (266, 663), (232, 633), (168, 608)]
LEANING = [(150, 508), (178, 518), (186, 560), (203, 510), (211, 505), (232, 511), (264, 528), (262, 598), (276, 606), (240, 792), (188, 782), (188, 760),
    (130, 738), (165, 600), (114, 698), (92, 690)]
STONES = [
    [(345, 350), (362, 328), (405, 312), (445, 318), (485, 326), (503, 360), (497, 385), (452, 402), (390, 392), (350, 372)],
    [(714, 180), (724, 158), (775, 141), (828, 146), (858, 172), (866, 205), (812, 232), (768, 216), (726, 205)]]


def boards(full, low):
    """The lower four layers of the full stack, and on them the low one's top layer. The
    stones come down with it."""
    size = full.size
    deck = ImageChops.offset(cut(low, [DECK]), 0, -LAYERS)
    there = np.array(deck.getchannel("A")) > 128
    left = there.any(0).argmax()
    a = np.array(full)
    for x in range(size[0]):
        if there[:, x].any():
            foot = size[1] - 1 - there[::-1, x].argmax()
        else:                                                   # beside it: the ends that stick out, below the fifth layer
            foot = 500 if x < left else round(311 + (x - 997) * 0.45)
        a[:max(0, foot - 3), x, 3] = 0
    out = Image.fromarray(a, "RGBA")
    out.alpha_composite(deck)
    for s in STONES:
        dark = ImageChops.offset(outline(size, [s]), 9, LAYERS + 8).filter(ImageFilter.GaussianBlur(5)).point(lambda v: v * 0.38)
        shade = Image.new("RGBA", size, (60, 38, 20, 255))
        shade.putalpha(ImageChops.multiply(dark, deck.getchannel("A")))
        out.alpha_composite(shade)
        out.alpha_composite(ImageChops.offset(cut(full, [s], 1), 0, LAYERS))
    out.alpha_composite(cut(full, [LEANING]))
    return out


# ---------------------------------------------------------------- firewood

ROWS = 66                           # how much higher than the low rick
RICK = [(133, 572), (172, 566), (190, 560), (228, 545), (262, 536), (300, 538), (880, 258), (1000, 308), (998, 385), (905, 428), (860, 456), (700, 530),
    (560, 592), (430, 668), (340, 708), (275, 748), (236, 748), (133, 690)]
# What stands before the rick: the stakes, the axe and its block.
BEFORE = [
    [(127, 468), (142, 456), (157, 468), (165, 708), (139, 708)],
    [(138, 588), (152, 602), (92, 734), (66, 728)],
    [(202, 505), (216, 492), (230, 505), (238, 748), (209, 748)],
    [(204, 626), (222, 630), (170, 778), (144, 772)],
    [(987, 145), (1001, 134), (1015, 145), (1009, 376), (995, 376)],
    [(893, 372), (925, 356), (944, 374), (1055, 288), (1074, 296), (1070, 312), (1000, 352), (958, 390), (966, 410), (1000, 412), (1012, 560), (858,
     560), (872, 412), (912, 408)]]


def firewood(full, low):
    """The low rick lifted, and under it the face of the full one."""
    a = np.array(cut(low, [RICK]))
    hidden = np.array(outline(low.size, BEFORE)) > 0
    a[..., 3] = np.where((a[..., 3] >= 160) & ~hidden, a[..., 3], 0)
    top = ImageChops.offset(Image.fromarray(a, "RGBA"), 0, -ROWS)
    there = np.array(top)[..., 3] > 128
    out, face = np.array(low), np.array(full)
    for x in np.nonzero(there.any(0))[0]:
        y = there[:, x].argmax() + 2
        out[y:, x] = face[y:, x]
    out = Image.fromarray(out, "RGBA")
    out.alpha_composite(top)
    out.alpha_composite(cut(low, BEFORE))
    return out


# ---------------------------------------------------------------- logs

PINE = [(368, 300), (385, 262), (430, 245), (500, 272), (560, 300), (610, 292), (622, 312), (1000, 470), (1053, 500), (1053, 580), (995, 604), (940,
    592), (640, 470), (590, 430), (560, 430), (540, 428), (520, 415), (368, 350)]
BIRCH = [(248, 390), (255, 345), (300, 322), (425, 372), (430, 360), (458, 360), (480, 398), (580, 430), (735, 490), (780, 485), (785, 515), (905, 560),
    (915, 610), (885, 670), (830, 655), (765, 615), (715, 648), (705, 628), (735, 602), (600, 545), (480, 498), (410, 470), (362, 485), (352, 465),
    (385, 450), (255, 415)]
HANDLE = [(500, 600), (575, 396), (608, 402), (540, 610)]       # where it crosses the birch
STAKES = [
    [(520, 128), (565, 128), (550, 300), (510, 300)],
    [(905, 288), (955, 288), (930, 450), (890, 450)]]
# The near log with its stake and the cant hook.
NEAR = [[(98, 470), (106, 425), (150, 388), (190, 394), (250, 424), (330, 464), (560, 570), (584, 572), (590, 600), (655, 638), (700, 638), (728, 690),
    (715, 740), (660, 782), (610, 768), (480, 694), (300, 602), (104, 512)],
    [(180, 360), (200, 352), (222, 360), (242, 592), (202, 592)]] + [
    [(577, 403), (588, 400), (604, 409), (474, 727), (441, 723)],
    [(430, 725), (445, 715), (480, 728), (500, 755), (575, 762), (560, 785), (505, 785), (440, 768)]]
ENDS = [
    [(735, 655), (745, 610), (775, 582), (812, 574), (842, 590), (846, 640), (828, 690), (790, 720), (752, 716)],
    [(842, 600), (855, 560), (890, 536), (925, 532), (950, 550), (950, 600), (930, 640), (890, 662), (850, 650)],
    [(945, 560), (955, 515), (990, 482), (1030, 476), (1055, 500), (1050, 560), (1020, 598), (985, 604), (950, 596)]]
SMALL_END = [(907, 500), (916, 474), (940, 466), (958, 484), (952, 518), (932, 529), (912, 520)]
WAY = np.array([0.931, 0.364])      # the way the logs lie
PINE_END, BIRCH_END = (1007, 543), (872, 613)


def laid(im, end, at, long=1.0, thick=1.0):
    """The log with its sawn end moved from end to at, longer and thicker by these."""
    across = np.array([-WAY[1], WAY[0]])
    back = np.outer(WAY, WAY) / long + np.outer(across, across) / thick
    off = np.array(end) - back @ np.array(at)
    return im.transform(im.size, Image.AFFINE, (*back[0], off[0], *back[1], off[1]), Image.BICUBIC)


def browner(im, light):
    """The pine as an oak in the shade of the others."""
    a = np.array(im).astype(float)
    grey = a[..., :3].mean(-1, keepdims=True)
    a[..., :3] = np.clip((0.35 * a[..., :3] + 0.65 * grey * np.array([1.16, 0.97, 0.76])) * light, 0, 255)
    return Image.fromarray(a.astype("uint8"), "RGBA")


def logs(full, low):
    """Two tiers of the full pile's three. The bottom one is the full pile's own ends with
    logs behind them; the pine, the birch and a thin one lie on it."""
    pine, birch = cut(low, [PINE]), cut(low, [BIRCH])
    # Bark from beside it where the handle crossed the birch.
    bark = ImageChops.offset(birch, 62, 24)
    birch.paste(bark, (0, 0), ImageChops.multiply(outline(low.size, [HANDLE], 1.5), bark.getchannel("A")))
    out = cut(low, STAKES)
    out.alpha_composite(browner(pine, 0.9))
    out.alpha_composite(laid(browner(pine, 0.78), PINE_END, (893, 596), 0.95))
    out.alpha_composite(laid(browner(pine, 0.72), PINE_END, (785, 648), 0.95))
    out.alpha_composite(cut(full, ENDS))
    out.alpha_composite(laid(browner(pine, 0.85), PINE_END, (933, 498), 0.88, 0.6))
    out.alpha_composite(cut(full, [SMALL_END]))
    out.alpha_composite(laid(birch, BIRCH_END, (832, 508), 0.9, 1.15))
    out.alpha_composite(laid(pine, PINE_END, (705, 580), 0.88))
    # Without the crumbs of birch bark that lay beside the near log.
    near = np.array(cut(low, NEAR))
    near[..., 3][near[..., :3].min(-1) > 150] = 0
    out.alpha_composite(Image.fromarray(near, "RGBA"))
    return out


HALF = {"logs": logs, "boards": boards, "firewood": firewood}
