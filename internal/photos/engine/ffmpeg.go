package engine

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"gopkg.in/vansante/go-ffprobe.v2"
)

// FfmpegCli is adapted from PhotoView's executable_worker.FfmpegCli.
// Encoding is done by FFmpeg (MP4, AVC/AAC, 1080 px box, faststart) and video
// thumbnails at 25% of the clip duration.
type FfmpegCli struct {
	path       string
	videoCodec string
	err        error
}

const defaultCodec = "h264"

var hwAccToCodec = map[string]string{
	"qsv":   defaultCodec + "_qsv",
	"vaapi": defaultCodec + "_vaapi",
	"nvenc": defaultCodec + "_nvenc",
}

func newFfmpegCli() (*FfmpegCli, error) {
	if truthy(os.Getenv("OCAPPS_DISABLE_VIDEO_ENCODING")) {
		return nil, fmt.Errorf("video encoding disabled (OCAPPS_DISABLE_VIDEO_ENCODING)")
	}
	path, err := exec.LookPath("ffmpeg")
	if err != nil {
		return nil, fmt.Errorf("ffmpeg not found: %w", err)
	}
	version, err := exec.Command(path, "-version").Output()
	if err != nil {
		return nil, fmt.Errorf("ffmpeg %q not executable: %w", path, err)
	}
	codec := defaultCodec
	hwAcc := os.Getenv("OCAPPS_VIDEO_HARDWARE_ACCELERATION")
	if c, ok := hwAccToCodec[hwAcc]; ok {
		codec = c
	} else if strings.HasPrefix(hwAcc, "_") {
		codec = hwAcc[1:]
	}
	log.Printf("found ffmpeg: %s (codec %s)", strings.Split(string(version), "\n")[0], codec)
	return &FfmpegCli{path: path, videoCodec: codec}, nil
}

func truthy(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func (cli *FfmpegCli) IsInstalled() bool {
	return cli != nil && cli.err == nil
}

// EncodeMp4 transcodes any input to browser-compatible H.264/AAC MP4.
func (cli *FfmpegCli) EncodeMp4(inputPath, outputPath string) error {
	if cli == nil || cli.err != nil {
		if cli != nil {
			return fmt.Errorf("encoding video %q error: %w", inputPath, cli.err)
		}
		return fmt.Errorf("encoding video %q error: ffmpeg not initialized", inputPath)
	}
	args := []string{
		"-i", inputPath,
		"-vcodec", cli.videoCodec,
		"-acodec", "aac",
		"-vf", "scale='min(1080,iw)':'min(1080,ih)':force_original_aspect_ratio=decrease:force_divisible_by=2",
		"-movflags", "+faststart+use_metadata_tags",
		outputPath,
	}
	cmd := exec.Command(cli.path, args...)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("encoding video with %q %v error: %w", cli.path, args, err)
	}
	return nil
}

// EncodeVideoThumbnail extracts one JPEG frame at 25% of the duration.
func (cli *FfmpegCli) EncodeVideoThumbnail(inputPath, outputPath string, probeData *ffprobe.ProbeData) error {
	if cli == nil || cli.err != nil {
		if cli != nil {
			return fmt.Errorf("encoding video thumbnail %q error: %w", inputPath, cli.err)
		}
		return fmt.Errorf("encoding video thumbnail %q error: ffmpeg not initialized", inputPath)
	}
	if probeData == nil || probeData.Format == nil {
		return fmt.Errorf("missing video metadata for %q", inputPath)
	}
	thumbnailOffsetSeconds := strconv.FormatFloat(probeData.Format.DurationSeconds*0.25, 'f', 0, 64)
	args := []string{
		"-ss", thumbnailOffsetSeconds,
		"-i", inputPath,
		"-vframes", "1",
		"-an",
		"-vf", "scale='min(1024,iw)':'min(1024,ih)':force_original_aspect_ratio=decrease:force_divisible_by=2",
		outputPath,
	}
	cmd := exec.Command(cli.path, args...)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("encoding video thumbnail with %q %v error: %w", cli.path, args, err)
	}
	return nil
}
