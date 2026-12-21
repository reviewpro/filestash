package plg_image_c

import (
	"bytes"
	"image"
	"image/color"
	gifenc "image/gif"
	"io"
	"testing"
)

// encodeGif returns a valid GIF of one frame of frameW x frameH pixels whose logical screen
// is rewritten to screenW x screenH, the shape that made the thumbnailer read past the frame.
func encodeGif(t *testing.T, frameW, frameH, screenW, screenH int) []byte {
	t.Helper()
	img := image.NewPaletted(image.Rect(0, 0, frameW, frameH), color.Palette{color.Black, color.White})
	var buf bytes.Buffer
	if err := gifenc.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	b := buf.Bytes()
	// logical screen descriptor: width and height, little endian, right after "GIF89a"
	b[6], b[7] = byte(screenW), byte(screenW>>8)
	b[8], b[9] = byte(screenH), byte(screenH>>8)
	return b
}

func thumbnail(t *testing.T, in []byte) []byte {
	t.Helper()
	out, err := runner(gif)(io.NopCloser(bytes.NewReader(in)), -300)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	b, err := io.ReadAll(out)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func isWebp(b []byte) bool {
	return len(b) > 12 && string(b[0:4]) == "RIFF" && string(b[8:12]) == "WEBP"
}

func TestGifThumbnailOfRegularImage(t *testing.T) {
	if out := thumbnail(t, encodeGif(t, 64, 48, 64, 48)); !isWebp(out) {
		t.Fatalf("expected a webp thumbnail, got %d bytes", len(out))
	}
}

// Regression test: the thumbnailer walked the logical screen (SWidth x SHeight) over the
// raster of the first frame, which is only frame width x height bytes, so a 1x1 frame on a
// large screen read far past the buffer and crashed the whole process.
func TestGifThumbnailOfFrameSmallerThanScreenDoesNotCrash(t *testing.T) {
	out := thumbnail(t, encodeGif(t, 1, 1, 4000, 4000))
	if len(out) != 0 && !isWebp(out) {
		t.Fatalf("expected a webp thumbnail or no output, got %d bytes", len(out))
	}
}

func TestGifThumbnailOfOversizedScreenIsRefused(t *testing.T) {
	if out := thumbnail(t, encodeGif(t, 1, 1, 65535, 65535)); len(out) != 0 {
		t.Fatalf("expected no thumbnail for a 65535x65535 screen, got %d bytes", len(out))
	}
}
