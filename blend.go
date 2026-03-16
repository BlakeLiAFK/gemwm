package gemwm

import (
	"image"
	"image/color"
	"image/draw"
	"math"
)

const (
	alphaThreshold = 0.002 // 忽略几乎无影响的像素
	maxAlpha       = 0.99  // 防止除零
	logoValue      = 255.0 // 水印像素值（白色）
)

// removeWatermark 执行反向 Alpha 混合，恢复原始像素
func removeWatermark(img image.Image, alphaMap []float32, wx, wy, size int) image.Image {
	bounds := img.Bounds()

	// 复制原图到 NRGBA 以便像素操作
	dst := image.NewNRGBA(bounds)
	draw.Draw(dst, bounds, img, bounds.Min, draw.Src)

	for dy := 0; dy < size; dy++ {
		for dx := 0; dx < size; dx++ {
			alpha := float64(alphaMap[dy*size+dx])
			if alpha < alphaThreshold {
				continue
			}

			// 限制 alpha 防止除以接近零的数
			if alpha > maxAlpha {
				alpha = maxAlpha
			}

			px := wx + dx + bounds.Min.X
			py := wy + dy + bounds.Min.Y
			if px < bounds.Min.X || px >= bounds.Max.X || py < bounds.Min.Y || py >= bounds.Max.Y {
				continue
			}

			// 读取当前像素
			c := dst.NRGBAAt(px, py)

			// 反向 Alpha 混合: P = (C - a * logo) / (1 - a)
			inv := 1.0 - alpha
			r := (float64(c.R) - alpha*logoValue) / inv
			g := (float64(c.G) - alpha*logoValue) / inv
			b := (float64(c.B) - alpha*logoValue) / inv

			dst.SetNRGBA(px, py, color.NRGBA{
				R: clampByte(r),
				G: clampByte(g),
				B: clampByte(b),
				A: c.A,
			})
		}
	}

	return dst
}

func clampByte(v float64) uint8 {
	v = math.Round(v)
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v)
}
