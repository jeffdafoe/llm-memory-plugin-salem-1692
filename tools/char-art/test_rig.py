"""Tests for the character rig (LLM-966).

    python -m unittest discover tools/char-art
"""
import os
import sys
import unittest

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

from PIL import Image, ImageDraw  # noqa: E402

import layers as L  # noqa: E402
import poses as P   # noqa: E402
import rig as R     # noqa: E402


class FinishTest(unittest.TestCase):
    def test_partly_covered_pixel_keeps_its_colour(self):
        # A frame pixel half covered by the darkest c3 must snap to that
        # colour. resize() already returns straight alpha; dividing by alpha
        # again doubled the colour and snapped it to a lighter step.
        dark = R.SLOTS["c3"][2]
        big = Image.new("RGBA", (R.CELL * R.S, R.CELL * R.S), (0, 0, 0, 0))
        x0, y0 = 40 * R.S, 40 * R.S
        ImageDraw.Draw(big).rectangle((x0, y0, x0 + R.S // 2 - 1, y0 + R.S - 1), fill=dark + (255,))
        out = R.finish(big, R.SLOTS["c3"] + [R.OUTLINE])
        self.assertEqual(out.getpixel((40, 40)), dark + (255,))


class WaistcoatButtonsTest(unittest.TestCase):
    def setUp(self):
        self.base = P.frame_base()
        self.cx = int(R.CX - 0.5)          # the buttons' pixel column

    def test_no_button_below_the_hem(self):
        # The hem clip ends 1.5 px below the pelvis; under it is at most the
        # outline row. The last button used to start half a pixel below the
        # hem, with its own outline under that.
        pose = P.stand("south")
        im = L.waistcoat(pose)
        below = int(self.base["pelvis_y"] + 1.5) + 2
        for y in range(below, R.CELL):
            self.assertEqual(im.getpixel((self.cx, y))[3], 0, "row %d" % y)

    def test_no_button_over_a_nearer_hand(self):
        # A hand held over the second button: the waistcoat is cut round the
        # hand there, buttons included.
        chest = self.base["chest_y"]
        pose = P.stand("south", arms={"r": {"el": (R.CX - 8, chest + 10), "ha": (R.CX, chest + 11.5)}})
        im = L.waistcoat(pose)
        self.assertEqual(im.getpixel((self.cx, int(chest + 11)))[3], 0)


class AsFigureTest(unittest.TestCase):
    def test_fitted_pose_owns_its_dicts_and_masks(self):
        pose = P.stand("south", depth={"hand_r": 1.0})
        pose.extra["tool"] = "axe"
        fitted = R.as_figure(pose, "curved")
        fitted.extra["tool"] = "mug"
        fitted.depth["hand_r"] = 2.0
        self.assertEqual(pose.extra["tool"], "axe")
        self.assertEqual(pose.depth["hand_r"], 1.0)
        R.shape(fitted, "torso", 0.0)
        self.assertEqual(pose.masks, {})

    def test_curved_arms_move_in_front_and_back_only(self):
        for facing, moved in (("south", True), ("north", True), ("east", False)):
            pose = P.stand(facing)
            fitted = R.as_figure(pose, "curved")
            cx = pose.j["chest"][0]
            for k in ("sh_l", "el_l", "ha_l", "sh_r", "el_r", "ha_r"):
                before = abs(pose.j[k][0] - cx)
                after = abs(fitted.j[k][0] - cx)
                self.assertAlmostEqual(before - after, R.ARM_IN if moved else 0.0, msg=facing + " " + k)


class CheckPackTest(unittest.TestCase):
    def test_a_cell_outside_the_sheet_is_an_error(self):
        import check_pack as CP
        sheet = Image.new("RGBA", (4 * 8, 2 * 8))      # 4 columns, 2 rows of 8 px
        self.assertEqual(CP.cut(sheet, 7, 8, 4).size, (8, 8))
        for n in (8, -1):
            with self.assertRaises(ValueError):
                CP.cut(sheet, n, 8, 4)
        with self.assertRaises(ValueError):
            CP.cut(sheet, 0, 8, 3)                      # not 3 columns wide
        with self.assertRaises(ValueError):
            CP.cut(Image.new("RGBA", (4, 8)), 0, 8)     # narrower than a cell

    def test_pieces_counts_separate_parts(self):
        import check_pack as CP
        im = Image.new("RGBA", (10, 10))
        for x, y in ((1, 1), (2, 1), (2, 2), (7, 7)):
            im.putpixel((x, y), (0, 0, 0, 255))
        self.assertEqual(CP.pieces(im), [3, 1])
        im.putpixel((3, 3), (0, 0, 0, 255))      # diagonal only: still apart
        self.assertEqual(CP.pieces(im), [3, 1, 1])

    def test_south_kneel_holds_together(self):
        # The raised forearms cut the neck; with the head at standing height
        # it floated clear of the body in every outfit.
        import check_pack as CP
        import preview as V
        import work_poses as W
        pose = W.ANIMATIONS["kneel"][0]("south")[0][0]
        for outfit, fig in ((V.OUTFIT, "straight"), (V.WOMAN, "curved")):
            self.assertEqual(len(CP.pieces(V.character(pose, outfit, fig))), 1, fig)

    def test_an_empty_frame_is_not_one_piece(self):
        import check_pack as CP
        self.assertEqual(CP.pieces(Image.new("RGBA", (10, 10))), [])

    def test_tool_radius_is_symmetric_about_a_fractional_point(self):
        import check_pack as CP
        # x = 10.9: pixel 12 (centre 12.5) is 1.6 px away and counts; pixel 8
        # (centre 8.5) is 2.4 px away and does not.
        right = Image.new("L", (20, 20), 0); right.putpixel((12, 10), 255)
        left = Image.new("L", (20, 20), 0); left.putpixel((8, 10), 255)
        self.assertTrue(CP.near_opaque(right, 10.9, 10.5))
        self.assertFalse(CP.near_opaque(left, 10.9, 10.5))


class CheckPackRunTest(unittest.TestCase):
    """check() run on the south idle frame of a doctored copy of the
    committed pack (client/assets/characters), which must be current with
    the painter: a repack is part of any art change."""

    PACK = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "..", "client", "assets", "characters")

    def _run(self, blank):
        import contextlib
        import io
        import shutil
        import tempfile
        import check_pack as CP
        with tempfile.TemporaryDirectory() as d:
            shutil.copy(os.path.join(self.PACK, "rig.json"), d)
            shutil.copytree(os.path.join(self.PACK, "layers"), os.path.join(d, "layers"),
                            ignore=shutil.ignore_patterns("*.import"))
            for sheet in blank:
                path = os.path.join(d, "layers", sheet)
                im = Image.open(path).convert("RGBA")
                im.paste((0, 0, 0, 0), (0, 0, 128, 128))     # cell 0: south idle
                im.save(path)
            out = io.StringIO()
            with contextlib.redirect_stdout(out):
                bad = CP.check(d, names=["south_idle"])
        return bad, out.getvalue()

    def test_the_committed_pack_passes(self):
        bad, out = self._run([])
        self.assertEqual(bad, 0, out)

    def test_a_blank_packed_skirt_cell_fails(self):
        bad, out = self._run(["skirt.png"])
        self.assertGreater(bad, 0)
        self.assertIn("MISMATCH woman south_idle 0 straight", out)

    def test_an_empty_frame_fails_as_not_one_piece(self):
        # Every sheet the man's outfit reads blanked: the rebuilt frame is
        # empty, which must fail as not one piece (len != 1), not pass as
        # "not more than one".
        import preview as V
        bad, out = self._run([name + ".png" for name in V.OUTFIT])
        self.assertIn("FIGURE NOT ONE PIECE man south_idle 0 straight []", out)


class CloakTest(unittest.TestCase):
    def _forearm_covered(self, pose, side):
        import outer as O
        j = pose.j
        mid = ((j["el_" + side][0] + j["ha_" + side][0]) / 2, (j["el_" + side][1] + j["ha_" + side][1]) / 2)
        return O.cloak(pose).getpixel((int(mid[0]), int(mid[1])))[3] > 0

    def test_a_hanging_forearm_stays_under_the_cloak(self):
        # Facing south a forearm hanging at the side (depth 0.6) is inside
        # the cloak: the cloak is painted over it.
        pose = P.idle("south")
        self.assertTrue(self._forearm_covered(pose, "l"))
        self.assertTrue(self._forearm_covered(pose, "r"))

    def test_a_raised_forearm_shows_over_the_cloak(self):
        # The chop's raised arms are held out in front (depth 1.2): the
        # cloak is cut round them.
        import work_poses as W
        pose = W.ANIMATIONS["chop"][0]("south")[2][0]
        self.assertGreater(R.depth(pose, "farm_l"), 0.65)
        self.assertFalse(self._forearm_covered(pose, "l"))


if __name__ == "__main__":
    unittest.main()
