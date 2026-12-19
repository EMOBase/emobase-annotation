package imageproc

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

func testPNG(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y), 128, 255})
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func size(t *testing.T, b []byte) (int, int) {
	t.Helper()
	img, err := jpeg.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	return img.Bounds().Dx(), img.Bounds().Dy()
}

func TestRenderScales(t *testing.T) {
	out, err := Render(bytes.NewReader(testPNG(400, 200)), 100, "")
	if err != nil {
		t.Fatal(err)
	}
	if w, h := size(t, out); w != 200 || h != 100 {
		t.Errorf("got %dx%d, want 200x100", w, h)
	}
}

func TestRenderKeepsSizeAndWatermarks(t *testing.T) {
	src := testPNG(600, 400)
	plain, err := Render(bytes.NewReader(src), 0, "")
	if err != nil {
		t.Fatal(err)
	}
	marked, err := Render(bytes.NewReader(src), 0, "iBeetle-Base")
	if err != nil {
		t.Fatal(err)
	}
	if w, h := size(t, marked); w != 600 || h != 400 {
		t.Errorf("got %dx%d, want 600x400", w, h)
	}
	if bytes.Equal(plain, marked) {
		t.Error("watermark did not change the image")
	}
}

func TestNoWatermarkOnSmallImages(t *testing.T) {
	src := testPNG(300, 150)
	a, _ := Render(bytes.NewReader(src), 0, "")
	b, _ := Render(bytes.NewReader(src), 0, "iBeetle-Base")
	if !bytes.Equal(a, b) {
		t.Error("an image of 200px or less must not be watermarked")
	}
}

func TestValidate(t *testing.T) {
	if err := Validate(bytes.NewReader(testPNG(4, 4))); err != nil {
		t.Error(err)
	}
	if err := Validate(bytes.NewReader([]byte("hello"))); err != ErrNotImage {
		t.Errorf("got %v", err)
	}
}
