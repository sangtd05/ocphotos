// Package media - lightweight probe of media files with ffprobe. It accepts
// an HTTP(S) URL so the container does not have to be downloaded first.
package media

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

var playableVideo = map[string]bool{"h264": true, "vp8": true, "vp9": true, "av1": true}
var playableAudio = map[string]bool{"aac": true, "mp3": true, "opus": true, "vorbis": true}

type sideData struct {
	Rotation float64 `json:"rotation"`
}

type Stream struct {
	CodecType string            `json:"codec_type"`
	CodecName string            `json:"codec_name"`
	Width     int               `json:"width"`
	Height    int               `json:"height"`
	Tags      map[string]string `json:"tags"`
	SideData  []sideData        `json:"side_data_list"`
}

type Probe struct {
	Streams []Stream `json:"streams"`
	Format  struct {
		Duration string            `json:"duration"`
		Tags     map[string]string `json:"tags"`
	} `json:"format"`
}

func Parse(data []byte) (Probe, error) {
	var p Probe
	err := json.Unmarshal(data, &p)
	return p, err
}

// ProbeURL runs ffprobe against the URL. auth is a full header value like
// "Authorization: Bearer ...", empty when none is needed. HTTPS verification
// is skipped because OpenCloud's internal endpoint uses a self-signed cert.
func ProbeURL(ctx context.Context, url, auth string) (Probe, error) {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	args := []string{"-v", "error", "-print_format", "json", "-show_streams", "-show_format"}
	if auth != "" {
		args = append(args, "-headers", auth)
	}
	if strings.HasPrefix(strings.ToLower(url), "https://") {
		args = append(args, "-tls_verify", "0")
	}
	args = append(args, url)
	var stderr strings.Builder
	cmd := exec.CommandContext(ctx, "ffprobe", args...)
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if len(msg) > 240 {
			msg = msg[len(msg)-240:]
		}
		return Probe{}, fmt.Errorf("ffprobe: %w: %s", err, msg)
	}
	return Parse(out)
}

// Dims returns the displayed video width and height, applying the rotation
// stored in the container (vertical phone videos).
func (p Probe) Dims() (int, int, bool) {
	for _, s := range p.Streams {
		if s.CodecType != "video" {
			continue
		}
		rot := 0
		if r, ok := s.Tags["rotate"]; ok {
			if n, err := strconv.Atoi(r); err == nil {
				rot = n
			}
		}
		for _, sd := range s.SideData {
			if sd.Rotation != 0 {
				rot = int(sd.Rotation)
			}
		}
		rot = ((rot % 360) + 360) % 360
		w, h := s.Width, s.Height
		if w <= 0 || h <= 0 {
			return 0, 0, false
		}
		if rot == 90 || rot == 270 {
			w, h = h, w
		}
		return w, h, true
	}
	return 0, 0, false
}

// Playable reports whether every audio/video stream uses a codec browsers can
// play natively (h264/vp8/vp9/av1 + aac/mp3/opus/vorbis).
func (p Probe) Playable() bool {
	videoOK := false
	for _, s := range p.Streams {
		name := strings.ToLower(s.CodecName)
		switch s.CodecType {
		case "video":
			if !playableVideo[name] {
				return false
			}
			videoOK = true
		case "audio":
			if !playableAudio[name] {
				return false
			}
		}
	}
	return videoOK
}
