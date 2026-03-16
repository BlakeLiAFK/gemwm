// gemwm 命令行工具，去除 Gemini 生成图片的可见水印
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/BlakeLiAFK/gemwm"
)

func main() {
	var (
		output    string
		force     bool
		threshold float64
		maskSize  int
		batch     bool
		verbose   bool
	)

	flag.StringVar(&output, "o", "", "输出文件或目录路径")
	flag.BoolVar(&force, "force", false, "跳过检测，强制去除水印")
	flag.Float64Var(&threshold, "threshold", 0.35, "检测阈值 (0.0-1.0)")
	flag.IntVar(&maskSize, "size", 0, "强制指定 mask 尺寸 (48 或 96，0=自动)")
	flag.BoolVar(&batch, "batch", false, "批量处理目录")
	flag.BoolVar(&verbose, "v", false, "显示详细信息")

	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "用法: gemwm [选项] <输入文件或目录>\n\n")
		fmt.Fprintf(os.Stderr, "示例:\n")
		fmt.Fprintf(os.Stderr, "  gemwm -o clean.png photo.png\n")
		fmt.Fprintf(os.Stderr, "  gemwm --force -o clean.png photo.png\n")
		fmt.Fprintf(os.Stderr, "  gemwm --batch -o ./output/ ./input/\n\n")
		fmt.Fprintf(os.Stderr, "选项:\n")
		flag.PrintDefaults()
	}

	flag.Parse()

	if flag.NArg() < 1 {
		flag.Usage()
		os.Exit(1)
	}

	input := flag.Arg(0)

	// 构建选项
	var opts []gemwm.Option
	if force {
		opts = append(opts, gemwm.WithForce())
	}
	if threshold != 0.35 {
		opts = append(opts, gemwm.WithThreshold(threshold))
	}
	if maskSize > 0 {
		opts = append(opts, gemwm.WithMaskSize(maskSize))
	}

	if batch {
		processBatch(input, output, verbose, opts)
	} else {
		processSingle(input, output, verbose, opts)
	}
}

func processSingle(input, output string, verbose bool, opts []gemwm.Option) {
	if output == "" {
		ext := filepath.Ext(input)
		base := strings.TrimSuffix(input, ext)
		output = base + "_clean" + ext
	}

	img, err := gemwm.LoadImage(input)
	if err != nil {
		fmt.Fprintf(os.Stderr, "读取失败: %v\n", err)
		os.Exit(1)
	}

	result, err := gemwm.Clean(img, opts...)
	if err != nil {
		fmt.Fprintf(os.Stderr, "处理失败: %v\n", err)
		os.Exit(1)
	}

	if verbose {
		fmt.Printf("文件: %s\n", input)
		fmt.Printf("检测: %v (置信度: %.1f%%)\n", result.Detected, result.Confidence*100)
		fmt.Printf("Mask: %dx%d\n", result.MaskSize, result.MaskSize)
	}

	if !result.Detected {
		fmt.Printf("未检测到水印: %s\n", input)
		return
	}

	if err := gemwm.SaveImage(output, result.Image); err != nil {
		fmt.Fprintf(os.Stderr, "保存失败: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("完成: %s -> %s\n", input, output)
}

func processBatch(inputDir, outputDir string, verbose bool, opts []gemwm.Option) {
	if outputDir == "" {
		outputDir = inputDir + "_clean"
	}

	if err := os.MkdirAll(outputDir, 0755); err != nil {
		fmt.Fprintf(os.Stderr, "创建输出目录失败: %v\n", err)
		os.Exit(1)
	}

	entries, err := os.ReadDir(inputDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "读取目录失败: %v\n", err)
		os.Exit(1)
	}

	count := 0
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(entry.Name()))
		if ext != ".png" && ext != ".jpg" && ext != ".jpeg" {
			continue
		}

		in := filepath.Join(inputDir, entry.Name())
		out := filepath.Join(outputDir, entry.Name())
		processSingle(in, out, verbose, opts)
		count++
	}

	fmt.Printf("批量处理完成，共 %d 个文件\n", count)
}
