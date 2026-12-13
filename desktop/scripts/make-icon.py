#!/usr/bin/env python3
"""生成桌面端应用图标（1024x1024 PNG）：紫→粉渐变圆角底 + 白色耳机图形。
只在需要重做图标时运行；生成结果 build/icon.png 直接入库。"""
from PIL import Image, ImageDraw

SIZE = 1024
SS = 4  # 超采样，边缘更干净
W = SIZE * SS

img = Image.new('RGBA', (W, W), (0, 0, 0, 0))

# 对角渐变：左上 #8b5cf6 → 右下 #ec4899
grad = Image.new('RGB', (W, W))
px = grad.load()
c1 = (139, 92, 246)
c2 = (236, 72, 153)
for y in range(W):
    for x in range(0, W, 2):
        t = (x + y) / (2 * (W - 1))
        px[x, y] = tuple(int(c1[i] + (c2[i] - c1[i]) * t) for i in range(3))
        if x + 1 < W:
            px[x + 1, y] = px[x, y]

# 圆角遮罩（macOS 风格半径约 22.5%）
mask = Image.new('L', (W, W), 0)
ImageDraw.Draw(mask).rounded_rectangle([0, 0, W - 1, W - 1], radius=int(W * 0.225), fill=255)
img.paste(grad, (0, 0), mask)

d = ImageDraw.Draw(img)
white = (255, 255, 255, 255)

# 耳机：头梁圆弧 + 左右耳罩
cx, cy, r = W / 2, W * 0.52, W * 0.235
width = int(W * 0.052)
d.arc([cx - r, cy - r, cx + r, cy + r], start=185, end=355, fill=white, width=width)

cup_w, cup_h = W * 0.135, W * 0.26
for sx in (-1, 1):
    x0 = cx + sx * r - cup_w / 2
    y0 = cy - cup_h * 0.14
    d.rounded_rectangle([x0, y0, x0 + cup_w, y0 + cup_h], radius=int(cup_w * 0.42), fill=white)

# 中心播放三角，点明“有声书播放”
tri = W * 0.085
d.polygon([(cx - tri * 0.55, cy - tri), (cx - tri * 0.55, cy + tri), (cx + tri * 1.05, cy)], fill=white)

img = img.resize((SIZE, SIZE), Image.LANCZOS)
img.save('build/icon.png')
print('build/icon.png', img.size)
