// Package catalogue builds and iterates the shuffled list of photos shown by
// the screensaver.
package catalogue

import (
	"io/fs"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// MaxFiles caps how many photos one scan keeps.
const MaxFiles = 5000

var imageExts = map[string]bool{
	".jpg":  true,
	".jpeg": true,
	".png":  true,
}

// IsImage reports whether path has a supported image extension.
func IsImage(path string) bool {
	return imageExts[strings.ToLower(filepath.Ext(path))]
}

// Scan walks folder recursively and returns the sorted list of supported image
// files. Directories and files whose name starts with a dot are ignored.
func Scan(folder string) ([]string, error) {
	if _, err := os.Stat(folder); err != nil {
		return nil, err
	}
	var files []string
	err := filepath.WalkDir(folder, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if d == nil {
				return err
			}
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		name := d.Name()
		if strings.HasPrefix(name, ".") {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if IsImage(p) {
			files = append(files, p)
			if len(files) >= MaxFiles {
				return filepath.SkipAll
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	return files, nil
}

// SameFiles reports whether a and b hold the same set of paths (ignoring order).
// Both inputs are treated as sets.
func SameFiles(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	x := append([]string(nil), a...)
	y := append([]string(nil), b...)
	sort.Strings(x)
	sort.Strings(y)
	for i := range x {
		if x[i] != y[i] {
			return false
		}
	}
	return true
}

// Catalogue is the current round's photo list and position.
type Catalogue struct {
	// All is the sorted set of files the catalogue was built from.
	All []string
	// Queue is the order for the current round. Queue[:Pos] has been shown.
	Queue []string
	// Pos is the index of the next photo to hand out.
	Pos int
	// LastShown is the last photo actually displayed (for the no-repeat rule).
	LastShown string
}

// New builds a catalogue from files, shuffling the order. When there is more
// than one photo, the shuffle avoids putting lastShown first.
func New(files []string, rng *rand.Rand, lastShown string) *Catalogue {
	all := append([]string(nil), files...)
	sort.Strings(all)
	queue := append([]string(nil), files...)
	shuffle(queue, rng)
	if len(queue) > 1 && queue[0] == lastShown {
		queue[0], queue[1] = queue[1], queue[0]
	}
	return &Catalogue{All: all, Queue: queue, Pos: 0, LastShown: lastShown}
}

func shuffle(s []string, rng *rand.Rand) {
	for i := len(s) - 1; i > 0; i-- {
		j := rng.Intn(i + 1)
		s[i], s[j] = s[j], s[i]
	}
}

// Remaining returns how many photos are left in the current round.
func (c *Catalogue) Remaining() int {
	if c.Pos >= len(c.Queue) {
		return 0
	}
	return len(c.Queue) - c.Pos
}

// Next hands out the next photo of the round. ok is false when the round is
// used up; the caller then rebuilds the catalogue from a fresh scan.
func (c *Catalogue) Next() (path string, ok bool) {
	if c.Pos >= len(c.Queue) {
		return "", false
	}
	p := c.Queue[c.Pos]
	c.Pos++
	return p, true
}

// MarkShown records the last photo that was actually displayed.
func (c *Catalogue) MarkShown(path string) {
	c.LastShown = path
}

// Reshuffle gives the photos not yet shown in the current round a new random
// order. Already-shown photos keep their positions. If the round is used up,
// a new round over all files is shuffled instead. Reshuffle never starts
// anything by itself.
func (c *Catalogue) Reshuffle(rng *rand.Rand) {
	if c.Remaining() == 0 {
		// Start a fresh round over every file.
		c.Queue = append([]string(nil), c.All...)
		shuffle(c.Queue, rng)
		if len(c.Queue) > 1 && c.Queue[0] == c.LastShown {
			c.Queue[0], c.Queue[1] = c.Queue[1], c.Queue[0]
		}
		c.Pos = 0
		return
	}
	rem := append([]string(nil), c.Queue[c.Pos:]...)
	shuffle(rem, rng)
	if len(rem) > 1 && rem[0] == c.LastShown {
		rem[0], rem[1] = rem[1], rem[0]
	}
	c.Queue = append(c.Queue[:c.Pos:c.Pos], rem...)
}
