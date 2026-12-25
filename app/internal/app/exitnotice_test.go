package app

import (
	"image"
	"strings"
	"testing"

	"kindle-photo-frame/internal/display"
	"kindle-photo-frame/internal/input"
)

func TestExitNoticeLayout(t *testing.T) {
	for _, sc := range screenSizes {
		n := buildExitNotice(sc.w, sc.h)
		screen := image.Rect(0, 0, sc.w, sc.h)
		if !n.Box.In(screen) {
			t.Fatalf("%s: box %v outside screen", sc.name, n.Box)
		}
		if n.Box.Dx() < sc.w/2 || n.Box.Dy() < scaledSize(uiScale(sc.w), 160) {
			t.Fatalf("%s: box %v not prominent", sc.name, n.Box)
		}
		centre := n.Box.Min.Y + n.Box.Dy()/2
		if d := centre - sc.h/2; d < -4 || d > 4 {
			t.Fatalf("%s: box %v not centred vertically (centre %d, screen %d)", sc.name, n.Box, centre, sc.h)
		}
		if !strings.Contains(n.Title, "Kindle UI") || n.TitleSize < 24 || n.SubSize < 16 {
			t.Fatalf("%s: unexpected notice text/sizes: %+v", sc.name, n)
		}
	}
}

func TestExitNoticeDrawsBlackBoxWithWhiteText(t *testing.T) {
	for _, sc := range screenSizes {
		n := buildExitNotice(sc.w, sc.h)
		c := display.NewCanvas(sc.w, sc.h)
		n.Draw(c)

		// Background outside the box is white.
		if c.Img.Pix[c.Img.PixOffset(2, 2)] != display.White {
			t.Fatalf("%s: background is not white", sc.name)
		}
		// The box interior is black (sample corners just inside the box and the
		// centre edges away from the centred text).
		for _, p := range []image.Point{
			{n.Box.Min.X + 8, n.Box.Min.Y + 8},
			{n.Box.Max.X - 9, n.Box.Min.Y + 8},
			{n.Box.Min.X + 8, n.Box.Max.Y - 9},
			{n.Box.Max.X - 9, n.Box.Max.Y - 9},
			{n.Box.Min.X + 8, n.Box.Min.Y + n.Box.Dy()/2},
		} {
			if c.Img.Pix[c.Img.PixOffset(p.X, p.Y)] != display.Black {
				t.Fatalf("%s: box pixel at %v is not black", sc.name, p)
			}
		}
		// White text is drawn inside the box.
		whiteInBox := 0
		for y := n.Box.Min.Y; y < n.Box.Max.Y; y++ {
			for x := n.Box.Min.X; x < n.Box.Max.X; x++ {
				if c.Img.Pix[c.Img.PixOffset(x, y)] == display.White {
					whiteInBox++
				}
			}
		}
		if whiteInBox < 200 {
			t.Fatalf("%s: only %d white text pixels inside the box", sc.name, whiteInBox)
		}
	}
}

func TestExitTapShowsNoticeBeforeExiting(t *testing.T) {
	e := newTestEnv(t)
	e.addPhotos(t, "a.png")
	e.app.layout = e.app.buildCurrentMenu()
	var exitTap = func() (int, int) {
		for _, b := range e.app.layout.Buttons() {
			if b.ID == wExit {
				c := b.Rect.Min.Add(b.Rect.Max).Div(2)
				return c.X, c.Y
			}
		}
		t.Fatal("exit button missing")
		return 0, 0
	}
	x, y := exitTap()
	start, exit := e.app.handleMenuTap(input.Tap{X: x, Y: y})
	if start || !exit {
		t.Fatalf("exit tap returned start=%v exit=%v", start, exit)
	}
	// The screen shows the notice: black box area in the middle.
	if e.screen.last == nil {
		t.Fatal("nothing drawn on exit")
	}
	n := buildExitNotice(e.screen.w, e.screen.h)
	pt := image.Pt(n.Box.Min.X+8, n.Box.Min.Y+8)
	if got := e.screen.last.Pix[e.screen.last.PixOffset(pt.X, pt.Y)]; got != display.Black {
		t.Fatalf("exit screen centre pixel = %d, want black box", got)
	}
	if got := e.screen.last.Pix[e.screen.last.PixOffset(2, 2)]; got != display.White {
		t.Fatalf("exit screen background = %d, want white", got)
	}
}
