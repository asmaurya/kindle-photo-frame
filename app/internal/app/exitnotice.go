package app

import (
	"image"

	"kindle-photo-frame/internal/display"
)

// exitNotice is the screen shown when the user leaves the app: a prominent
// black box with white text saying the Kindle UI is coming back, so the old
// menu does not just freeze while Amazon's UI restarts (which can take 10–30 s).
type exitNotice struct {
	Box       image.Rectangle
	Title     string
	Sub       string
	TitleSize int
	SubSize   int
}

const (
	exitTitle = "Returning to Kindle UI"
	exitSub   = "Please wait while the Kindle restarts its interface…"
)

// buildExitNotice places the notice for a w×h screen.
func buildExitNotice(w, h int) exitNotice {
	s := uiScale(w)
	sz := func(v int) int { return scaledSize(s, v) }
	margin := sz(28)
	boxH := sz(200)
	box := image.Rect(margin, h/2-boxH/2, w-margin, h/2+boxH/2)
	return exitNotice{
		Box:       box,
		Title:     exitTitle,
		Sub:       exitSub,
		TitleSize: sz(34),
		SubSize:   sz(22),
	}
}

// Draw paints the notice: white background, black box, white centred text.
func (n exitNotice) Draw(c *display.Canvas) {
	c.Fill(display.White)
	c.FillRect(n.Box, display.Black)
	titleH := c.TextHeight(n.TitleSize)
	subH := c.TextHeight(n.SubSize)
	gap := n.Box.Dy() / 10
	total := titleH + gap + subH
	y := n.Box.Min.Y + (n.Box.Dy()-total)/2
	c.TextCentered(image.Rect(n.Box.Min.X+16, y, n.Box.Max.X-16, y+titleH), n.Title, n.TitleSize, display.White)
	y += titleH + gap
	c.TextCentered(image.Rect(n.Box.Min.X+16, y, n.Box.Max.X-16, y+subH), n.Sub, n.SubSize, display.White)
}
