package service

// 头像图像处理：解码校验 → 居中裁正方形 → 缩放到固定边长 → 编码 PNG。
// 纯函数，不依赖存储，便于单测。

import (
	"bytes"
	"errors"
	"image"
	"image/draw"
	"image/png"

	xdraw "golang.org/x/image/draw"

	// 注册 WebP 解码器（标准库自带 JPEG / PNG / GIF）
	_ "golang.org/x/image/webp"
)

const (
	// AvatarMaxBytes 上传头像体积上限。
	AvatarMaxBytes = 2 << 20 // 2 MiB
	// AvatarSize 落库头像边长（像素，正方形）。
	AvatarSize = 256
	// avatarMaxDimension 解码前的尺寸上限：先只读图片头，拒绝超大图，避免解码炸弹占满内存。
	avatarMaxDimension = 4096
)

var (
	// ErrAvatarNotImage 上传内容不是可识别的图片。
	ErrAvatarNotImage = errors.New("头像不是可识别的图片")
	// ErrAvatarTooLarge 图片像素尺寸超过上限。
	ErrAvatarTooLarge = errors.New("头像图片尺寸过大")
)

// ProcessAvatar 校验并规范化头像图片，返回 PNG 字节。
// 只信任解码结果而非上传方声明的类型：任何文件改扩展名都会在这里被拒。
func ProcessAvatar(data []byte) ([]byte, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, ErrAvatarNotImage
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > avatarMaxDimension || cfg.Height > avatarMaxDimension {
		return nil, ErrAvatarTooLarge
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, ErrAvatarNotImage
	}
	return encodePNG(cropSquare(src, AvatarSize))
}

// cropSquare 居中裁出正方形后缩放到 size×size。
func cropSquare(src image.Image, size int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	side := min(w, h)
	// 居中：头像主体通常在上半部分，人像裁切略偏上更自然，取上 40% 处作为中心
	x0 := b.Min.X + (w-side)/2
	y0 := b.Min.Y + (h-side)*2/5
	square := image.NewRGBA(image.Rect(0, 0, side, side))
	draw.Draw(square, square.Bounds(), src, image.Pt(x0, y0), draw.Src)

	dst := image.NewRGBA(image.Rect(0, 0, size, size))
	// CatmullRom 保细节缩放（比 nearest/approxBiLinear 清晰，体积可接受）；插值器在 x/image/draw
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), square, square.Bounds(), xdraw.Over, nil)
	return dst
}

func encodePNG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
