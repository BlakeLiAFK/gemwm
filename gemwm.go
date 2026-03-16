// Package gemwm 提供 Gemini 生成图片可见水印的检测与去除功能。
//
// Gemini 在生成图片的右下角添加半透明 ✦ 四角星水印，
// 本库通过反向 Alpha 混合算法实现无损去除。
//
// 用法:
//
//	// 最简用法
//	output, err := gemwm.Clean(img)
//
//	// 强制去除（跳过检测）
//	output, err := gemwm.Clean(img, gemwm.WithForce())
//
//	// 文件便捷方法
//	err := gemwm.CleanFile("in.png", "out.png")
package gemwm

import (
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
)

// Result 包含去除水印的结果信息
type Result struct {
	Image      image.Image // 处理后的图片
	Detected   bool        // 是否检测到水印
	Confidence float64     // 检测置信度 (0.0-1.0)
	MaskSize   int         // 使用的 mask 尺寸 (48 或 96)
}

// Option 配置选项
type Option func(*config)

type config struct {
	force     bool    // 跳过检测，强制去除
	threshold float64 // 检测阈值
	maskSize  int     // 强制指定 mask 尺寸 (0=自动)
}

func defaultConfig() *config {
	return &config{
		force:     false,
		threshold: defaultDetectionThreshold,
		maskSize:  0,
	}
}

// WithForce 跳过水印检测，强制执行去除
func WithForce() Option {
	return func(c *config) { c.force = true }
}

// WithThreshold 设置检测阈值 (0.0-1.0)，默认 0.35
func WithThreshold(v float64) Option {
	return func(c *config) { c.threshold = v }
}

// WithMaskSize 强制指定 mask 尺寸，48 或 96
func WithMaskSize(size int) Option {
	return func(c *config) { c.maskSize = size }
}

// Clean 检测并去除图片中的 Gemini 可见水印。
// 这是本库唯一的核心接口。
func Clean(img image.Image, opts ...Option) (*Result, error) {
	cfg := defaultConfig()
	for _, o := range opts {
		o(cfg)
	}

	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()

	// 确定 mask 尺寸
	maskSize := cfg.maskSize
	if maskSize == 0 {
		maskSize = chooseMaskSize(w, h)
	}

	// 加载 alpha map
	alphaMap, err := getAlphaMap(maskSize)
	if err != nil {
		return nil, fmt.Errorf("gemwm: 加载 alpha map 失败: %w", err)
	}

	// 计算水印位置
	margin := chooseMargin(maskSize)
	wx := w - maskSize - margin
	wy := h - maskSize - margin

	// 边界检查
	if wx < 0 || wy < 0 {
		return &Result{Image: img, Detected: false}, nil
	}

	// 检测水印
	result := &Result{MaskSize: maskSize}

	if !cfg.force {
		confidence := detectWatermark(img, alphaMap, wx, wy, maskSize)
		result.Confidence = confidence
		result.Detected = confidence >= cfg.threshold

		if !result.Detected {
			result.Image = img
			return result, nil
		}
	} else {
		result.Detected = true
		result.Confidence = 1.0
	}

	// 执行反向 Alpha 混合
	output := removeWatermark(img, alphaMap, wx, wy, maskSize)
	result.Image = output
	return result, nil
}

// CleanFile 从文件读取图片，去除水印后保存。
// 输出格式由 output 文件扩展名决定（支持 png/jpg）。
func CleanFile(input, output string, opts ...Option) error {
	img, err := LoadImage(input)
	if err != nil {
		return fmt.Errorf("gemwm: 读取文件失败: %w", err)
	}

	result, err := Clean(img, opts...)
	if err != nil {
		return err
	}

	return SaveImage(output, result.Image)
}

// chooseMaskSize 根据图片尺寸选择 mask 大小
func chooseMaskSize(w, h int) int {
	if w > 1024 && h > 1024 {
		return 96
	}
	return 48
}

// chooseMargin 根据 mask 尺寸选择边距
func chooseMargin(maskSize int) int {
	if maskSize == 96 {
		return 64
	}
	return 32
}

// LoadImage 从文件加载图片
func LoadImage(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	img, _, err := image.Decode(f)
	return img, err
}

// SaveImage 保存图片到文件（格式由扩展名决定）
func SaveImage(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".jpg", ".jpeg":
		return jpeg.Encode(f, img, &jpeg.Options{Quality: 95})
	default:
		return png.Encode(f, img)
	}
}
