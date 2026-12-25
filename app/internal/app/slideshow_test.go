package app

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEnsureCatalogueKeepsOrderWhenUnchangedRebuildsWhenChanged(t *testing.T) {
	e := newTestEnv(t)
	e.addPhotos(t, "a.png", "b.png", "c.png")

	cat1, err := e.app.ensureCatalogue(e.folder)
	if err != nil {
		t.Fatal(err)
	}
	if len(cat1.Queue) != 3 {
		t.Fatalf("catalogue size = %d", len(cat1.Queue))
	}
	order1 := append([]string(nil), cat1.Queue...)

	// Same folder, photos remain: the very same catalogue and order are kept.
	cat2, err := e.app.ensureCatalogue(e.folder)
	if err != nil {
		t.Fatal(err)
	}
	if cat2 != cat1 {
		t.Fatal("catalogue rebuilt although the folder is unchanged")
	}
	for i := range order1 {
		if cat2.Queue[i] != order1[i] {
			t.Fatalf("order changed: %v -> %v", order1, cat2.Queue)
		}
	}

	// A reshuffle stays in place across the next ensureCatalogue.
	cat2.Reshuffle(e.app.rng)
	order2 := append([]string(nil), cat2.Queue...)
	cat3, err := e.app.ensureCatalogue(e.folder)
	if err != nil {
		t.Fatal(err)
	}
	if cat3 != cat1 {
		t.Fatal("catalogue rebuilt after reshuffle")
	}
	for i := range order2 {
		if cat3.Queue[i] != order2[i] {
			t.Fatalf("reshuffled order lost: %v -> %v", order2, cat3.Queue)
		}
	}

	// Adding a photo rebuilds the catalogue with the new file included.
	e.addPhotos(t, "d.png")
	cat4, err := e.app.ensureCatalogue(e.folder)
	if err != nil {
		t.Fatal(err)
	}
	if cat4 == cat3 || len(cat4.Queue) != 4 {
		t.Fatalf("catalogue not rebuilt after adding a photo: %+v", cat4)
	}

	// A used-up round rebuilds a fresh one (even with the same folder).
	for {
		if _, ok := cat4.Next(); !ok {
			break
		}
	}
	last := cat4.Queue[3]
	cat4.MarkShown(last)
	cat5, err := e.app.ensureCatalogue(e.folder)
	if err != nil {
		t.Fatal(err)
	}
	if cat5 == cat4 {
		t.Fatal("exhausted catalogue not rebuilt")
	}
	if cat5.Remaining() != 4 {
		t.Fatalf("new round remaining = %d", cat5.Remaining())
	}
	if cat5.Queue[0] == last && len(cat5.Queue) > 1 {
		t.Fatalf("new round starts with the last shown photo %q", last)
	}
}

func TestEnsureCatalogueErrorsOnEmptyOrMissingFolder(t *testing.T) {
	e := newTestEnv(t)
	if _, err := e.app.ensureCatalogue(e.folder); err == nil {
		t.Fatal("empty folder accepted")
	}
	if _, err := e.app.ensureCatalogue(filepath.Join(e.folder, "missing")); err == nil {
		t.Fatal("missing folder accepted")
	}
}

func TestNextPhotoSkipsBrokenFiles(t *testing.T) {
	e := newTestEnv(t)
	e.addPhotos(t, "good1.png", "good2.png")
	if err := os.WriteFile(filepath.Join(e.folder, "bad.png"), []byte("not an image"), 0o644); err != nil {
		t.Fatal(err)
	}
	cat, err := e.app.ensureCatalogue(e.folder)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]int{}
	for i := 0; i < 6; i++ {
		img, name, ok := e.app.nextPhoto(cat, e.folder)
		if !ok {
			t.Fatalf("nextPhoto failed at %d", i)
		}
		if img == nil || img.Rect.Dx() != 1 {
			t.Fatalf("bad image returned for %s", name)
		}
		if filepath.Base(name) == "bad.png" {
			t.Fatal("broken photo was returned")
		}
		seen[filepath.Base(name)]++
		// Follow the rebuild the app keeps in a.cat.
		cat = e.app.currentCatalogue()
	}
	if seen["good1.png"] == 0 || seen["good2.png"] == 0 {
		t.Fatalf("good photos not shown: %v", seen)
	}
}

func TestNextPhotoMissingFileSkipped(t *testing.T) {
	e := newTestEnv(t)
	e.addPhotos(t, "a.png", "b.png")
	cat, err := e.app.ensureCatalogue(e.folder)
	if err != nil {
		t.Fatal(err)
	}
	// Delete one of the two after the catalogue was built.
	if err := os.Remove(filepath.Join(e.folder, "a.png")); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 4; i++ {
		_, name, ok := e.app.nextPhoto(cat, e.folder)
		if !ok {
			t.Fatalf("nextPhoto failed at %d", i)
		}
		if filepath.Base(name) == "a.png" {
			t.Fatal("deleted photo returned")
		}
		cat = e.app.currentCatalogue()
	}
}

func TestNextPhotoAllBrokenGivesUp(t *testing.T) {
	e := newTestEnv(t)
	if err := os.WriteFile(filepath.Join(e.folder, "bad.png"), []byte("junk"), 0o644); err != nil {
		t.Fatal(err)
	}
	cat, err := e.app.ensureCatalogue(e.folder)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, ok := e.app.nextPhoto(cat, e.folder); ok {
		t.Fatal("nextPhoto returned a photo from a folder of broken files")
	}
	if got := e.app.Status().Message; got != "No photo could be displayed." {
		t.Fatalf("message = %q", got)
	}
}

func TestShowPhotoDrawsToScreen(t *testing.T) {
	e := newTestEnv(t)
	e.addPhotos(t, "a.png")
	cat, err := e.app.ensureCatalogue(e.folder)
	if err != nil {
		t.Fatal(err)
	}
	img, name, ok := e.app.nextPhoto(cat, e.folder)
	if !ok {
		t.Fatal("no photo")
	}
	if err := e.app.showPhoto(img, name); err != nil {
		t.Fatal(err)
	}
	if e.screen.shown != 1 || e.screen.last == nil {
		t.Fatalf("screen shown = %d", e.screen.shown)
	}
	if w, h := e.screen.last.Rect.Dx(), e.screen.last.Rect.Dy(); w != 1072 || h != 1448 {
		t.Fatalf("shown canvas = %dx%d, want screen size", w, h)
	}
	if got := e.app.Status().LastPhoto; got != "a.png" {
		t.Fatalf("last photo = %q", got)
	}
}
