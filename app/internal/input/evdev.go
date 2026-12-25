// Package input reads the Kindle's power button and touchscreen from evdev.
package input

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	evKey = 1
	evAbs = 3

	keyPower = 116 // KEY_POWER
	btnTouch = 330 // BTN_TOUCH

	absMTPositionX  = 0x35
	absMTPositionY  = 0x36
	absMTTrackingID = 0x39

	eventSize = 16 // struct input_event on 32-bit ARM
)

type inputDevice struct {
	Path string
	Name string
}

// listInputDevices lists /dev/input/eventN devices with their kernel names.
func listInputDevices() []inputDevice {
	sys, _ := filepath.Glob("/sys/class/input/event*")
	var out []inputDevice
	for _, s := range sys {
		nameBytes, err := os.ReadFile(filepath.Join(s, "device", "name"))
		if err != nil {
			continue
		}
		out = append(out, inputDevice{
			Path: "/dev/input/" + filepath.Base(s),
			Name: strings.TrimSpace(string(nameBytes)),
		})
	}
	return out
}

func findInput(match func(name string) bool) (inputDevice, error) {
	devs := listInputDevices()
	for _, d := range devs {
		if match(strings.ToLower(d.Name)) {
			if _, err := os.Stat(d.Path); err == nil {
				return d, nil
			}
		}
	}
	var names []string
	for _, d := range devs {
		names = append(names, d.Name)
	}
	return inputDevice{}, fmt.Errorf("no matching input device (found: %s)", strings.Join(names, ", "))
}

// ReadEvent decodes one 32-bit ARM input_event.
func readEvent(buf []byte) (typ, code uint16, value int32, ok bool) {
	if len(buf) < eventSize {
		return 0, 0, 0, false
	}
	return binary.LittleEndian.Uint16(buf[8:10]),
		binary.LittleEndian.Uint16(buf[10:12]),
		int32(binary.LittleEndian.Uint32(buf[12:16])), true
}

// PowerWatcher reports presses of the power button.
type PowerWatcher struct {
	ch   chan struct{}
	Name string
	Path string
}

// OpenPower finds the power-button input device and starts watching it.
func OpenPower() (*PowerWatcher, error) {
	dev, err := findInput(func(n string) bool {
		return strings.Contains(n, "onkey") || strings.Contains(n, "power")
	})
	if err != nil {
		return nil, err
	}
	f, err := os.Open(dev.Path)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", dev.Path, err)
	}
	p := &PowerWatcher{ch: make(chan struct{}, 16), Name: dev.Name, Path: dev.Path}
	go func() {
		defer f.Close()
		buf := make([]byte, eventSize)
		for {
			n, err := f.Read(buf)
			if err != nil {
				return
			}
			typ, code, val, ok := readEvent(buf[:n])
			if !ok {
				continue
			}
			if typ == evKey && code == keyPower && val == 1 {
				select {
				case p.ch <- struct{}{}:
				default:
				}
			}
		}
	}()
	return p, nil
}

// Presses is the channel of power-button presses.
func (p *PowerWatcher) Presses() <-chan struct{} { return p.ch }

// Pending reports whether a press is waiting, consuming it.
func (p *PowerWatcher) Pending() bool {
	select {
	case <-p.ch:
		return true
	default:
		return false
	}
}

// Drain discards any waiting presses.
func (p *PowerWatcher) Drain() {
	for p.Pending() {
	}
}

// Tap is one touchscreen tap, in screen coordinates.
type Tap struct {
	X  int
	Y  int
	At time.Time
}

// TouchWatcher turns touchscreen events into taps.
type TouchWatcher struct {
	ch   chan Tap
	Name string
	Path string
}

// OpenTouch finds the touchscreen input device and starts watching it.
func OpenTouch() (*TouchWatcher, error) {
	dev, err := findInput(func(n string) bool {
		return strings.Contains(n, "cyttsp") || strings.Contains(n, "touch") || strings.Contains(n, "zforce")
	})
	if err != nil {
		return nil, err
	}
	f, err := os.Open(dev.Path)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", dev.Path, err)
	}
	t := &TouchWatcher{ch: make(chan Tap, 8), Name: dev.Name, Path: dev.Path}
	go func() {
		defer f.Close()
		buf := make([]byte, eventSize)
		var x, y int
		down := false
		hasTracking := false
		emit := func() {
			select {
			case t.ch <- Tap{X: x, Y: y, At: time.Now()}:
			default:
			}
		}
		for {
			n, err := f.Read(buf)
			if err != nil {
				return
			}
			typ, code, val, ok := readEvent(buf[:n])
			if !ok {
				continue
			}
			switch {
			case typ == evAbs && code == absMTPositionX:
				x = int(val)
			case typ == evAbs && code == absMTPositionY:
				y = int(val)
			case typ == evAbs && code == absMTTrackingID:
				hasTracking = true
				if val >= 0 {
					down = true
				} else if down {
					down = false
					emit()
				}
			case typ == evKey && code == btnTouch && !hasTracking:
				if val == 1 {
					down = true
				} else if val == 0 && down {
					down = false
					emit()
				}
			}
		}
	}()
	return t, nil
}

// Taps is the channel of completed taps.
func (t *TouchWatcher) Taps() <-chan Tap { return t.ch }

// Drain discards taps that are waiting.
func (t *TouchWatcher) Drain() {
	for {
		select {
		case <-t.ch:
		default:
			return
		}
	}
}
