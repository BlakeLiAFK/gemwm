package gemwm

import (
	"bytes"
	"embed"
	"fmt"
	"image"
	"image/png"
	"sync"
)

//go:embed masks/mask_48.png masks/mask_96.png
var maskFS embed.FS

// alphaMap 缓存，避免重复计算
var (
	alphaMapCache sync.Map
)

// getAlphaMap 获取指定尺寸的 alpha 透明度映射表
func getAlphaMap(size int) ([]float32, error) {
	if v, ok := alphaMapCache.Load(size); ok {
		return v.([]float32), nil
	}

	filename := fmt.Sprintf("masks/mask_%d.png", size)
	data, err := maskFS.ReadFile(filename)
	if err != nil {
		return nil, fmt.Errorf("未找到 %dx%d mask: %w", size, size, err)
	}

	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("解码 mask PNG 失败: %w", err)
	}

	alphaMap := calculateAlphaMap(img)
	alphaMapCache.Store(size, alphaMap)
	return alphaMap, nil
}

// calculateAlphaMap 从 mask 图片计算 alpha 透明度映射。
// 取每个像素 RGB 三通道的最大值，归一化到 [0, 1]。
func calculateAlphaMap(img image.Image) []float32 {
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	alphaMap := make([]float32, w*h)

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r, g, b, _ := img.At(bounds.Min.X+x, bounds.Min.Y+y).RGBA()
			// RGBA() 返回 [0, 65535]，转换到 [0, 255] 再归一化
			r8 := float32(r >> 8)
			g8 := float32(g >> 8)
			b8 := float32(b >> 8)
			maxVal := r8
			if g8 > maxVal {
				maxVal = g8
			}
			if b8 > maxVal {
				maxVal = b8
			}
			alphaMap[y*w+x] = maxVal / 255.0
		}
	}
	return alphaMap
}
