"""SCRATCH, LLM-1638: cuts the painted letters to 192 px and makes a candle glow behind each,
as tools/landscape-art/pointer.py does for the pointer. python cut_letters.py. horse.png is our own horse, enlarged, as an example of another thing."""
import os
from PIL import Image, ImageFilter
HERE = os.path.dirname(os.path.abspath(__file__))
SIZE, LETTER = 288, 192     # the canvas has room for the glow; both pictures share it
PAINTINGS = os.path.join(HERE, "..", "..", "..", "tools", "landscape-art", "paintings")
HORSE = os.path.join(HERE, "..", "..", "assets", "horse-cart", "horse.png")
for name in ("letter", "scroll", "horse"):
    if name == "horse":
        im = Image.open(HORSE).convert("RGBA").crop((315, 0, 359, 37))
        im = im.resize((im.width * 6, im.height * 6), Image.NEAREST)
    else:
        im = Image.open(os.path.join(PAINTINGS, "%s.webp" % name)).convert("RGBA")
    im = im.crop(im.getchannel("A").point(lambda v: 255 if v > 24 else 0).getbbox())
    im = im.convert("RGBa"); k = LETTER / max(im.size)
    im = im.resize((round(im.width * k), round(im.height * k)), Image.LANCZOS).convert("RGBA")
    out = Image.new("RGBA", (SIZE, SIZE)); out.paste(im, ((SIZE - im.width) // 2, (SIZE - im.height) // 2))
    out.save(os.path.join(HERE, "%s.png" % name), optimize=True)
    a = out.getchannel("A").filter(ImageFilter.MaxFilter(9)).filter(ImageFilter.GaussianBlur(17)).point(lambda v: min(255, int(v * 1.15)))
    glow = Image.new("RGBA", (SIZE, SIZE), (255, 178, 74, 0)); glow.putalpha(a)
    glow.save(os.path.join(HERE, "%s-glow.png" % name), optimize=True)
