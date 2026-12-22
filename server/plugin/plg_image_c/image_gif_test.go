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
	if out := thumbnail(t, encodeGif(t, 1, 1, 4000, 4000)); !isWebp(out) {
		t.Fatalf("expected a webp thumbnail, got %d bytes", len(out))
	}
}

// webpSize returns the canvas size of a WebP file (VP8X, VP8 or VP8L), or 0, 0 when b is not
// a WebP file it can read.
func webpSize(b []byte) (int, int) {
	if !isWebp(b) || len(b) < 30 {
		return 0, 0
	}
	switch string(b[12:16]) {
	case "VP8X":
		w := 1 + (int(b[24]) | int(b[25])<<8 | int(b[26])<<16)
		h := 1 + (int(b[27]) | int(b[28])<<8 | int(b[29])<<16)
		return w, h
	case "VP8 ":
		return int(b[26]) | int(b[27]&0x3f)<<8, int(b[28]) | int(b[29]&0x3f)<<8
	case "VP8L":
		bits := uint32(b[21]) | uint32(b[22])<<8 | uint32(b[23])<<16 | uint32(b[24])<<24
		return int(bits&0x3fff) + 1, int(bits>>14&0x3fff) + 1
	}
	return 0, 0
}

// Regression test: the scale came from the width only, so a tall narrow screen was not
// downscaled and the thumbnail buffer was as large as the canvas.
func TestGifThumbnailOfTallNarrowScreenIsDownscaled(t *testing.T) {
	out := thumbnail(t, encodeGif(t, 1, 1, 300, 65535))
	w, h := webpSize(out)
	if w == 0 || w > 300 || h > 300 {
		t.Fatalf("thumbnail is %dx%d, want both sides at most 300", w, h)
	}
}

func TestGifThumbnailOfOversizedScreenIsRefused(t *testing.T) {
	if out := thumbnail(t, encodeGif(t, 1, 1, 65535, 65535)); len(out) != 0 {
		t.Fatalf("expected no thumbnail for a 65535x65535 screen, got %d bytes", len(out))
	}
}

// Regression test: only the logical screen was capped, after the whole first frame had been
// decoded, so a small screen with a huge, well-compressed frame made the decoder allocate the
// frame (up to 2 GB) from a file of a few megabytes.
func TestGifThumbnailOfOversizedFrameIsRefused(t *testing.T) {
	if out := thumbnail(t, encodeGif(t, 6000, 6000, 1, 1)); len(out) != 0 {
		t.Fatalf("expected no thumbnail for a 6000x6000 frame, got %d bytes", len(out))
	}
}

// A frame placed at (3,3) on a 4x4 screen lies partly outside it: only the part on the
// screen is drawn.
func TestGifThumbnailOfFrameOutsideTheScreen(t *testing.T) {
	img := image.NewPaletted(image.Rect(3, 3, 5, 5), color.Palette{color.Black, color.White})
	var buf bytes.Buffer
	if err := gifenc.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	b := buf.Bytes()
	b[6], b[7], b[8], b[9] = 4, 0, 4, 0
	if out := thumbnail(t, b); !isWebp(out) {
		t.Fatalf("expected a webp thumbnail, got %d bytes", len(out))
	}
}

// A 1x1 GIF whose single pixel uses colour index 3 while the colour table has 2 entries.
// Built by hand so the file carries exactly that index.
var gifWithColourIndexOutsideTheTable = []byte{
	'G', 'I', 'F', '8', '9', 'a',
	0x01, 0x00, 0x01, 0x00, 0x80, 0x00, 0x00, // screen 1x1, global colour table of 2 entries
	0x00, 0x00, 0x00, 0xFF, 0xFF, 0xFF, // colour table: black, white
	0x2C, 0x00, 0x00, 0x00, 0x00, 0x01, 0x00, 0x01, 0x00, 0x00, // frame 1x1 at (0,0)
	0x02, 0x02, 0x5C, 0x01, 0x00, // LZW min code size 2, codes: clear, 3, end
	0x3B,
}

func TestGifThumbnailWithColourIndexOutsideTheTable(t *testing.T) {
	if out := thumbnail(t, gifWithColourIndexOutsideTheTable); !isWebp(out) {
		t.Fatalf("expected a webp thumbnail, got %d bytes", len(out))
	}
}
