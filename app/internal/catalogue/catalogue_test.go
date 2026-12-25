package catalogue

import (
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"testing"
)

func writeFiles(t *testing.T, root string, names ...string) {
	t.Helper()
	for _, n := range names {
		p := filepath.Join(root, n)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestScanRecursiveExtensionsAndDotFiles(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root,
		"b.JPG", "a.jpeg", "sub/c.Png", "sub/deep/d.jpg",
		"notes.txt", "image.gif", "image.webp", "image.bmp",
		".hidden.jpg", ".hiddendir/e.jpg", "sub/.dot.png",
	)
	files, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	var rel []string
	for _, f := range files {
		r, _ := filepath.Rel(root, f)
		rel = append(rel, r)
	}
	want := []string{"a.jpeg", "b.JPG", "sub/c.Png", "sub/deep/d.jpg"}
	sort.Strings(want)
	gotSorted := append([]string(nil), rel...)
	sort.Strings(gotSorted)
	if len(gotSorted) != len(want) {
		t.Fatalf("got %v, want %v", gotSorted, want)
	}
	for i := range want {
		if gotSorted[i] != want[i] {
			t.Fatalf("got %v, want %v", gotSorted, want)
		}
	}
}

func TestScanMissingFolderErrors(t *testing.T) {
	if _, err := Scan(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("expected error for missing folder")
	}
}

func TestScanEmptyFolder(t *testing.T) {
	files, err := Scan(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 0 {
		t.Fatalf("expected no files, got %v", files)
	}
}

func TestNewIsPermutationAndShuffles(t *testing.T) {
	files := []string{"/a.jpg", "/b.jpg", "/c.jpg", "/d.jpg", "/e.png"}
	rng := rand.New(rand.NewSource(1))
	changed := false
	for i := 0; i < 20; i++ {
		c := New(files, rng, "")
		if len(c.Queue) != len(files) || c.Pos != 0 {
			t.Fatalf("bad catalogue: %+v", c)
		}
		seen := map[string]int{}
		for _, f := range c.Queue {
			seen[f]++
		}
		for _, f := range files {
			if seen[f] != 1 {
				t.Fatalf("file %s appears %d times in %v", f, seen[f], c.Queue)
			}
		}
		if c.Queue[0] != files[0] {
			changed = true
		}
	}
	if !changed {
		t.Fatal("shuffle never changed the first element")
	}
}

func TestNewAvoidsRepeatAcrossWrap(t *testing.T) {
	files := []string{"/a.jpg", "/b.jpg", "/c.jpg"}
	rng := rand.New(rand.NewSource(7))
	for i := 0; i < 50; i++ {
		c := New(files, rng, "/c.jpg")
		if c.Queue[0] == "/c.jpg" {
			t.Fatalf("first photo repeats last shown: %v", c.Queue)
		}
	}
	// Single photo: no swap possible, still fine.
	c := New([]string{"/a.jpg"}, rng, "/a.jpg")
	if len(c.Queue) != 1 || c.Queue[0] != "/a.jpg" {
		t.Fatalf("single file catalogue wrong: %+v", c)
	}
}

func TestIterationAndRemaining(t *testing.T) {
	files := []string{"/a.jpg", "/b.jpg", "/c.jpg"}
	c := New(files, rand.New(rand.NewSource(3)), "")
	if c.Remaining() != 3 {
		t.Fatalf("remaining = %d", c.Remaining())
	}
	var got []string
	for {
		p, ok := c.Next()
		if !ok {
			break
		}
		got = append(got, p)
		c.MarkShown(p)
	}
	if len(got) != 3 || c.Remaining() != 0 {
		t.Fatalf("got %v remaining %d", got, c.Remaining())
	}
	if c.LastShown != got[2] {
		t.Fatalf("LastShown = %q, want %q", c.LastShown, got[2])
	}
	if _, ok := c.Next(); ok {
		t.Fatal("Next after exhaustion should be false")
	}
}

func TestReshuffleOnlyTouchesRemainder(t *testing.T) {
	files := []string{"/a.jpg", "/b.jpg", "/c.jpg", "/d.jpg", "/e.jpg", "/f.jpg"}
	rng := rand.New(rand.NewSource(11))
	c := New(files, rng, "")
	p1, _ := c.Next()
	c.MarkShown(p1)
	p2, _ := c.Next()
	c.MarkShown(p2)
	before := append([]string(nil), c.Queue...)
	remBefore := map[string]bool{}
	for _, p := range before[2:] {
		remBefore[p] = true
	}
	c.Reshuffle(rng)
	if c.Pos != 2 {
		t.Fatalf("Pos changed to %d", c.Pos)
	}
	for i := 0; i < 2; i++ {
		if c.Queue[i] != before[i] {
			t.Fatalf("shown photo %d moved: %v -> %v", i, before, c.Queue)
		}
	}
	if len(c.Queue) != len(before) {
		t.Fatalf("length changed: %d -> %d", len(before), len(c.Queue))
	}
	if c.Queue[2] == c.LastShown {
		t.Fatalf("reshuffle put LastShown %q first", c.LastShown)
	}
	remAfter := map[string]bool{}
	for _, p := range c.Queue[2:] {
		remAfter[p] = true
		if !remBefore[p] {
			t.Fatalf("unexpected photo %q in remainder", p)
		}
	}
	if len(remAfter) != len(remBefore) {
		t.Fatalf("remainder set changed: %v -> %v", remBefore, remAfter)
	}
}

func TestReshuffleChangesOrder(t *testing.T) {
	files := []string{"/a.jpg", "/b.jpg", "/c.jpg", "/d.jpg", "/e.jpg", "/f.jpg", "/g.jpg"}
	rng := rand.New(rand.NewSource(5))
	c := New(files, rng, "")
	p, _ := c.Next()
	c.MarkShown(p)
	before := append([]string(nil), c.Queue[1:]...)
	changed := false
	for i := 0; i < 20; i++ {
		c.Reshuffle(rng)
		for k := range before {
			if c.Queue[1+k] != before[k] {
				changed = true
			}
		}
	}
	if !changed {
		t.Fatal("reshuffle never changed the order of remaining photos")
	}
}

func TestReshuffleWithExhaustedRoundStartsNewRound(t *testing.T) {
	files := []string{"/a.jpg", "/b.jpg"}
	rng := rand.New(rand.NewSource(9))
	c := New(files, rng, "")
	p, _ := c.Next()
	c.MarkShown(p)
	p, _ = c.Next()
	c.MarkShown(p)
	if c.Remaining() != 0 {
		t.Fatal("expected exhausted round")
	}
	c.Reshuffle(rng)
	if c.Remaining() != 2 || c.Pos != 0 {
		t.Fatalf("new round not started: %+v", c)
	}
	if c.Queue[0] == c.LastShown {
		t.Fatalf("new round starts with LastShown %q", c.LastShown)
	}
}

func TestReshuffleWithOneOrZeroRemaining(t *testing.T) {
	rng := rand.New(rand.NewSource(2))
	c := New([]string{"/a.jpg", "/b.jpg"}, rng, "")
	first, _ := c.Next()
	c.MarkShown(first)
	last := c.Queue[1]
	c.Reshuffle(rng) // one remaining
	if c.Remaining() != 1 {
		t.Fatalf("remaining = %d", c.Remaining())
	}
	p, ok := c.Next()
	if !ok || p != last {
		t.Fatalf("Next = %q,%v, want %q", p, ok, last)
	}
	// Exhausted with a single-file catalogue.
	c = New([]string{"/only.jpg"}, rng, "")
	c.Next()
	c.Reshuffle(rng)
	if p, ok := c.Next(); !ok || p != "/only.jpg" {
		t.Fatalf("exhausted single reshuffle: %q,%v", p, ok)
	}
}

func TestSameFiles(t *testing.T) {
	if !SameFiles([]string{"/a", "/b"}, []string{"/b", "/a"}) {
		t.Fatal("same set reported different")
	}
	if SameFiles([]string{"/a", "/b"}, []string{"/a"}) {
		t.Fatal("different sizes reported same")
	}
	if SameFiles([]string{"/a", "/b"}, []string{"/a", "/c"}) {
		t.Fatal("different members reported same")
	}
	if !SameFiles(nil, nil) || !SameFiles([]string{}, nil) {
		t.Fatal("empty sets should be same")
	}
}
