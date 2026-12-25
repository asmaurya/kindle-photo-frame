// Package display holds the grayscale drawing canvas and the Kindle e-ink
// framebuffer access.
package display

import (
	"image"
	"image/color"
	"math"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// Colors used on the e-ink canvas (8-bit grayscale).
const (
	White uint8 = 0xFF
	Black uint8 = 0x00
)

// Canvas is a grayscale drawing surface the size of the screen.
type Canvas struct {
	Img *image.Gray
}

// NewCanvas creates a white canvas of w×h pixels.
func NewCanvas(w, h int) *Canvas {
	img := image.NewGray(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = White
	}
	return &Canvas{Img: img}
}

// W returns the canvas width.
func (c *Canvas) W() int { return c.Img.Rect.Dx() }

// H returns the canvas height.
func (c *Canvas) H() int { return c.Img.Rect.Dy() }

// Bounds returns the canvas rectangle.
func (c *Canvas) Bounds() image.Rectangle { return c.Img.Rect }

var (
	fontOnce sync.Once
	fontData *opentype.Font
	fontErr  error

	faceMu sync.Mutex
	faces  = map[int]font.Face{}
)

func loadFont() (*opentype.Font, error) {
	fontOnce.Do(func() { fontData, fontErr = opentype.Parse(goregular.TTF) })
	return fontData, fontErr
}

func face(size int) (font.Face, error) {
	if size < 6 {
		size = 6
	}
	faceMu.Lock()
	defer faceMu.Unlock()
	if f, ok := faces[size]; ok {
		return f, nil
	}
	ft, err := loadFont()
	if err != nil {
		return nil, err
	}
	f, err := opentype.NewFace(ft, &opentype.FaceOptions{
		Size:    float64(size),
		DPI:     72,
		Hinting: font.HintingFull,
	})
	if err != nil {
		return nil, err
	}
	faces[size] = f
	return f, nil
}

// Fill paints the whole canvas one gray level.
func (c *Canvas) Fill(v uint8) {
	for i := range c.Img.Pix {
		c.Img.Pix[i] = v
	}
}

// FillRect paints a rectangle, clipped to the canvas.
func (c *Canvas) FillRect(r image.Rectangle, v uint8) {
	r = r.Intersect(c.Img.Rect)
	if r.Empty() {
		return
	}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		row := c.Img.Pix[c.Img.PixOffset(r.Min.X, y):]
		for x := 0; x < r.Dx(); x++ {
			row[x] = v
		}
	}
}

// FrameRect draws a rectangular outline of the given thickness inside r.
func (c *Canvas) FrameRect(r image.Rectangle, v uint8, thickness int) {
	if thickness < 1 {
		thickness = 1
	}
	c.FillRect(image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+thickness), v)
	c.FillRect(image.Rect(r.Min.X, r.Max.Y-thickness, r.Max.X, r.Max.Y), v)
	c.FillRect(image.Rect(r.Min.X, r.Min.Y, r.Min.X+thickness, r.Max.Y), v)
	c.FillRect(image.Rect(r.Max.X-thickness, r.Min.Y, r.Max.X, r.Max.Y), v)
}

// TextHeight returns the line height for the font size.
func (c *Canvas) TextHeight(size int) int {
	f, err := face(size)
	if err != nil {
		return size
	}
	m := f.Metrics()
	return (m.Ascent + m.Descent).Ceil()
}

// TextWidth measures a string at the font size.
func (c *Canvas) TextWidth(s string, size int) int {
	f, err := face(size)
	if err != nil {
		return len(s) * size / 2
	}
	return font.MeasureString(f, s).Ceil()
}

// Text draws s with its top-left corner at (x, y) and returns its width.
func (c *Canvas) Text(x, y int, s string, size int, v uint8) int {
	f, err := face(size)
	if err != nil {
		return 0
	}
	m := f.Metrics()
	ascent := m.Ascent.Ceil()
	d := font.Drawer{
		Dst:  c.Img,
		Src:  image.NewUniform(color.Gray{Y: v}),
		Face: f,
		Dot:  fixed.P(x, y+ascent),
	}
	d.DrawString(s)
	return d.MeasureString(s).Ceil()
}

// TextCentered draws s centred inside r (both horizontally and vertically).
func (c *Canvas) TextCentered(r image.Rectangle, s string, size int, v uint8) {
	w := c.TextWidth(s, size)
	h := c.TextHeight(size)
	x := r.Min.X + (r.Dx()-w)/2
	y := r.Min.Y + (r.Dy()-h)/2
	if x < r.Min.X {
		x = r.Min.X
	}
	if y < r.Min.Y {
		y = r.Min.Y
	}
	c.Text(x, y, s, size, v)
}

// WifiIcon draws a Wi-Fi signal icon (a dot with three arcs above it) inside
// r. level 2 (connected) draws the whole icon in black; level 1 (reconnecting)
// draws the dot and the first arc; level 0 (off) draws the full icon in light
// gray with a black slash through it.
func (c *Canvas) WifiIcon(r image.Rectangle, level int) {
	size := r.Dy()
	if r.Dx() < size {
		size = r.Dx()
	}
	if size < 10 {
		return
	}
	cx := r.Min.X + r.Dx()/2
	pix := uint8(0x00)
	arcs := 3
	switch level {
	case 0:
		pix = 0x70
	case 1:
		arcs = 1
	}

	dotR := size / 10
	if dotR < 2 {
		dotR = 2
	}
	cy := r.Max.Y - dotR - size/16
	c.fillCircle(cx, cy, dotR, pix)

	// The fan spans -135°..-45°, so its half-width is radius*0.707 plus half
	// the stroke; 0.62*size keeps the widest arc and its stroke inside the box.
	maxR := float64(size) * 0.62
	thick := float64(size) * 0.12
	if thick < 2 {
		thick = 2
	}
	for k := 1; k <= arcs; k++ {
		radius := maxR * float64(k) / 3.0
		c.wifiArc(cx, cy, radius, thick, pix)
	}
	if level == 0 {
		m := size / 10
		c.line(r.Min.X+m, r.Max.Y-m, r.Max.X-m, r.Min.Y+m, 2, Black)
	}
}

func (c *Canvas) fillCircle(cx, cy, rad int, v uint8) {
	for y := -rad; y <= rad; y++ {
		for x := -rad; x <= rad; x++ {
			if x*x+y*y <= rad*rad {
				c.setGray(cx+x, cy+y, v)
			}
		}
	}
}

// wifiArc draws the upper fan (-135° to -45°) of a circle.
func (c *Canvas) wifiArc(cx, cy int, radius, thick float64, v uint8) {
	const start, end = -3.0 * math.Pi / 4.0, -math.Pi / 4.0
	steps := int(radius*(end-start))*2 + 8
	for i := 0; i <= steps; i++ {
		ang := start + (end-start)*float64(i)/float64(steps)
		for dr := -thick / 2; dr <= thick/2; dr += 0.5 {
			x := float64(cx) + (radius+dr)*math.Cos(ang)
			y := float64(cy) + (radius+dr)*math.Sin(ang)
			c.setGray(int(math.Round(x)), int(math.Round(y)), v)
		}
	}
}

func (c *Canvas) setGray(x, y int, v uint8) {
	if image.Pt(x, y).In(c.Img.Rect) {
		c.Img.Pix[c.Img.PixOffset(x, y)] = v
	}
}

// line draws a straight line of the given thickness.
func (c *Canvas) line(x0, y0, x1, y1, thickness int, v uint8) {
	if thickness < 1 {
		thickness = 1
	}
	dx, dy := x1-x0, y1-y0
	n := dx
	if -dx > n {
		n = -dx
	}
	if dy > n {
		n = dy
	}
	if -dy > n {
		n = -dy
	}
	if n == 0 {
		c.FillRect(image.Rect(x0-thickness/2, y0-thickness/2, x0-thickness/2+thickness, y0-thickness/2+thickness), v)
		return
	}
	for i := 0; i <= n; i++ {
		px := x0 + dx*i/n
		py := y0 + dy*i/n
		c.FillRect(image.Rect(px-thickness/2, py-thickness/2, px-thickness/2+thickness, py-thickness/2+thickness), v)
	}
}
