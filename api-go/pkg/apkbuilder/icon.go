package apkbuilder

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	_ "image/jpeg"
	"image/png"
)

// NormalizeIconPNG 将上传或提取的 PNG/JPEG 图标规整为 192x192 标准正方形 PNG(纯 Go 零外部依赖)。
func NormalizeIconPNG(raw []byte) ([]byte, error) {
	if len(raw) == 0 {
		return nil, errors.New("apkbuilder: empty icon data")
	}
	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		// 若无法用标准库解码(如某些 WEBP),只要本身是合法 PNG 头部仍允许直接透传
		if len(raw) >= 8 && raw[0] == 0x89 && raw[1] == 0x50 && raw[2] == 0x4E && raw[3] == 0x47 {
			return raw, nil
		}
		return nil, errors.New("apkbuilder: unsupported icon image format (please upload PNG or JPEG)")
	}

	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw <= 0 || sh <= 0 {
		return nil, errors.New("apkbuilder: invalid icon dimensions")
	}

	// 居中裁成正方形
	side := sw
	if sh < side {
		side = sh
	}
	offX := b.Min.X + (sw-side)/2
	offY := b.Min.Y + (sh-side)/2

	const dstSize = 192
	dst := image.NewNRGBA(image.Rect(0, 0, dstSize, dstSize))
	scale := float64(side) / float64(dstSize)

	for y := 0; y < dstSize; y++ {
		sy := (float64(y)+0.5)*scale - 0.5
		if sy < 0 {
			sy = 0
		}
		if sy > float64(side-1) {
			sy = float64(side - 1)
		}
		y0 := int(sy)
		y1 := y0 + 1
		if y1 >= side {
			y1 = side - 1
		}
		fy := sy - float64(y0)

		for x := 0; x < dstSize; x++ {
			sx := (float64(x)+0.5)*scale - 0.5
			if sx < 0 {
				sx = 0
			}
			if sx > float64(side-1) {
				sx = float64(side - 1)
			}
			x0 := int(sx)
			x1 := x0 + 1
			if x1 >= side {
				x1 = side - 1
			}
			fx := sx - float64(x0)

			c00 := color.NRGBAModel.Convert(src.At(offX+x0, offY+y0)).(color.NRGBA)
			c10 := color.NRGBAModel.Convert(src.At(offX+x1, offY+y0)).(color.NRGBA)
			c01 := color.NRGBAModel.Convert(src.At(offX+x0, offY+y1)).(color.NRGBA)
			c11 := color.NRGBAModel.Convert(src.At(offX+x1, offY+y1)).(color.NRGBA)

			dst.SetNRGBA(x, y, color.NRGBA{
				R: bilerp(c00.R, c10.R, c01.R, c11.R, fx, fy),
				G: bilerp(c00.G, c10.G, c01.G, c11.G, fx, fy),
				B: bilerp(c00.B, c10.B, c01.B, c11.B, fx, fy),
				A: bilerp(c00.A, c10.A, c01.A, c11.A, fx, fy),
			})
		}
	}

	var out bytes.Buffer
	if err := png.Encode(&out, dst); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func bilerp(v00, v10, v01, v11 uint8, fx, fy float64) uint8 {
	top := float64(v00)*(1-fx) + float64(v10)*fx
	bot := float64(v01)*(1-fx) + float64(v11)*fx
	v := top*(1-fy) + bot*fy + 0.5
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v)
}
