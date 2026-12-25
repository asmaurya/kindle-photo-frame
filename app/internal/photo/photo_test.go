package photo

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func jpegBytes(img image.Image) []byte {
	b := bytes.NewBuffer(nil)
	if err := jpeg.Encode(b, img, &jpeg.Options{Quality: 95}); err != nil {
		panic(err)
	}
	return b.Bytes()
}

func pngBytes(img image.Image) []byte {
	b := bytes.NewBuffer(nil)
	if err := png.Encode(b, img); err != nil {
		panic(err)
	}
	return b.Bytes()
}

// jpegWithOrientation inserts an EXIF APP1 segment carrying the orientation.
func jpegWithOrientation(data []byte, orientation int, bigEndian bool) []byte {
	var bo binary.ByteOrder = binary.LittleEndian
	tiff := []byte("II")
	if bigEndian {
		bo = binary.BigEndian
		tiff = []byte("MM")
	}
	buf := bytes.NewBuffer(nil)
	buf.Write(tiff)
	binary.Write(buf, bo, uint16(0x002A))
	binary.Write(buf, bo, uint32(8))
	binary.Write(buf, bo, uint16(1))
	binary.Write(buf, bo, uint16(0x0112))
	binary.Write(buf, bo, uint16(3))
	binary.Write(buf, bo, uint32(1))
	binary.Write(buf, bo, uint16(orientation))
	binary.Write(buf, bo, uint16(0))
	payload := append([]byte("Exif\x00\x00"), buf.Bytes()...)
	seg := []byte{0xFF, 0xE1, 0, 0}
	binary.BigEndian.PutUint16(seg[2:], uint16(len(payload)+2))
	out := append([]byte{0xFF, 0xD8}, seg...)
	out = append(out, payload...)
	out = append(out, data[2:]...)
	return out
}

// solid returns a w×h image with the given gray level.
func solidGray(w, h int, v uint8) *image.Gray {
	img := image.NewGray(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = v
	}
	return img
}

func TestDecodeJPEG(t *testing.T) {
	src := solidGray(40, 30, 200)
	img, err := DecodeBytes(jpegBytes(src))
	if err != nil {
		t.Fatal(err)
	}
	if img.Rect.Dx() != 40 || img.Rect.Dy() != 30 {
		t.Fatalf("dims = %v", img.Rect)
	}
	for _, v := range img.Pix {
		if math.Abs(float64(int(v)-200)) > 12 {
			t.Fatalf("pixel value %d too far from 200", v)
		}
	}
}

func TestDecodeColorJPEGUsesLuma(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			src.Set(x, y, color.RGBA{R: 255, G: 0, B: 0, A: 255})
		}
	}
	img, err := DecodeBytes(jpegBytes(src))
	if err != nil {
		t.Fatal(err)
	}
	// Pure red luma is about 76.
	got := int(img.Pix[img.PixOffset(8, 8)])
	if got < 55 || got > 95 {
		t.Fatalf("red luma = %d, want ~76", got)
	}
}

func TestDecodePNG(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 20, 10))
	for y := 0; y < 10; y++ {
		for x := 0; x < 20; x++ {
			if x < 10 {
				src.Set(x, y, color.NRGBA{0, 0, 0, 255})
			} else {
				src.Set(x, y, color.NRGBA{255, 255, 255, 255})
			}
		}
	}
	img, err := DecodeBytes(pngBytes(src))
	if err != nil {
		t.Fatal(err)
	}
	if img.Rect.Dx() != 20 || img.Rect.Dy() != 10 {
		t.Fatalf("dims = %v", img.Rect)
	}
	if img.Pix[img.PixOffset(2, 5)] != 0 || img.Pix[img.PixOffset(15, 5)] != 255 {
		t.Fatalf("values = %d, %d", img.Pix[img.PixOffset(2, 5)], img.Pix[img.PixOffset(15, 5)])
	}
}

func TestDecodeRejectsNonImage(t *testing.T) {
	for _, data := range [][]byte{nil, []byte("hello"), []byte("\x89PNG\r\n\x1a\n garbage")} {
		if _, err := DecodeBytes(data); err == nil || !errors.Is(err, ErrNotImage) {
			t.Fatalf("input %q: got %v, want ErrNotImage", data, err)
		}
	}
	// A GIF is a valid image but not accepted.
	var b bytes.Buffer
	// Minimal GIF89a header only; DecodeConfig can identify it.
	b.WriteString("GIF89a\x01\x00\x01\x00\x00\x00\x00;")
	if _, err := DecodeBytes(b.Bytes()); !errors.Is(err, ErrNotImage) {
		t.Fatalf("GIF should be rejected, got %v", err)
	}
}

func TestDecodeRejectsOverMaxPixels(t *testing.T) {
	// Build a PNG header claiming 10000×10000 (100 MP) with a valid CRC.
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:], 10000)
	binary.BigEndian.PutUint32(ihdr[4:], 10000)
	ihdr[8] = 8 // bit depth
	ihdr[9] = 0 // grayscale
	var b bytes.Buffer
	b.Write([]byte("\x89PNG\r\n\x1a\n"))
	chunk := func(typ string, data []byte) {
		b.Write([]byte{0, 0, 0, 0})
		l := b.Len()
		binary.BigEndian.PutUint32(b.Bytes()[l-4:], uint32(len(data)))
		b.WriteString(typ)
		b.Write(data)
		crc := crc32.NewIEEE()
		crc.Write([]byte(typ))
		crc.Write(data)
		b.Write([]byte{0, 0, 0, 0})
		binary.BigEndian.PutUint32(b.Bytes()[b.Len()-4:], crc.Sum32())
	}
	chunk("IHDR", ihdr)
	if _, err := DecodeBytes(b.Bytes()); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("got %v, want ErrTooLarge", err)
	}
}

func TestExifOrientationParsing(t *testing.T) {
	base := jpegBytes(solidGray(8, 8, 128))
	if got := exifOrientation(base); got != 1 {
		t.Fatalf("plain JPEG orientation = %d", got)
	}
	for _, big := range []bool{false, true} {
		for o := 1; o <= 8; o++ {
			data := jpegWithOrientation(base, o, big)
			if got := exifOrientation(data); got != o {
				t.Errorf("bigEndian=%v orientation %d parsed as %d", big, o, got)
			}
		}
	}
	if got := exifOrientation(dataWithNoTiffMagic(jpegBytes(solidGray(8, 8, 128)))); got != 1 {
		t.Fatalf("bad TIFF magic gave %d", got)
	}
}

func dataWithNoTiffMagic(base []byte) []byte {
	data := jpegWithOrientation(base, 6, false)
	// Corrupt the TIFF magic "II*\0" inside the Exif payload.
	i := bytes.Index(data, []byte("Exif\x00\x00"))
	if i >= 0 && i+12 < len(data) {
		copy(data[i+6:], []byte("XX\x00\x00"))
	}
	return data
}

func TestOrientAllValues(t *testing.T) {
	// 2 wide × 3 tall image where value = y*10 + x:
	//  0  1
	// 10 11
	// 20 21
	src := image.NewGray(image.Rect(0, 0, 2, 3))
	vals := [][]uint8{{0, 1}, {10, 11}, {20, 21}}
	for y := 0; y < 3; y++ {
		for x := 0; x < 2; x++ {
			src.Pix[y*src.Stride+x] = vals[y][x]
		}
	}
	expect := map[int][][]uint8{
		2: {{1, 0}, {11, 10}, {21, 20}},
		3: {{21, 20}, {11, 10}, {1, 0}},
		4: {{20, 21}, {10, 11}, {0, 1}},
		5: {{0, 10, 20}, {1, 11, 21}},
		6: {{20, 10, 0}, {21, 11, 1}},
		7: {{21, 11, 1}, {20, 10, 0}},
		8: {{1, 11, 21}, {0, 10, 20}},
	}
	for o, want := range expect {
		got := orient(src, o)
		if got.Rect.Dy() != len(want) || got.Rect.Dx() != len(want[0]) {
			t.Fatalf("orientation %d: dims %v, want %dx%d", o, got.Rect, len(want[0]), len(want))
		}
		for y := range want {
			for x := range want[y] {
				if v := got.Pix[y*got.Stride+x]; v != want[y][x] {
					t.Errorf("orientation %d: pixel (%d,%d) = %d, want %d", o, x, y, v, want[y][x])
				}
			}
		}
	}
}

func TestDecodeJPEGAppliesOrientation(t *testing.T) {
	// 60 wide × 20 tall: rotate 90 CW should give 20 wide × 60 tall.
	base := jpegBytes(solidGray(60, 20, 128))
	img, err := DecodeBytes(jpegWithOrientation(base, 6, false))
	if err != nil {
		t.Fatal(err)
	}
	if img.Rect.Dx() != 20 || img.Rect.Dy() != 60 {
		t.Fatalf("dims = %v, want 20x60", img.Rect)
	}
}

func TestDecodeJPEGPNGFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.png")
	if err := os.WriteFile(p, pngBytes(solidGray(12, 12, 77)), 0o644); err != nil {
		t.Fatal(err)
	}
	img, err := Decode(p)
	if err != nil {
		t.Fatal(err)
	}
	if img.Pix[0] != 77 {
		t.Fatalf("value = %d", img.Pix[0])
	}
	if _, err := Decode(filepath.Join(dir, "missing.png")); !os.IsNotExist(err) {
		t.Fatalf("missing file error = %v", err)
	}
}

func TestFitRect(t *testing.T) {
	const dw, dh = 1072, 1448
	check := func(name string, sw, sh int, want image.Rectangle) {
		t.Helper()
		got := FitRect(sw, sh, dw, dh)
		if got != want {
			t.Fatalf("%s: FitRect(%d,%d) = %v, want %v", name, sw, sh, got, want)
		}
	}
	check("same ratio", 1072, 1448, image.Rect(0, 0, 1072, 1448))
	check("4:3 portrait wider", 1200, 1600, image.Rect(0, 9, 1072, 1438))
	check("landscape", 4000, 3000, image.Rect(0, 322, 1072, 1126))
	check("small upscaled", 100, 50, image.Rect(0, 456, 1072, 992))
	check("panorama", 10000, 100, image.Rect(0, 718, 1072, 729))
	check("tall", 100, 10000, image.Rect(529, 0, 543, 1448))
	if got := FitRect(0, 0, dw, dh); !got.Empty() {
		t.Fatalf("zero source = %v", got)
	}
}

func TestFitKeepsAspectAndCentres(t *testing.T) {
	for _, tc := range [][2]int{{3000, 2000}, {2000, 3000}, {500, 300}, {120, 4000}, {1072, 1448}} {
		sw, sh := tc[0], tc[1]
		r := FitRect(sw, sh, 1072, 1448)
		if r.Min.X < 0 || r.Min.Y < 0 || r.Max.X > 1072 || r.Max.Y > 1448 {
			t.Fatalf("%v outside screen: %v", tc, r)
		}
		if r.Dx() <= 0 || r.Dy() <= 0 {
			t.Fatalf("%v empty rect %v", tc, r)
		}
		// Centred: left and right margins differ by at most 1 px.
		if l, rt := r.Min.X, 1072-r.Max.X; l-rt > 1 || rt-l > 1 {
			t.Fatalf("%v not centred horizontally: %v", tc, r)
		}
		if tp, bt := r.Min.Y, 1448-r.Max.Y; tp-bt > 1 || bt-tp > 1 {
			t.Fatalf("%v not centred vertically: %v", tc, r)
		}
		if r.Dx() != 1072 && r.Dy() != 1448 {
			t.Fatalf("%v touches neither edge: %v", tc, r)
		}
		gotAspect := float64(r.Dx()) / float64(r.Dy())
		wantAspect := float64(sw) / float64(sh)
		if math.Abs(gotAspect-wantAspect) > 0.01 {
			t.Fatalf("%v aspect %.4f, want %.4f", tc, gotAspect, wantAspect)
		}
	}
}

func TestFitDrawsOnWhiteCentred(t *testing.T) {
	// 10 wide × 20 tall all-black photo on a 100×100 canvas -> rect x=25..75, y=0..100.
	src := solidGray(10, 20, 0)
	dst := solidGray(100, 100, 123)
	Fit(dst, src)
	// Margins are white.
	if dst.Pix[0] != 255 || dst.Pix[dst.PixOffset(99, 50)] != 255 || dst.Pix[dst.PixOffset(10, 99)] != 255 {
		t.Fatalf("margins not white: %d %d %d", dst.Pix[0], dst.Pix[dst.PixOffset(99, 50)], dst.Pix[dst.PixOffset(10, 99)])
	}
	// Inside the photo is black.
	if dst.Pix[dst.PixOffset(50, 50)] != 0 || dst.Pix[dst.PixOffset(25, 0)] != 0 || dst.Pix[dst.PixOffset(74, 99)] != 0 {
		t.Fatal("photo area not drawn")
	}
	// Just outside the photo is white.
	if dst.Pix[dst.PixOffset(24, 50)] != 255 || dst.Pix[dst.PixOffset(75, 50)] != 255 {
		t.Fatal("photo drawn outside its rect")
	}
}

func TestFitScalesSmallImageUp(t *testing.T) {
	// 2×2 quadrant photo scaled up to fill a 200×200 canvas.
	src := image.NewGray(image.Rect(0, 0, 2, 2))
	src.Pix = []uint8{0, 255, 200, 0} // TL black, TR white, BL light, BR black
	dst := solidGray(200, 200, 42)
	Fit(dst, src)
	// Sample well inside each quadrant, away from the blurred borders.
	if v := dst.Pix[dst.PixOffset(20, 20)]; v > 20 {
		t.Fatalf("TL = %d, want ~0", v)
	}
	if v := dst.Pix[dst.PixOffset(180, 20)]; v < 235 {
		t.Fatalf("TR = %d, want ~255", v)
	}
	if v := dst.Pix[dst.PixOffset(20, 180)]; v < 180 || v > 220 {
		t.Fatalf("BL = %d, want ~200", v)
	}
	if v := dst.Pix[dst.PixOffset(180, 180)]; v > 20 {
		t.Fatalf("BR = %d, want ~0", v)
	}
}

func TestScaleGrayBoxAverages(t *testing.T) {
	// 4 wide × 1 tall: [0, 0, 255, 255] -> 1 wide × 1 tall = ~128.
	src := image.NewGray(image.Rect(0, 0, 4, 1))
	src.Pix = []uint8{0, 0, 255, 255}
	got := scaleGray(src, 1, 1)
	if v := got.Pix[0]; v < 125 || v > 130 {
		t.Fatalf("box average = %d, want ~128", v)
	}
	// 2→4 upscale of [0, 255] gives a gradient that keeps the ends.
	src = image.NewGray(image.Rect(0, 0, 2, 1))
	src.Pix = []uint8{0, 255}
	up := scaleGray(src, 4, 1)
	if up.Pix[0] > 20 || up.Pix[3] < 235 {
		t.Fatalf("upscale ends = %v", up.Pix)
	}
	// Constant image stays constant.
	src = solidGray(50, 70, 99)
	got = scaleGray(src, 13, 17)
	for _, v := range got.Pix {
		if v != 99 {
			t.Fatalf("constant image changed to %d", v)
		}
	}
}
