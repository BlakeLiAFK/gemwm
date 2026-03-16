package gemwm

import (
	"image"
	"math"
)

const (
	defaultDetectionThreshold = 0.35  // 综合检测阈值
	spatialWeight             = 0.50  // 空间 NCC 权重
	gradientWeight            = 0.30  // 梯度 NCC 权重
	varianceWeight            = 0.20  // 方差分析权重
	spatialCircuitBreaker     = 0.25  // 空间分数低于此值直接拒绝
)

// detectWatermark 三阶段加权检测，返回置信度 [0.0, 1.0]
func detectWatermark(img image.Image, alphaMap []float32, wx, wy, size int) float64 {
	// 提取水印区域灰度
	region := regionToGrayscale(img, wx, wy, size, size)

	// 阶段一：空间 NCC
	spatialScore := ncc(region, alphaMap)
	if spatialScore < spatialCircuitBreaker {
		return float64(spatialScore) * spatialWeight
	}

	// 阶段二：梯度 NCC (Sobel 边缘匹配)
	regionGrad := sobelMagnitude(region, size, size)
	alphaGrad := sobelMagnitude(alphaMap, size, size)
	gradientScore := ncc(regionGrad, alphaGrad)

	// 阶段三：方差分析（水印区域方差应低于参考区域）
	varianceScore := varianceAnalysis(img, wx, wy, size)

	// 加权融合
	confidence := spatialWeight*float64(spatialScore) +
		gradientWeight*float64(gradientScore) +
		varianceWeight*float64(varianceScore)

	return math.Min(confidence, 1.0)
}

// regionToGrayscale 提取图片指定区域，转为灰度 float32 数组
func regionToGrayscale(img image.Image, x, y, w, h int) []float32 {
	bounds := img.Bounds()
	gray := make([]float32, w*h)
	for dy := 0; dy < h; dy++ {
		for dx := 0; dx < w; dx++ {
			r, g, b, _ := img.At(bounds.Min.X+x+dx, bounds.Min.Y+y+dy).RGBA()
			// ITU-R BT.601 灰度转换
			lum := 0.299*float32(r>>8) + 0.587*float32(g>>8) + 0.114*float32(b>>8)
			gray[dy*w+dx] = lum / 255.0
		}
	}
	return gray
}

// ncc 归一化互相关 (Normalized Cross-Correlation)
func ncc(a, b []float32) float32 {
	n := len(a)
	if n == 0 || n != len(b) {
		return 0
	}

	var sumA, sumB float64
	for i := 0; i < n; i++ {
		sumA += float64(a[i])
		sumB += float64(b[i])
	}
	meanA := sumA / float64(n)
	meanB := sumB / float64(n)

	var num, denA, denB float64
	for i := 0; i < n; i++ {
		da := float64(a[i]) - meanA
		db := float64(b[i]) - meanB
		num += da * db
		denA += da * da
		denB += db * db
	}

	den := math.Sqrt(denA * denB)
	if den < 1e-10 {
		return 0
	}
	return float32(num / den)
}

// sobelMagnitude 3x3 Sobel 算子计算梯度幅值
func sobelMagnitude(data []float32, w, h int) []float32 {
	grad := make([]float32, w*h)
	for y := 1; y < h-1; y++ {
		for x := 1; x < w-1; x++ {
			// 3x3 邻域
			p00 := data[(y-1)*w+(x-1)]
			p01 := data[(y-1)*w+x]
			p02 := data[(y-1)*w+(x+1)]
			p10 := data[y*w+(x-1)]
			p12 := data[y*w+(x+1)]
			p20 := data[(y+1)*w+(x-1)]
			p21 := data[(y+1)*w+x]
			p22 := data[(y+1)*w+(x+1)]

			gx := -p00 + p02 - 2*p10 + 2*p12 - p20 + p22
			gy := -p00 - 2*p01 - p02 + p20 + 2*p21 + p22

			grad[y*w+x] = float32(math.Sqrt(float64(gx*gx + gy*gy)))
		}
	}
	return grad
}

// varianceAnalysis 比较水印区域和相邻参考区域的方差差异
func varianceAnalysis(img image.Image, wx, wy, size int) float64 {
	bounds := img.Bounds()
	imgW, imgH := bounds.Dx(), bounds.Dy()

	// 水印区域方差
	wmVar := regionVariance(img, wx, wy, size, size)

	// 参考区域：水印正上方（同宽度）
	refY := wy - size
	refH := size
	if refY < 0 {
		refH += refY
		refY = 0
	}
	if refH < 8 || refY+refH > imgH {
		return 0.5
	}

	// 参考区域不能超出图片
	refX := wx
	if refX+size > imgW {
		return 0.5
	}

	refVar := regionVariance(img, refX, refY, size, refH)

	// 有水印的区域方差通常低于干净区域（水印平滑了细节）
	minStddev := 5.0 / 255.0
	if refVar < minStddev*minStddev {
		return 0.5
	}

	ratio := wmVar / refVar
	if ratio < 0.6 {
		return 0.8
	}
	if ratio < 0.8 {
		return 0.6
	}
	return 0.3
}

// regionVariance 计算图片指定区域的灰度方差
func regionVariance(img image.Image, x, y, w, h int) float64 {
	bounds := img.Bounds()
	n := float64(w * h)
	var sum, sumSq float64
	for dy := 0; dy < h; dy++ {
		for dx := 0; dx < w; dx++ {
			r, g, b, _ := img.At(bounds.Min.X+x+dx, bounds.Min.Y+y+dy).RGBA()
			lum := (0.299*float64(r) + 0.587*float64(g) + 0.114*float64(b)) / 65535.0
			sum += lum
			sumSq += lum * lum
		}
	}
	mean := sum / n
	return sumSq/n - mean*mean
}
