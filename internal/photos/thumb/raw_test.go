package thumb

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"testing"
)

func sampleJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 80, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 80}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestRawPreviewPicksLargest(t *testing.T) {
	small := sampleJPEG(t, 160, 120)
	large := sampleJPEG(t, 640, 480)
	data := append([]byte("II*\x00\x08\x00\x00\x00fake-tiff-header"), small...)
	data = append(data, bytes.Repeat([]byte{0x00}, 4096)...)
	data = append(data, large...)
	data = append(data, bytes.Repeat([]byte{0xFF}, 2048)...)

	got, err := RawPreview(data)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(got))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Width != 640 || cfg.Height != 480 {
		t.Fatalf("picked %dx%d, want 640x480", cfg.Width, cfg.Height)
	}
	if _, err := RawPreview([]byte("not a raw file")); err == nil {
		t.Fatal("expected error without jpeg")
	}
}

func TestDecodeFallsBackToRawPreview(t *testing.T) {
	raw := append([]byte("II*\x00\x08\x00\x00\x00"), sampleJPEG(t, 640, 480)...)
	img, err := decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != 640 || img.Bounds().Dy() != 480 {
		t.Fatalf("decoded %v", img.Bounds())
	}
}

func TestThumbHashFromImage(t *testing.T) {
	jpg := sampleJPEG(t, 320, 240)
	img, err := jpeg.Decode(bytes.NewReader(jpg))
	if err != nil {
		t.Fatal(err)
	}
	h := ThumbHashFromImage(img)
	if len(h) < 16 || len(h) > 48 {
		t.Fatalf("unexpected thumbhash %q (len %d)", h, len(h))
	}
	if h2 := ThumbHashFromImage(img); h2 != h {
		t.Fatalf("non deterministic thumbhash: %q vs %q", h, h2)
	}
}

func TestIsRawExt(t *testing.T) {
	for _, name := range []string{"/x/IMG.CR2", "a.NEF", "b.arw", "c.DNG"} {
		if !IsRawExt(name) {
			t.Fatalf("%s should be raw", name)
		}
	}
	if IsRawExt("a.jpg") {
		t.Fatal("jpg is not raw")
	}
}
