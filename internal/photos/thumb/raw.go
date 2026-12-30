package thumb

import (
	"bytes"
	"errors"
	"image/jpeg"
	"path"
	"strings"
)

var rawExts = map[string]bool{
	".dng": true, ".cr2": true, ".cr3": true, ".nef": true, ".arw": true,
	".raf": true, ".orf": true, ".rw2": true, ".pef": true, ".srw": true,
}

func IsRawExt(name string) bool {
	return rawExts[strings.ToLower(path.Ext(name))]
}

func RawPreview(data []byte) ([]byte, error) {
	soi := []byte{0xFF, 0xD8, 0xFF}
	eoi := []byte{0xFF, 0xD9}
	var best []byte
	bestArea := 0
	pos := 0
	tries := 0
	for tries < 64 {
		i := bytes.Index(data[pos:], soi)
		if i < 0 {
			break
		}
		start := pos + i
		end := bytes.Index(data[start+2:], eoi)
		if end < 0 {
			break
		}
		end += start + 2
		if end+2 <= len(data) {
			chunk := data[start : end+2]
			if cfg, err := jpeg.DecodeConfig(bytes.NewReader(chunk)); err == nil && cfg.Width >= 160 && cfg.Height >= 120 {
				if cfg.Width*cfg.Height > bestArea {
					bestArea = cfg.Width * cfg.Height
					best = chunk
				}
			}
		}
		tries++
		pos = start + 3
		if pos >= len(data) {
			break
		}
	}
	if best == nil {
		return nil, errors.New("no embedded jpeg preview")
	}
	return best, nil
}
