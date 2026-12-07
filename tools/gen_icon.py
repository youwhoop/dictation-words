# 生成启动图标（各密度 mipmap/ic_launcher.png）
from PIL import Image, ImageDraw, ImageFont
import os

BASE = os.path.join(os.path.dirname(__file__), "..", "app", "src", "main", "res")

def make_icon(size):
    img = Image.new("RGBA", (size, size), (0, 0, 0, 0))
    d = ImageDraw.Draw(img)
    d.rounded_rectangle([0, 0, size - 1, size - 1], radius=size // 5, fill=(74, 111, 165, 255))
    pad = size // 8
    d.ellipse([pad, pad, size - pad, size - pad], outline=(232, 239, 248, 255), width=max(2, size // 32))
    try:
        font = ImageFont.truetype("/usr/share/fonts/opentype/noto/NotoSerifCJK-Bold.ttc", int(size * 0.42))
        text = "听写"
    except Exception:
        font = ImageFont.truetype("/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf", int(size * 0.42))
        text = "Aa"
    bbox = d.textbbox((0, 0), text, font=font)
    w, h = bbox[2] - bbox[0], bbox[3] - bbox[1]
    d.text(((size - w) / 2 - bbox[0], (size - h) / 2 - bbox[1]), text, font=font, fill=(255, 255, 255, 255))
    return img

for name, px in {"mdpi": 48, "hdpi": 72, "xhdpi": 96, "xxhdpi": 144, "xxxhdpi": 192}.items():
    d = os.path.join(BASE, f"mipmap-{name}")
    os.makedirs(d, exist_ok=True)
    make_icon(px).save(os.path.join(d, "ic_launcher.png"))
    print(d, "ok")
