// Package imageproc scales images and stamps the iBeetle watermark.
package imageproc

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"sync"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// AllowedHeights are the thumbnail heights a client may ask for.
var AllowedHeights = map[int]bool{25: true, 50: true, 75: true, 100: true, 150: true, 200: true, 250: true, 300: true}

// WatermarkMinHeight: images this tall or shorter get no watermark.
const WatermarkMinHeight = 200

const jpegQuality = 75

// ErrNotImage is returned for data that is not a decodable image.
var ErrNotImage = errors.New("not an image")

// Validate reports whether r holds an image of a supported format.
func Validate(r io.Reader) error {
	if _, _, err := image.DecodeConfig(r); err != nil {
		return ErrNotImage
	}
	return nil
}

// Render decodes an image, scales it to height (0: unchanged), adds the
// watermark text if the result is tall enough, and encodes it as JPEG.
func Render(src io.Reader, height int, watermark string) ([]byte, error) {
	img, _, err := image.Decode(src)
	if err != nil {
		return nil, err
	}
	rgba := toRGBA(img)
	if height > 0 {
		rgba = scale(rgba, height)
	}
	if watermark != "" && rgba.Bounds().Dy() > WatermarkMinHeight {
		if err := addWatermark(rgba, watermark); err != nil {
			return nil, err
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, rgba, &jpeg.Options{Quality: jpegQuality}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// toRGBA flattens an image on a white background, since JPEG has no alpha.
func toRGBA(img image.Image) *image.RGBA {
	b := img.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(out, out.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.Draw(out, out.Bounds(), img, b.Min, draw.Over)
	return out
}

func scale(src *image.RGBA, height int) *image.RGBA {
	b := src.Bounds()
	width := max(1, int(float64(b.Dx())*float64(height)/float64(b.Dy())))
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, b, xdraw.Src, nil)
	return dst
}

var (
	fontOnce sync.Once
	fontFont *opentype.Font
	fontErr  error
)

func face(size float64) (font.Face, error) {
	fontOnce.Do(func() { fontFont, fontErr = opentype.Parse(gobold.TTF) })
	if fontErr != nil {
		return nil, fontErr
	}
	return opentype.NewFace(fontFont, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
}

// addWatermark writes the text in white near the bottom-right corner.
func addWatermark(img *image.RGBA, text string) error {
	size := float64(max(img.Bounds().Dy()/32, 12))
	f, err := face(size)
	if err != nil {
		return err
	}
	defer f.Close()
	d := &font.Drawer{Dst: img, Src: image.NewUniform(color.White), Face: f}
	w := d.MeasureString(text).Ceil()
	x := img.Bounds().Dx() - w - w/10
	y := img.Bounds().Dy() - 10
	d.Dot = fixed.P(x, y)
	d.DrawString(text)
	return nil
}
