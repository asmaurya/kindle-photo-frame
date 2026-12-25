// Package photo decodes JPEG/PNG photos into grayscale, applies EXIF orientation
// and scales them to fit a screen.
package photo

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
)

// MaxPixels is the largest photo accepted. A bigger one could exhaust the
// Kindle's memory while decoding.
const MaxPixels = 50_000_000

// ErrTooLarge is returned for photos above MaxPixels.
var ErrTooLarge = errors.New("photo is larger than 50 megapixels")

// ErrNotImage is returned for bytes that are not a JPEG or PNG.
var ErrNotImage = errors.New("not a JPEG or PNG image")

// Decode reads a JPEG or PNG file and returns it as grayscale with EXIF
// orientation applied.
func Decode(path string) (*image.Gray, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return DecodeBytes(data)
}

// DecodeBytes decodes JPEG or PNG bytes into grayscale, rejecting images above
// MaxPixels and applying the JPEG EXIF orientation tag if present.
func DecodeBytes(data []byte) (*image.Gray, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "jpeg" && format != "png") {
		return nil, ErrNotImage
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, ErrNotImage
	}
	if int64(cfg.Width)*int64(cfg.Height) > MaxPixels {
		return nil, ErrTooLarge
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("cannot decode image: %w", err)
	}
	gray := toGray(img)
	if format == "jpeg" {
		if o := exifOrientation(data); o >= 2 && o <= 8 {
			gray = orient(gray, o)
		}
	}
	return gray, nil
}

func toGray(img image.Image) *image.Gray {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	out := image.NewGray(image.Rect(0, 0, w, h))
	switch m := img.(type) {
	case *image.Gray:
		for y := 0; y < h; y++ {
			srcOff := m.PixOffset(b.Min.X, b.Min.Y+y)
			copy(out.Pix[y*out.Stride:(y+1)*out.Stride], m.Pix[srcOff:srcOff+w])
		}
	case *image.YCbCr:
		// The Y plane is the full-resolution luma: exactly the grayscale we want.
		for y := 0; y < h; y++ {
			srcOff := m.YOffset(b.Min.X, b.Min.Y+y)
			copy(out.Pix[y*out.Stride:(y+1)*out.Stride], m.Y[srcOff:srcOff+w])
		}
	default:
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				c := color.GrayModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.Gray)
				out.Pix[y*out.Stride+x] = c.Y
			}
		}
	}
	return out
}

// orient applies an EXIF orientation value (2..8) to a grayscale image.
func orient(src *image.Gray, o int) *image.Gray {
	sw, sh := src.Rect.Dx(), src.Rect.Dy()
	dw, dh := sw, sh
	if o >= 5 {
		dw, dh = sh, sw
	}
	dst := image.NewGray(image.Rect(0, 0, dw, dh))
	for y := 0; y < dh; y++ {
		for x := 0; x < dw; x++ {
			var sx, sy int
			switch o {
			case 2: // mirror horizontal
				sx, sy = sw-1-x, y
			case 3: // rotate 180
				sx, sy = sw-1-x, sh-1-y
			case 4: // mirror vertical
				sx, sy = x, sh-1-y
			case 5: // transpose
				sx, sy = y, x
			case 6: // rotate 90 clockwise
				sx, sy = y, sh-1-x
			case 7: // transverse
				sx, sy = sw-1-y, sh-1-x
			case 8: // rotate 270 clockwise
				sx, sy = sw-1-y, x
			default:
				sx, sy = x, y
			}
			dst.Pix[y*dst.Stride+x] = src.Pix[sy*src.Stride+sx]
		}
	}
	return dst
}

// exifOrientation returns the EXIF orientation (1..8) of JPEG bytes, or 1.
func exifOrientation(data []byte) int {
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return 1
	}
	i := 2
	for i+4 <= len(data) {
		if data[i] != 0xFF {
			return 1
		}
		marker := data[i+1]
		if marker == 0xFF { // fill byte
			i++
			continue
		}
		if marker == 0x01 || (marker >= 0xD0 && marker <= 0xD7) {
			i += 2
			continue
		}
		if marker == 0xDA || marker == 0xD9 { // start of scan / end of image
			return 1
		}
		segLen := int(binary.BigEndian.Uint16(data[i+2:]))
		if segLen < 2 || i+2+segLen > len(data) {
			return 1
		}
		if marker == 0xE1 {
			seg := data[i+4 : i+2+segLen]
			if len(seg) >= 6 && string(seg[:6]) == "Exif\x00\x00" {
				return tiffOrientation(seg[6:])
			}
		}
		i += 2 + segLen
	}
	return 1
}

func tiffOrientation(t []byte) int {
	if len(t) < 8 {
		return 1
	}
	var bo binary.ByteOrder
	switch string(t[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return 1
	}
	if bo.Uint16(t[2:4]) != 0x002A {
		return 1
	}
	ifd := int(bo.Uint32(t[4:8]))
	if ifd < 0 || ifd+2 > len(t) {
		return 1
	}
	n := int(bo.Uint16(t[ifd : ifd+2]))
	for k := 0; k < n; k++ {
		e := ifd + 2 + k*12
		if e+12 > len(t) {
			return 1
		}
		if bo.Uint16(t[e:e+2]) == 0x0112 {
			v := int(bo.Uint16(t[e+8 : e+10]))
			if v >= 1 && v <= 8 {
				return v
			}
			return 1
		}
	}
	return 1
}

// FitRect returns the centred rectangle inside a dw×dh screen where a sw×sh
// photo is drawn, keeping its aspect ratio (the whole photo is visible).
func FitRect(sw, sh, dw, dh int) image.Rectangle {
	if sw <= 0 || sh <= 0 || dw <= 0 || dh <= 0 {
		return image.Rectangle{}
	}
	var w, h int
	// Compare sw/sh with dw/dh without division.
	if int64(sw)*int64(dh) > int64(dw)*int64(sh) {
		// Wider than the screen: fit the width.
		w = dw
		h = int((int64(sh)*int64(dw) + int64(sw)/2) / int64(sw))
	} else {
		h = dh
		w = int((int64(sw)*int64(dh) + int64(sh)/2) / int64(sh))
	}
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	if w > dw {
		w = dw
	}
	if h > dh {
		h = dh
	}
	x := (dw - w) / 2
	y := (dh - h) / 2
	return image.Rect(x, y, x+w, y+h)
}

// Fit fills dst with white and draws src scaled to fit, centred. The whole
// photo is visible; nothing is cropped.
func Fit(dst *image.Gray, src *image.Gray) {
	b := dst.Rect
	for y := b.Min.Y; y < b.Max.Y; y++ {
		row := dst.Pix[dst.PixOffset(b.Min.X, y):]
		for x := 0; x < b.Dx(); x++ {
			row[x] = 0xFF
		}
	}
	sw, sh := src.Rect.Dx(), src.Rect.Dy()
	if sw <= 0 || sh <= 0 {
		return
	}
	r := FitRect(sw, sh, b.Dx(), b.Dy())
	if r.Empty() {
		return
	}
	scaled := scaleGray(src, r.Dx(), r.Dy())
	off := dst.PixOffset(b.Min.X+r.Min.X, b.Min.Y+r.Min.Y)
	for y := 0; y < r.Dy(); y++ {
		copy(dst.Pix[off+y*dst.Stride:off+y*dst.Stride+r.Dx()], scaled.Pix[y*scaled.Stride:y*scaled.Stride+r.Dx()])
	}
}

type tap struct {
	i int
	w float64
}

// weights builds normalised taps for each of dstN outputs over srcN inputs.
// Downscaling averages the covered source range (box filter); upscaling
// interpolates linearly.
func weights(srcN, dstN int) [][]tap {
	out := make([][]tap, dstN)
	if srcN == dstN {
		for j := 0; j < dstN; j++ {
			out[j] = []tap{{i: j, w: 1}}
		}
		return out
	}
	if srcN > dstN {
		scale := float64(srcN) / float64(dstN)
		for j := 0; j < dstN; j++ {
			f0 := float64(j) * scale
			f1 := float64(j+1) * scale
			i0 := int(math.Floor(f0))
			i1 := int(math.Ceil(f1))
			if i1 > srcN {
				i1 = srcN
			}
			if i1 <= i0 {
				i1 = i0 + 1
			}
			var taps []tap
			den := f1 - f0
			for i := i0; i < i1 && i < srcN; i++ {
				lo := math.Max(float64(i), f0)
				hi := math.Min(float64(i+1), f1)
				if hi > lo {
					taps = append(taps, tap{i: i, w: (hi - lo) / den})
				}
			}
			out[j] = taps
		}
		return out
	}
	// Upscale: linear interpolation between neighbouring source pixels.
	for j := 0; j < dstN; j++ {
		t := (float64(j)+0.5)*float64(srcN)/float64(dstN) - 0.5
		i0 := int(math.Floor(t))
		frac := t - float64(i0)
		if i0 < 0 {
			i0, frac = 0, 0
		}
		if i0 >= srcN-1 {
			out[j] = []tap{{i: srcN - 1, w: 1}}
			continue
		}
		out[j] = []tap{{i: i0, w: 1 - frac}, {i: i0 + 1, w: frac}}
	}
	return out
}

// scaleGray resamples src to ow×oh using separable box (downscale) / linear
// (upscale) filters.
func scaleGray(src *image.Gray, ow, oh int) *image.Gray {
	sw, sh := src.Rect.Dx(), src.Rect.Dy()
	// Horizontal pass: sw×sh -> ow×sh
	inter := make([]uint8, ow*sh)
	hx := weights(sw, ow)
	for y := 0; y < sh; y++ {
		row := src.Pix[src.Rect.Min.Y*src.Stride+src.Rect.Min.X+y*src.Stride : src.Rect.Min.Y*src.Stride+src.Rect.Min.X+y*src.Stride+sw]
		outRow := inter[y*ow : (y+1)*ow]
		for x := 0; x < ow; x++ {
			var sum float64
			for _, t := range hx[x] {
				sum += float64(row[t.i]) * t.w
			}
			v := int(sum + 0.5)
			if v < 0 {
				v = 0
			} else if v > 255 {
				v = 255
			}
			outRow[x] = uint8(v)
		}
	}
	// Vertical pass: ow×sh -> ow×oh
	dst := image.NewGray(image.Rect(0, 0, ow, oh))
	vy := weights(sh, oh)
	for y := 0; y < oh; y++ {
		outRow := dst.Pix[y*dst.Stride : y*dst.Stride+ow]
		for x := 0; x < ow; x++ {
			var sum float64
			for _, t := range vy[y] {
				sum += float64(inter[t.i*ow+x]) * t.w
			}
			v := int(sum + 0.5)
			if v < 0 {
				v = 0
			} else if v > 255 {
				v = 255
			}
			outRow[x] = uint8(v)
		}
	}
	return dst
}
