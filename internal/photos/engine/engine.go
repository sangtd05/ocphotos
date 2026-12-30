// Package engine wraps the media executables used by ocphotos. The workers
// are adapted from PhotoView (AGPL-3.0, internal/thirdparty/NOTICE.txt):
// ImageMagick (MagickWand) for photos and FFmpeg for videos.
package engine

import (
	"fmt"
	"log"
	"os/exec"
	"strings"
	"sync"

	"gopkg.in/vansante/go-ffprobe.v2"
)

var (
	Magick *MagickWand
	Ffmpeg *FfmpegCli

	initOnce sync.Once
	initErr  error
)

// Init initializes the ImageMagick and FFmpeg workers once. It fails when a
// required executable or library is missing, so a broken image does not start
// silently as "no thumbnails".
func Init() error {
	initOnce.Do(func() {
		Magick = newMagickWand()
		if Magick == nil || !Magick.IsInstalled() {
			initErr = fmt.Errorf("image worker (ImageMagick) is not available")
			return
		}
		ff, ferr := newFfmpegCli()
		if ferr != nil {
			initErr = ferr
			return
		}
		Ffmpeg = ff
		if err := setFfprobePath(); err != nil {
			initErr = err
			return
		}
	})
	return initErr
}

func Close() {
	if Magick != nil {
		Magick.Terminate()
	}
}

func setFfprobePath() error {
	path, err := exec.LookPath("ffprobe")
	if err != nil {
		return fmt.Errorf("ffprobe not found: %w", err)
	}
	version, err := exec.Command(path, "-version").Output()
	if err != nil {
		return fmt.Errorf("ffprobe %q not executable: %w", path, err)
	}
	log.Printf("found ffprobe: %s", strings.Split(string(version), "\n")[0])
	ffprobe.SetFFProbeBinPath(path)
	return nil
}
