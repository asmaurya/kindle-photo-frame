package display

import (
	"image"
	"testing"
)

func TestCanvasStartsWhite(t *testing.T) {
	c := NewCanvas(100, 50)
	if c.W() != 100 || c.H() != 50 {
		t.Fatalf("size = %dx%d", c.W(), c.H())
	}
	for _, v := range c.Img.Pix {
		if v != White {
			t.Fatalf("pixel %d not white", v)
		}
	}
}

func TestFillAndFrameRect(t *testing.T) {
	c := NewCanvas(60, 60)
	c.FillRect(image.Rect(10, 10, 50, 50), Black)
	if c.Img.Pix[c.Img.PixOffset(20, 20)] != Black {
		t.Fatal("fill missing")
	}
	if c.Img.Pix[c.Img.PixOffset(5, 5)] != White {
		t.Fatal("fill leaked")
	}
	// Clipped rects must not panic.
	c.FillRect(image.Rect(-100, -100, 20, 20), 0x80)
	c.FillRect(image.Rect(50, 50, 500, 500), 0x80)

	c2 := NewCanvas(60, 60)
	c2.FrameRect(image.Rect(10, 10, 50, 50), Black, 3)
	if c2.Img.Pix[c2.Img.PixOffset(10, 10)] != Black || c2.Img.Pix[c2.Img.PixOffset(30, 12)] != Black {
		t.Fatal("frame top missing")
	}
	if c2.Img.Pix[c2.Img.PixOffset(30, 30)] != White {
		t.Fatal("frame filled the middle")
	}
	if c2.Img.Pix[c2.Img.PixOffset(30, 13)] != White {
		t.Fatal("frame thicker than asked")
	}
	if c2.Img.Pix[c2.Img.PixOffset(47, 30)] != Black || c2.Img.Pix[c2.Img.PixOffset(30, 49)] != Black {
		t.Fatal("frame right/bottom missing")
	}
}

func TestTextDrawsAndMeasures(t *testing.T) {
	c := NewCanvas(400, 100)
	w := c.Text(10, 10, "Kindle Photo Frame", 32, Black)
	if w < 100 || w > 380 {
		t.Fatalf("width = %d", w)
	}
	if w2 := c.TextWidth("Kindle Photo Frame", 32); w2 != w {
		t.Fatalf("TextWidth = %d, Text returned %d", w2, w)
	}
	// Some pixels must have been darkened inside the text area.
	dark := 0
	for y := 10; y < 10+c.TextHeight(32)+4; y++ {
		for x := 10; x < 10+w; x++ {
			if c.Img.Pix[c.Img.PixOffset(x, y)] < 128 {
				dark++
			}
		}
	}
	if dark < 50 {
		t.Fatalf("only %d dark pixels drawn", dark)
	}
	if c.TextHeight(32) < 20 || c.TextHeight(32) > 60 {
		t.Fatalf("text height = %d", c.TextHeight(32))
	}
	// Bigger text is wider.
	if c.TextWidth("Kindle", 48) <= c.TextWidth("Kindle", 24) {
		t.Fatal("larger font not wider")
	}
}

func TestWifiIconDrawsInsideRect(t *testing.T) {
	for _, level := range []int{0, 1, 2} {
		c := NewCanvas(120, 120)
		r := image.Rect(40, 30, 80, 70)
		c.WifiIcon(r, level)
		dark := 0
		for y := 0; y < 120; y++ {
			for x := 0; x < 120; x++ {
				if c.Img.Pix[c.Img.PixOffset(x, y)] != White {
					if !image.Pt(x, y).In(r) {
						t.Fatalf("level %d: pixel outside icon rect at %d,%d", level, x, y)
					}
					dark++
				}
			}
		}
		if dark < 20 {
			t.Fatalf("level %d: only %d pixels drawn", level, dark)
		}
	}
	// Connected draws more black ink than reconnecting (which has one arc).
	ink := func(level int) int {
		c := NewCanvas(120, 120)
		c.WifiIcon(image.Rect(40, 30, 80, 70), level)
		n := 0
		for _, v := range c.Img.Pix {
			if v == Black {
				n++
			}
		}
		return n
	}
	if !(ink(2) > ink(1) && ink(1) > 0 && ink(0) > 0) {
		t.Fatalf("ink counts: connected=%d reconnecting=%d off=%d", ink(2), ink(1), ink(0))
	}
}

func TestTextCenteredStaysInsideRect(t *testing.T) {
	c := NewCanvas(300, 80)
	r := image.Rect(20, 10, 280, 70)
	c.TextCentered(r, "Reshuffle photos", 28, Black)
	// Dark pixels only inside the rect.
	for y := 0; y < 80; y++ {
		for x := 0; x < 300; x++ {
			if c.Img.Pix[c.Img.PixOffset(x, y)] < 128 {
				if !image.Pt(x, y).In(r) {
					t.Fatalf("text pixel outside rect at %d,%d", x, y)
				}
			}
		}
	}
}
