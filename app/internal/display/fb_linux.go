package display

import (
	"encoding/binary"
	"fmt"
	"image"
	"os"
	"syscall"
	"unsafe"
)

const (
	fbioGetVScreenInfo = 0x4600
	fbioGetFScreenInfo = 0x4602

	// mxcfb ioctls for the Kindle K51 driver (Paperwhite 2 and later).
	mxcfbSendUpdate            = 0x4048462e // _IOW('F', 0x2E, struct mxcfb_update_data)
	mxcfbWaitForUpdateComplete = 0xc008462f // _IOWR('F', 0x2F, struct mxcfb_update_marker_data)

	// Waveform and update modes from KOReader's mxcfb_kindle_h.lua and FBInk's
	// mxcfb-kindle.h.
	waveformModeDU       = 1
	waveformModeGC16     = 2
	updateModePartial    = 0
	updateModeFull       = 1
	tempUseAuto          = 0x1001 // TEMP_USE_AUTO, used by KOReader for the PW2+ driver
	lineLengthOffset32   = 44
	lineLengthOffset64   = 48
	vScreenInfoBufferLen = 256
	fScreenInfoBufferLen = 160
)

// Geometry is the framebuffer's shape.
type Geometry struct {
	XRes         int
	YRes         int
	LineLength   int
	BitsPerPixel int
}

// mxcfbRect mirrors struct mxcfb_rect.
type mxcfbRect struct {
	Top    uint32
	Left   uint32
	Width  uint32
	Height uint32
}

// mxcfbAltBufferData mirrors struct mxcfb_alt_buffer_data (32-bit layout).
type mxcfbAltBufferData struct {
	PhysAddr  uint32
	Width     uint32
	Height    uint32
	AltRegion mxcfbRect
}

// mxcfbUpdateData mirrors struct mxcfb_update_data, 72 bytes on 32-bit ARM,
// matching the 0x4048462e ioctl size.
type mxcfbUpdateData struct {
	UpdateRegion         mxcfbRect
	WaveformMode         uint32
	UpdateMode           uint32
	UpdateMarker         uint32
	HistBWWaveformMode   uint32
	HistGrayWaveformMode uint32
	Temp                 int32
	Flags                uint32
	AltBufferData        mxcfbAltBufferData
}

// mxcfbUpdateMarkerData mirrors struct mxcfb_update_marker_data.
type mxcfbUpdateMarkerData struct {
	UpdateMarker  uint32
	CollisionTest uint32
}

// Device is an open e-ink framebuffer.
type Device struct {
	file   *os.File
	mem    []byte
	geo    Geometry
	marker uint32
}

// Open maps /dev/fb0 and reads its geometry.
func Open(fbPath string) (*Device, error) {
	f, err := os.OpenFile(fbPath, os.O_RDWR, 0)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", fbPath, err)
	}
	fail := func(err error) (*Device, error) {
		f.Close()
		return nil, err
	}

	var vbuf [vScreenInfoBufferLen]byte
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), fbioGetVScreenInfo, uintptr(unsafe.Pointer(&vbuf[0]))); e != 0 {
		return fail(fmt.Errorf("FBIOGET_VSCREENINFO: %v", e))
	}
	var fbuf [fScreenInfoBufferLen]byte
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), fbioGetFScreenInfo, uintptr(unsafe.Pointer(&fbuf[0]))); e != 0 {
		return fail(fmt.Errorf("FBIOGET_FSCREENINFO: %v", e))
	}

	xres := int(binary.LittleEndian.Uint32(vbuf[0:4]))
	yres := int(binary.LittleEndian.Uint32(vbuf[4:8]))
	bpp := int(binary.LittleEndian.Uint32(vbuf[24:28]))
	lineOff := lineLengthOffset32
	if unsafe.Sizeof(uintptr(0)) == 8 {
		lineOff = lineLengthOffset64
	}
	lineLen := int(binary.LittleEndian.Uint32(fbuf[lineOff : lineOff+4]))
	if xres <= 0 || yres <= 0 {
		return fail(fmt.Errorf("framebuffer reports invalid geometry %dx%d", xres, yres))
	}
	if bpp != 8 {
		return fail(fmt.Errorf("framebuffer is %d bits per pixel; this app needs the 8-bit grayscale Paperwhite framebuffer", bpp))
	}
	if lineLen < xres {
		lineLen = xres
	}
	size := lineLen * yres
	mem, err := syscall.Mmap(int(f.Fd()), 0, size, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_SHARED)
	if err != nil {
		return fail(fmt.Errorf("mmap framebuffer: %w", err))
	}
	return &Device{
		file: f,
		mem:  mem,
		geo:  Geometry{XRes: xres, YRes: yres, LineLength: lineLen, BitsPerPixel: bpp},
	}, nil
}

// Geometry returns the framebuffer geometry.
func (d *Device) Geometry() Geometry { return d.geo }

// Blit copies a grayscale image into the framebuffer, row by row, respecting
// the padded line length. The image is clipped to the screen.
func (d *Device) Blit(img *image.Gray) error {
	if img == nil {
		return fmt.Errorf("no image to draw")
	}
	b := img.Bounds()
	w := b.Dx()
	h := b.Dy()
	if w > d.geo.XRes {
		w = d.geo.XRes
	}
	if h > d.geo.YRes {
		h = d.geo.YRes
	}
	for y := 0; y < h; y++ {
		srcOff := img.PixOffset(b.Min.X, b.Min.Y+y)
		dstOff := y * d.geo.LineLength
		copy(d.mem[dstOff:dstOff+w], img.Pix[srcOff:srcOff+w])
	}
	return nil
}

// Refresh asks the e-ink controller to update the whole screen and waits for
// it to finish. A full refresh flashes cleanly (used for photos); a partial
// refresh updates without the flash (used for menu taps).
func (d *Device) Refresh(full bool) error {
	d.marker++
	if d.marker == 0 {
		d.marker = 1
	}
	mode := uint32(updateModePartial)
	if full {
		mode = updateModeFull
	}
	data := mxcfbUpdateData{
		UpdateRegion: mxcfbRect{
			Top:    0,
			Left:   0,
			Width:  uint32(d.geo.XRes),
			Height: uint32(d.geo.YRes),
		},
		WaveformMode:         waveformModeGC16,
		UpdateMode:           mode,
		UpdateMarker:         d.marker,
		HistBWWaveformMode:   waveformModeDU,
		HistGrayWaveformMode: waveformModeGC16,
		Temp:                 tempUseAuto,
		Flags:                0,
	}
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, d.file.Fd(), mxcfbSendUpdate, uintptr(unsafe.Pointer(&data))); e != 0 {
		return fmt.Errorf("MXCFB_SEND_UPDATE: %v", e)
	}
	md := mxcfbUpdateMarkerData{UpdateMarker: d.marker}
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, d.file.Fd(), mxcfbWaitForUpdateComplete, uintptr(unsafe.Pointer(&md))); e != 0 {
		return fmt.Errorf("MXCFB_WAIT_FOR_UPDATE_COMPLETE: %v", e)
	}
	return nil
}

// Close unmaps the framebuffer and closes the device.
func (d *Device) Close() error {
	var err error
	if d.mem != nil {
		if e := syscall.Munmap(d.mem); e != nil {
			err = e
		}
		d.mem = nil
	}
	if d.file != nil {
		if e := d.file.Close(); e != nil && err == nil {
			err = e
		}
		d.file = nil
	}
	return err
}
