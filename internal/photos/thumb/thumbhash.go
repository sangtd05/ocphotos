package thumb

import (
	"encoding/base64"
	"image"
	"image/jpeg"
	"os"

	"go.n16f.net/thumbhash"
	"golang.org/x/image/draw"
)

func ThumbHashFromImage(img image.Image) string {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w == 0 || h == 0 {
		return ""
	}
	nw, nh := 100, 100
	if w >= h {
		nh = max(1, 100*h/w)
	} else {
		nw = max(1, 100*w/h)
	}
	small := image.NewNRGBA(image.Rect(0, 0, nw, nh))
	draw.ApproxBiLinear.Scale(small, small.Bounds(), img, b, draw.Src, nil)
	return base64.StdEncoding.EncodeToString(thumbhash.EncodeImage(small))
}

func ThumbHashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	img, err := jpeg.Decode(f)
	if err != nil {
		return "", err
	}
	return ThumbHashFromImage(img), nil
}
