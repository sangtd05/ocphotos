// Package thumb - thumbnail generation and on-disk cache.
// Media processing is delegated to PhotoView's ImageMagick and FFmpeg workers
// (internal/photos/engine): photos, HEIC, RAW, orientation, video posters.
package thumb

import (
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"

	"github.com/sangtd05/ocphotos/internal/common/webdav"
	"github.com/sangtd05/ocphotos/internal/photos/engine"
	"gopkg.in/vansante/go-ffprobe.v2"
)

var ErrUnsupported = errors.New("format without a native decoder")

// Service generates and caches thumbnails. It is multi-owner (H8): it does
// NOT keep the DAV client - it arrives as a parameter with the credential of
// the owner of each request. The on-disk cache IS shared between users with no
// risk of collision: the cache key is sha1(href|etag|maxSize) and the href
// contains the space UUID of the user's personal space.
type Service struct {
	cacheDir  string
	decodeSem chan struct{}
	thumbFn   func(inputPath, outputPath string, maxSize uint) error
}

// maxDecodeConcurrency bounds how many thumbnails are decoded at the same
// time so a grid of large images does not exhaust the container memory.
const maxDecodeConcurrency = 2

func New(cacheDir string) (*Service, error) {
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return nil, err
	}
	if err := engine.Init(); err != nil {
		return nil, err
	}
	return &Service{
		cacheDir:  cacheDir,
		decodeSem: make(chan struct{}, maxDecodeConcurrency),
		thumbFn:   engine.Magick.GenerateThumbnailMax,
	}, nil
}

// cacheVersion salts the cache key: bump it whenever the generation of a
// thumbnail changes, so entries produced by the previous code are not served.
const cacheVersion = "v4"

func cacheKey(href, etag string, maxSize int) string {
	h := sha1.Sum([]byte(fmt.Sprintf("%s|%s|%s|%d", cacheVersion, href, etag, maxSize)))
	return hex.EncodeToString(h[:]) + ".jpg"
}

var probeMu sync.Mutex

// VideoPoster extracts a frame from the video with the PhotoView FFmpeg
// worker and caches it as JPEG. Downloads the video to a temporary file.
func (s *Service) VideoPoster(ctx context.Context, dav *webdav.Client, href, etag string, maxSize int) (string, error) {
	key := "v" + cacheKey(href, etag, maxSize)
	out := filepath.Join(s.cacheDir, key[:2], key)
	if _, err := os.Stat(out); err == nil {
		return out, nil
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return "", err
	}
	tmpIn := out + ".in"
	if err := downloadToFile(ctx, dav, href, tmpIn, 2<<30); err != nil {
		return "", err
	}
	defer func() { _ = os.Remove(tmpIn) }()

	probeMu.Lock()
	data, perr := ffprobe.ProbeURL(ctx, tmpIn)
	probeMu.Unlock()
	if perr != nil {
		return "", fmt.Errorf("video probe: %w", perr)
	}
	frame := out + ".frame.jpg"
	if err := engine.Ffmpeg.EncodeVideoThumbnail(tmpIn, frame, data); err != nil {
		_ = os.Remove(frame)
		return "", err
	}
	defer func() { _ = os.Remove(frame) }()
	if st, err := os.Stat(frame); err != nil || st.Size() == 0 {
		return "", errors.New("ffmpeg could not extract a frame")
	}
	tmpOut := out + ".tmp.jpg"
	if err := engine.Magick.GenerateThumbnailMax(frame, tmpOut, uint(maxSize)); err != nil {
		_ = os.Remove(tmpOut)
		return "", err
	}
	if st, err := os.Stat(tmpOut); err != nil || st.Size() == 0 {
		_ = os.Remove(tmpOut)
		return "", errors.New("could not scale the video poster")
	}
	return out, os.Rename(tmpOut, out)
}

// Get returns the path of the cached thumbnail, generating it when needed.
func (s *Service) Get(ctx context.Context, dav *webdav.Client, href, etag string, maxSize int) (string, error) {
	path, _, err := s.GetMeta(ctx, dav, href, etag, maxSize)
	return path, err
}

// GetMeta generates the thumbnail with ImageMagick and returns its cache path
// and the sha256 of the original bytes.
func (s *Service) GetMeta(ctx context.Context, dav *webdav.Client, href, etag string, maxSize int) (string, string, error) {
	key := cacheKey(href, etag, maxSize)
	out := filepath.Join(s.cacheDir, key[:2], key)
	if _, err := os.Stat(out); err == nil {
		return out, "", nil
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return "", "", err
	}
	tmpIn := out + ".in"
	sum, err := downloadToHash(ctx, dav, href, tmpIn, 120<<20)
	if err != nil {
		return "", "", err
	}
	defer func() { _ = os.Remove(tmpIn) }()

	select {
	case s.decodeSem <- struct{}{}:
	case <-ctx.Done():
		return "", "", ctx.Err()
	}
	tmpOut := out + ".tmp.jpg"
	err = s.thumbFn(tmpIn, tmpOut, uint(maxSize))
	<-s.decodeSem
	if err != nil {
		_ = os.Remove(tmpOut)
		return "", "", fmt.Errorf("%w: %v", ErrUnsupported, err)
	}
	if st, err := os.Stat(tmpOut); err != nil || st.Size() == 0 {
		_ = os.Remove(tmpOut)
		return "", "", fmt.Errorf("%w: empty thumbnail", ErrUnsupported)
	}
	if err := os.Rename(tmpOut, out); err != nil {
		_ = os.Remove(tmpOut)
		return "", "", err
	}
	return out, hex.EncodeToString(sum[:]), nil
}

func downloadToFile(ctx context.Context, dav *webdav.Client, href, path string, limit int64) error {
	rc, _, err := dav.Download(ctx, href)
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }()
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, io.LimitReader(rc, limit)); err != nil {
		_ = f.Close()
		_ = os.Remove(path)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(path)
		return err
	}
	return nil
}

func downloadToHash(ctx context.Context, dav *webdav.Client, href, path string, limit int64) ([32]byte, error) {
	var zero [32]byte
	rc, _, err := dav.Download(ctx, href)
	if err != nil {
		return zero, err
	}
	defer func() { _ = rc.Close() }()
	f, err := os.Create(path)
	if err != nil {
		return zero, err
	}
	h := sha256.New()
	if _, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(rc, limit)); err != nil {
		_ = f.Close()
		_ = os.Remove(path)
		return zero, err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(path)
		return zero, err
	}
	var sum [32]byte
	copy(sum[:], h.Sum(nil))
	return sum, nil
}
