package api

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"

	"github.com/sangtd05/ocphotos/internal/common/webdav"
	"github.com/sangtd05/ocphotos/internal/photos/store"
)

var playableVideoCodecs = map[string]bool{"h264": true, "vp8": true, "vp9": true, "av1": true}
var playableAudioCodecs = map[string]bool{"aac": true, "mp3": true, "opus": true, "vorbis": true}

type ffprobeOutput struct {
	Streams []struct {
		CodecType string `json:"codec_type"`
		CodecName string `json:"codec_name"`
	} `json:"streams"`
}

func codecsPlayable(data []byte) bool {
	var out ffprobeOutput
	if err := json.Unmarshal(data, &out); err != nil {
		return false
	}
	videoOK := false
	for _, st := range out.Streams {
		switch st.CodecType {
		case "video":
			if !playableVideoCodecs[strings.ToLower(st.CodecName)] {
				return false
			}
			videoOK = true
		case "audio":
			if !playableAudioCodecs[strings.ToLower(st.CodecName)] {
				return false
			}
		}
	}
	return videoOK
}

func (s *Server) transcodeDir() string {
	if s.cfg.TranscodeDir != "" {
		return s.cfg.TranscodeDir
	}
	return filepath.Join(os.TempDir(), "ocphotos-video")
}

func (s *Server) videoCacheKey(a store.Asset) string {
	h := sha1.Sum([]byte("v1|" + a.Path + "|" + etagFor(a)))
	return hex.EncodeToString(h[:])
}

func (s *Server) videoDecision(ctx context.Context, dav *webdav.Client, a store.Asset, key string) bool {
	s.videoMu.Lock()
	if v, ok := s.videoPlayable[key]; ok {
		s.videoMu.Unlock()
		return v
	}
	if ch, busy := s.videoJobs[key]; busy {
		s.videoMu.Unlock()
		select {
		case <-ch:
		case <-ctx.Done():
			return true
		}
		s.videoMu.Lock()
		v, ok := s.videoPlayable[key]
		s.videoMu.Unlock()
		if ok {
			return v
		}
		return true
	}
	ch := make(chan struct{})
	s.videoJobs[key] = ch
	s.videoMu.Unlock()

	playable := s.probePlayable(ctx, dav, a)
	s.videoMu.Lock()
	s.videoPlayable[key] = playable
	delete(s.videoJobs, key)
	close(ch)
	s.videoMu.Unlock()
	return playable
}

func (s *Server) probePlayable(ctx context.Context, dav *webdav.Client, a store.Asset) bool {
	ext := strings.ToLower(path.Ext(a.Path))
	probe, err := os.CreateTemp(s.transcodeDir(), "probe-*"+ext)
	if err != nil {
		_ = os.MkdirAll(s.transcodeDir(), 0o755)
		probe, err = os.CreateTemp(s.transcodeDir(), "probe-*"+ext)
		if err != nil {
			s.log.Warn("probe temp", "err", err)
			return true
		}
	}
	defer func() { _ = os.Remove(probe.Name()) }()
	data, err := dav.GetRange(ctx, a.Path, 0, 8<<20)
	if err != nil {
		return true
	}
	if _, err := probe.Write(data); err != nil {
		_ = probe.Close()
		return true
	}
	_ = probe.Close()
	cmd := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-print_format", "json", "-show_streams", probe.Name())
	out, err := cmd.Output()
	if err != nil {
		return false
	}
	return codecsPlayable(out)
}

func (s *Server) serveTranscoded(w http.ResponseWriter, r *http.Request, file string) {
	w.Header().Set("Content-Type", "video/mp4")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; media-src 'self'; sandbox")
	http.ServeFile(w, r, file)
}

func (s *Server) transcodeOnce(ctx context.Context, dav *webdav.Client, a store.Asset, key, out string) error {
	s.videoMu.Lock()
	if ch, busy := s.videoJobs[key]; busy {
		s.videoMu.Unlock()
		select {
		case <-ch:
		case <-ctx.Done():
			return ctx.Err()
		}
		if _, err := os.Stat(out); err == nil {
			return nil
		}
		return errors.New("transcode failed")
	}
	ch := make(chan struct{})
	s.videoJobs[key] = ch
	s.videoMu.Unlock()
	defer func() {
		s.videoMu.Lock()
		delete(s.videoJobs, key)
		close(ch)
		s.videoMu.Unlock()
	}()

	dir := filepath.Join(s.transcodeDir(), key[:2])
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	inPath := filepath.Join(dir, key+".in")
	tmpOut := filepath.Join(dir, key+".tmp.mp4")
	rc, _, err := dav.Download(ctx, a.Path)
	if err != nil {
		return err
	}
	f, err := os.Create(inPath)
	if err != nil {
		_ = rc.Close()
		return err
	}
	_, err = io.Copy(f, rc)
	_ = rc.Close()
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(inPath)
		return err
	}
	defer func() { _ = os.Remove(inPath) }()

	cmd := exec.CommandContext(ctx, "ffmpeg", "-y", "-hide_banner", "-loglevel", "error",
		"-i", inPath,
		"-map", "0:v:0", "-map", "0:a:0?",
		"-c:v", "libx264", "-preset", "veryfast", "-crf", "23",
		"-vf", "scale='min(1920,iw)':-2",
		"-c:a", "aac", "-b:a", "128k",
		"-movflags", "+faststart",
		tmpOut)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		_ = os.Remove(tmpOut)
		return fmt.Errorf("ffmpeg: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	if err := os.Rename(tmpOut, out); err != nil {
		_ = os.Remove(tmpOut)
		return err
	}
	return nil
}

func (s *Server) serveVideo(w http.ResponseWriter, r *http.Request, dav *webdav.Client, a store.Asset) bool {
	key := s.videoCacheKey(a)
	out := filepath.Join(s.transcodeDir(), key[:2], key+".mp4")
	if _, err := os.Stat(out); err == nil {
		s.serveTranscoded(w, r, out)
		return true
	}
	if s.videoDecision(r.Context(), dav, a, key) {
		return false
	}
	if err := s.transcodeOnce(r.Context(), dav, a, key, out); err != nil {
		s.log.Warn("transcode", "id", a.ID, "err", err)
		return false
	}
	s.serveTranscoded(w, r, out)
	return true
}
