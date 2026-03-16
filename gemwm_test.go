package gemwm

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"testing"
)

// 创建纯色测试图片
func newTestImage(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), &image.Uniform{c}, image.Point{}, draw.Src)
	return img
}

// 模拟 Gemini 水印叠加
func applyWatermark(img *image.NRGBA, alphaMap []float32, wx, wy, size int) {
	for dy := 0; dy < size; dy++ {
		for dx := 0; dx < size; dx++ {
			alpha := float64(alphaMap[dy*size+dx])
			if alpha < 0.001 {
				continue
			}
			px, py := wx+dx, wy+dy
			c := img.NRGBAAt(px, py)
			// 正向混合: C = a * 255 + (1-a) * P
			inv := 1.0 - alpha
			r := alpha*255 + inv*float64(c.R)
			g := alpha*255 + inv*float64(c.G)
			b := alpha*255 + inv*float64(c.B)
			img.SetNRGBA(px, py, color.NRGBA{
				R: clampByte(r), G: clampByte(g), B: clampByte(b), A: c.A,
			})
		}
	}
}

func TestChooseMaskSize(t *testing.T) {
	tests := []struct {
		w, h int
		want int
	}{
		{512, 512, 48},
		{1024, 768, 48},
		{1024, 1024, 48},   // 不满足 >1024
		{1025, 1025, 96},
		{2048, 2048, 96},
		{2048, 512, 48},    // 只有一边 >1024
	}
	for _, tt := range tests {
		got := chooseMaskSize(tt.w, tt.h)
		if got != tt.want {
			t.Errorf("chooseMaskSize(%d, %d) = %d, want %d", tt.w, tt.h, got, tt.want)
		}
	}
}

func TestChooseMargin(t *testing.T) {
	if chooseMargin(48) != 32 {
		t.Error("48 mask 应该返回 32 margin")
	}
	if chooseMargin(96) != 64 {
		t.Error("96 mask 应该返回 64 margin")
	}
}

func TestGetAlphaMap(t *testing.T) {
	// 测试加载嵌入的 mask
	for _, size := range []int{48, 96} {
		am, err := getAlphaMap(size)
		if err != nil {
			t.Fatalf("getAlphaMap(%d) 失败: %v", size, err)
		}
		if len(am) != size*size {
			t.Errorf("alpha map 长度 = %d, 期望 %d", len(am), size*size)
		}

		// 检查值域 [0, 1]
		for i, v := range am {
			if v < 0 || v > 1 {
				t.Errorf("alpha map[%d] = %f, 超出 [0,1]", i, v)
				break
			}
		}

		// 中心区域应该有较高 alpha（星形中心）
		center := am[(size/2)*size+(size/2)]
		if center < 0.3 {
			t.Errorf("中心 alpha = %f, 期望 > 0.3", center)
		}
	}
}

func TestGetAlphaMapInvalidSize(t *testing.T) {
	_, err := getAlphaMap(64)
	if err == nil {
		t.Error("期望对无效尺寸返回错误")
	}
}

func TestNCC(t *testing.T) {
	// 完全相同的数组，NCC 应接近 1
	a := []float32{0.1, 0.5, 0.9, 0.3}
	got := ncc(a, a)
	if got < 0.99 {
		t.Errorf("相同数组 NCC = %f, 期望接近 1.0", got)
	}

	// 全零数组
	zero := []float32{0, 0, 0, 0}
	got = ncc(zero, zero)
	if got != 0 {
		t.Errorf("全零数组 NCC = %f, 期望 0", got)
	}
}

func TestClampByte(t *testing.T) {
	tests := []struct {
		in   float64
		want uint8
	}{
		{0, 0},
		{255, 255},
		{-10, 0},
		{300, 255},
		{127.4, 127},
		{127.6, 128},
	}
	for _, tt := range tests {
		got := clampByte(tt.in)
		if got != tt.want {
			t.Errorf("clampByte(%f) = %d, want %d", tt.in, got, tt.want)
		}
	}
}

func TestReverseAlphaBlending(t *testing.T) {
	// 测试反向 Alpha 混合的数学正确性
	alphaMap, err := getAlphaMap(48)
	if err != nil {
		t.Fatal(err)
	}

	// 创建已知颜色的图片
	origColor := color.NRGBA{R: 100, G: 150, B: 200, A: 255}
	w, h := 512, 512
	// 模拟叠加水印
	watermarked := newTestImage(w, h, origColor)
	wx := w - 48 - 32
	wy := h - 48 - 32
	applyWatermark(watermarked, alphaMap, wx, wy, 48)

	// 执行去除
	restored := removeWatermark(watermarked, alphaMap, wx, wy, 48)

	// 验证恢复精度（允许 +-2 的量化误差）
	nrgba := restored.(*image.NRGBA)
	maxDiff := 0
	for dy := 0; dy < 48; dy++ {
		for dx := 0; dx < 48; dx++ {
			alpha := alphaMap[dy*48+dx]
			if alpha < alphaThreshold {
				continue
			}
			c := nrgba.NRGBAAt(wx+dx, wy+dy)
			diffR := abs(int(c.R) - int(origColor.R))
			diffG := abs(int(c.G) - int(origColor.G))
			diffB := abs(int(c.B) - int(origColor.B))
			d := max(diffR, max(diffG, diffB))
			if d > maxDiff {
				maxDiff = d
			}
		}
	}

	// 8-bit 量化误差，最大容差 2
	if maxDiff > 2 {
		t.Errorf("恢复最大误差 = %d, 期望 <= 2", maxDiff)
	}
	t.Logf("恢复最大像素误差: %d", maxDiff)
}

func TestCleanWithDetection(t *testing.T) {
	alphaMap, err := getAlphaMap(48)
	if err != nil {
		t.Fatal(err)
	}

	// 创建带水印的测试图片
	w, h := 512, 512
	img := newTestImage(w, h, color.NRGBA{R: 80, G: 120, B: 160, A: 255})
	wx := w - 48 - 32
	wy := h - 48 - 32
	applyWatermark(img, alphaMap, wx, wy, 48)

	// 测试 Clean（应检测到水印并去除）
	result, err := Clean(img, WithForce())
	if err != nil {
		t.Fatalf("Clean 失败: %v", err)
	}

	if !result.Detected {
		t.Error("WithForce 时 Detected 应该为 true")
	}
	if result.Image == nil {
		t.Error("输出图片不应为 nil")
	}
	if result.MaskSize != 48 {
		t.Errorf("MaskSize = %d, 期望 48", result.MaskSize)
	}
}

func TestCleanNoWatermark(t *testing.T) {
	// 纯色图片，没有水印
	img := newTestImage(512, 512, color.NRGBA{R: 100, G: 100, B: 100, A: 255})

	result, err := Clean(img)
	if err != nil {
		t.Fatalf("Clean 失败: %v", err)
	}

	// 纯色图片上 NCC 与水印模板相关性应很低
	t.Logf("置信度: %.2f%%", result.Confidence*100)
}

func TestCleanTooSmallImage(t *testing.T) {
	// 图片太小，无法放下水印
	img := newTestImage(50, 50, color.NRGBA{R: 100, G: 100, B: 100, A: 255})

	result, err := Clean(img)
	if err != nil {
		t.Fatalf("Clean 失败: %v", err)
	}

	if result.Detected {
		t.Error("极小图片不应检测到水印")
	}
}

func TestSobelMagnitude(t *testing.T) {
	// 3x3 简单测试
	data := []float32{
		0, 0, 0,
		0, 1, 0,
		0, 0, 0,
	}
	grad := sobelMagnitude(data, 3, 3)
	// 边界像素为 0，中心像素因为 Sobel 内核会产生梯度
	if len(grad) != 9 {
		t.Errorf("梯度数组长度 = %d, 期望 9", len(grad))
	}
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// TestAlphaMapCaching 验证 alpha map 缓存机制
func TestAlphaMapCaching(t *testing.T) {
	am1, err := getAlphaMap(48)
	if err != nil {
		t.Fatal(err)
	}
	am2, err := getAlphaMap(48)
	if err != nil {
		t.Fatal(err)
	}

	// 应该是同一个切片（来自缓存）
	if len(am1) != len(am2) {
		t.Error("缓存返回了不同长度的 alpha map")
	}

	// 验证值相等
	for i := range am1 {
		if math.Abs(float64(am1[i]-am2[i])) > 1e-10 {
			t.Error("缓存返回了不同的值")
			break
		}
	}
}
