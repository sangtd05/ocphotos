package engine

import (
	"fmt"
	"log"

	"gopkg.in/gographics/imagick.v3/imagick"
)

// MagickWand is copied from PhotoView's executable_worker.MagickWand:
// ImageMagick AutoOrient/thumbnail/JPEG encoding for images, HEIC and RAW.
type MagickWand struct {
	initialized bool
}

func newMagickWand() *MagickWand {
	imagick.Initialize()
	verstr, vernum := imagick.GetVersion()
	log.Printf("found ImageMagick: %s (%d)", verstr, vernum)
	return &MagickWand{initialized: true}
}

func (cli *MagickWand) Terminate() {
	if cli == nil || !cli.initialized {
		return
	}
	cli.initialized = false
	imagick.Terminate()
}

func (cli *MagickWand) IsInstalled() bool {
	return cli != nil && cli.initialized
}

func (cli *MagickWand) EncodeJpeg(inputPath, outputPath string, jpegQuality uint) error {
	wand, err := cli.createWandFromFile(inputPath)
	if err != nil {
		return err
	}
	defer wand.Destroy()
	if err := wand.SetFormat("JPEG"); err != nil {
		return fmt.Errorf("ImagickWand set JPEG format for %q error: %w", inputPath, err)
	}
	if err := wand.SetImageCompressionQuality(jpegQuality); err != nil {
		return fmt.Errorf("ImagickWand set JPEG quality %d for %q error: %w", jpegQuality, inputPath, err)
	}
	if err := wand.WriteImage(outputPath); err != nil {
		return fmt.Errorf("ImagickWand write %q error: %w", outputPath, err)
	}
	return nil
}

func (cli *MagickWand) GenerateThumbnail(inputPath, outputPath string, width, height uint) error {
	wand, err := cli.createWandFromFile(inputPath)
	if err != nil {
		return err
	}
	defer wand.Destroy()
	if err := wand.ThumbnailImage(width, height); err != nil {
		return fmt.Errorf("ImagickWand generate thumbnail for %q error: %w", inputPath, err)
	}
	if err := wand.SetFormat("JPEG"); err != nil {
		return fmt.Errorf("ImagickWand set JPEG format for %q error: %w", inputPath, err)
	}
	if err := wand.SetImageCompressionQuality(70); err != nil {
		return fmt.Errorf("ImagickWand set JPEG quality 70 for %q error: %w", inputPath, err)
	}
	if err := wand.WriteImage(outputPath); err != nil {
		return fmt.Errorf("ImagickWand write %q error: %w", outputPath, err)
	}
	return nil
}

func (cli *MagickWand) IdentifyDimension(inputPath string) (width, height uint, reterr error) {
	wand, err := cli.createWandFromFile(inputPath)
	if err != nil {
		reterr = err
		return
	}
	defer wand.Destroy()
	return wand.GetImageWidth(), wand.GetImageHeight(), nil
}

// GenerateThumbnailMax is PhotoView's ThumbnailScale box applied to an
// arbitrary long-side limit: the image aspect ratio is preserved, never
// enlarged, and EXIF orientation is already applied by createWandFromFile.
func (cli *MagickWand) GenerateThumbnailMax(inputPath, outputPath string, maxSize uint) error {
	w, h, err := cli.IdentifyDimension(inputPath)
	if err != nil {
		return err
	}
	if w == 0 || h == 0 {
		return fmt.Errorf("image has no dimensions")
	}
	if w > maxSize || h > maxSize {
		if w >= h {
			h = h * maxSize / w
			w = maxSize
		} else {
			w = w * maxSize / h
			h = maxSize
		}
	}
	if w == 0 {
		w = 1
	}
	if h == 0 {
		h = 1
	}
	return cli.GenerateThumbnail(inputPath, outputPath, w, h)
}

func (cli *MagickWand) createWandFromFile(inputPath string) (*imagick.MagickWand, error) {
	if !cli.IsInstalled() {
		return nil, fmt.Errorf("ImagickWand is not initialized")
	}
	wand := imagick.NewMagickWand()
	if err := wand.ReadImage(inputPath); err != nil {
		wand.Destroy()
		return nil, fmt.Errorf("ImagickWand read %q error: %w", inputPath, err)
	}
	if err := wand.AutoOrientImage(); err != nil {
		wand.Destroy()
		return nil, fmt.Errorf("ImagickWand auto-orient %q error: %w", inputPath, err)
	}
	if err := wand.SetImageOrientation(imagick.ORIENTATION_TOP_LEFT); err != nil {
		wand.Destroy()
		return nil, fmt.Errorf("ImagickWand set orientation for %q error: %w", inputPath, err)
	}
	if wand.GetImageAlphaChannel() {
		bg := imagick.NewPixelWand()
		bg.SetColor("white")
		if err := wand.SetImageBackgroundColor(bg); err == nil {
			if flat := wand.MergeImageLayers(imagick.IMAGE_LAYER_FLATTEN); flat != nil {
				wand.Destroy()
				wand = flat
			}
		}
		bg.Destroy()
	}
	return wand, nil
}
