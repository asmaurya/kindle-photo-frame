package app

import (
	"fmt"
	"image"
	"os"
	"path"
	"path/filepath"
	"sort"

	"kindle-photo-frame/internal/display"
	"kindle-photo-frame/internal/input"
	"kindle-photo-frame/internal/settings"
)

type folderHitKind int

const (
	fkNone folderHitKind = iota
	fkDir
	fkUp
	fkPrev
	fkNext
	fkUse
	fkCancel
)

type folderHit struct {
	Rect  image.Rectangle
	Kind  folderHitKind
	Path  string
	Label string
	Size  int
	Fill  bool // black button with white text
}

// subdirs lists the visible subdirectories of dir, sorted by name.
func subdirs(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		name := e.Name()
		if len(name) > 0 && name[0] == '.' {
			continue
		}
		if e.IsDir() {
			out = append(out, filepath.Join(dir, name))
		}
	}
	sort.Strings(out)
	return out
}

// buildFolderHits lays out the folder chooser screen for a w×h screen and
// returns the hit boxes and how many folders fit on one page.
func buildFolderHits(w, h int, cur string, dirs []string, page int, msg string) ([]folderHit, int) {
	s := uiScale(w)
	sz := func(v int) int { return scaledSize(s, v) }
	margin := sz(28)
	left := margin
	right := w - margin
	contentW := right - left
	var hits []folderHit
	add := func(kind folderHitKind, r image.Rectangle, label string, size int, fill bool, p string) {
		hits = append(hits, folderHit{Rect: r, Kind: kind, Path: p, Label: label, Size: size, Fill: fill})
	}

	rowH := sz(50)
	rowStride := sz(58)
	btnH := sz(50)
	useH := sz(60)

	// Header text (title, path, message) is laid out first so the number of
	// folder rows per page can be worked out from the space that is left.
	y := sz(16)
	y += sz(52) // title line
	pathLines := wrapForWidth(cur, contentW, sz(23))
	y += len(pathLines) * sz(30)
	msgLines := wrapForWidth(msg, contentW, sz(20))
	y += len(msgLines) * sz(26)
	y += sz(6)
	listTop := y

	// Space reserved under the list: pager row, Up, Use, Cancel.
	bottom := (btnH + sz(8)) + (btnH + sz(8)) + (useH + sz(10)) + btnH + sz(8)
	avail := h - listTop - bottom - sz(8)
	pageSize := avail / rowStride
	if pageSize < 1 {
		pageSize = 1
	}
	if pageSize > 12 {
		pageSize = 12
	}
	totalPages := (len(dirs) + pageSize - 1) / pageSize
	if totalPages < 1 {
		totalPages = 1
	}

	y = sz(16)
	title := "Choose photo folder"
	if totalPages > 1 {
		title = fmt.Sprintf("Choose photo folder (%d/%d)", page+1, totalPages)
	}
	add(fkNone, image.Rect(left, y, right, y+sz(44)), title, sz(32), false, "")
	y += sz(52)
	for _, ln := range pathLines {
		add(fkNone, image.Rect(left, y, right, y+sz(28)), ln, sz(23), false, "")
		y += sz(30)
	}
	for _, ln := range msgLines {
		add(fkNone, image.Rect(left, y, right, y+sz(24)), ln, sz(20), false, "")
		y += sz(26)
	}
	y += sz(6)

	start := page * pageSize
	for i := 0; i < pageSize; i++ {
		idx := start + i
		if idx >= len(dirs) {
			break
		}
		d := dirs[idx]
		add(fkDir, image.Rect(left, y, right, y+rowH), filepath.Base(d)+"/", sz(23), false, d)
		y += rowStride
	}
	if len(dirs) == 0 {
		add(fkNone, image.Rect(left, y, right, y+sz(26)), "(no folders inside)", sz(20), false, "")
	}
	y = listTop + pageSize*rowStride + sz(6)

	if len(dirs) > pageSize {
		gap := sz(12)
		half := (contentW - gap) / 2
		add(fkPrev, image.Rect(left, y, left+half, y+btnH), "< Previous", sz(23), false, "")
		add(fkNext, image.Rect(left+half+gap, y, right, y+btnH), "Next >", sz(23), false, "")
	}
	y += btnH + sz(8)
	add(fkUp, image.Rect(left, y, right, y+btnH), "Up one level", sz(23), false, "")
	y += btnH + sz(8)
	add(fkUse, image.Rect(left, y, right, y+useH), "Use this folder", sz(26), true, cur)
	y += useH + sz(10)
	add(fkCancel, image.Rect(left, y, right, y+btnH), "Cancel", sz(23), false, "")
	return hits, pageSize
}

func drawFolderHits(c *display.Canvas, hits []folderHit) {
	for _, it := range hits {
		switch {
		case it.Kind == fkNone:
			c.Text(it.Rect.Min.X, it.Rect.Min.Y, fitText(c, it.Label, it.Size, it.Rect.Dx()), it.Size, display.Black)
		case it.Fill:
			c.FillRect(it.Rect, display.Black)
			c.TextCentered(it.Rect, fitText(c, it.Label, it.Size, it.Rect.Dx()-16), it.Size, display.White)
		default:
			c.FillRect(it.Rect, display.White)
			c.FrameRect(it.Rect, display.Black, 3)
			c.TextCentered(it.Rect, fitText(c, it.Label, it.Size, it.Rect.Dx()-12), it.Size, display.Black)
		}
	}
}

func hitFolder(hits []folderHit, tap input.Tap) folderHit {
	p := image.Pt(tap.X, tap.Y)
	for _, it := range hits {
		if it.Kind != fkNone && p.In(it.Rect) {
			return it
		}
	}
	return folderHit{Kind: fkNone}
}

// chooseFolder shows the folder list and lets the user pick a directory inside
// /mnt/us. It returns when a folder is chosen, cancelled, or the app exits.
func (a *App) chooseFolder() {
	cur := a.snapshot().Folder
	if st, err := os.Stat(cur); err != nil || !st.IsDir() || !settings.ValidFolder(cur) {
		cur = settings.RootDir
	}
	page := 0
	msg := ""
	for {
		dirs := subdirs(cur)
		w, h := a.screen.Size()
		hits, pageSize := buildFolderHits(w, h, cur, dirs, page, msg)
		totalPages := (len(dirs) + pageSize - 1) / pageSize
		if totalPages < 1 {
			totalPages = 1
		}
		if page < 0 {
			page = 0
		}
		if page >= totalPages {
			page = totalPages - 1
			hits, pageSize = buildFolderHits(w, h, cur, dirs, page, msg)
		}
		c := display.NewCanvas(w, h)
		drawFolderHits(c, hits)
		if err := a.screen.Show(c.Img, false); err != nil {
			a.logf("folder chooser draw failed: %v", err)
			return
		}
		select {
		case <-a.quitCh:
			return
		case <-a.redrawCh:
		case tap := <-a.touchTaps():
			hit := hitFolder(hits, tap)
			switch hit.Kind {
			case fkDir:
				cur = hit.Path
				page = 0
				msg = ""
			case fkUp:
				parent := path.Dir(cur)
				if !settings.ValidFolder(parent) {
					parent = settings.RootDir
				}
				cur = parent
				page = 0
				msg = ""
			case fkPrev:
				if page > 0 {
					page--
				}
			case fkNext:
				if page < totalPages-1 {
					page++
				}
			case fkUse:
				if !settings.ValidFolder(cur) {
					msg = "The folder must be inside /mnt/us."
					continue
				}
				st := a.snapshot()
				st.Folder = cur
				if err := a.saveSettings(st); err != nil {
					msg = "Could not save: " + err.Error()
					continue
				}
				a.refreshFolderCount()
				a.logf("photo folder set to %s", cur)
				a.setMessage("Photo folder: " + cur)
				return
			case fkCancel:
				return
			}
		}
	}
}
