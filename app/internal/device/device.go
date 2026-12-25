// Package device holds the Kindle system operations that are not screen, input
// or power: the power-daemon flag, the front light, the IP address and the
// time zone.
package device

import (
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	defaultBacklightRoot = "/sys/class/backlight"
	defaultMaxLight      = 24
	maxLightCap          = 62
	powerd               = "com.lab126.powerd"
	wifid                = "com.lab126.wifid"
	cmdService           = "com.lab126.cmd"
)

// System wraps the Kindle's system files and commands.
type System struct {
	// BacklightRoot is the directory holding the backlight device.
	BacklightRoot string
	// Run executes a system command (swappable in tests).
	Run func(name string, args ...string) (string, error)

	prevPrevent      string
	preventSaved     bool
	lightDir         string
	lightDirResolved bool
}

// New returns a System talking to the real Kindle files and commands.
func New() *System {
	return &System{BacklightRoot: defaultBacklightRoot, Run: runCommand}
}

func runCommand(name string, args ...string) (string, error) {
	p, err := exec.LookPath(name)
	if err != nil {
		cand := "/usr/bin/" + name
		if _, e := os.Stat(cand); e == nil {
			p = cand
		} else {
			return "", err
		}
	}
	out, err := exec.Command(p, args...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// PreventSleep tells Amazon's power daemon not to blank the screen or sleep
// the device on its own while on is true, and restores the previous value when
// on is false.
func (s *System) PreventSleep(on bool) error {
	if on {
		if !s.preventSaved {
			s.prevPrevent = "0"
			if cur, err := s.Run("lipc-get-prop", powerd, "preventScreenSaver"); err == nil {
				if v := strings.TrimSpace(cur); v == "0" || v == "1" {
					s.prevPrevent = v
				}
			}
			s.preventSaved = true
		}
		_, err := s.Run("lipc-set-prop", powerd, "preventScreenSaver", "1")
		return err
	}
	val := "0"
	if s.preventSaved && s.prevPrevent != "" {
		val = s.prevPrevent
	}
	_, err := s.Run("lipc-set-prop", powerd, "preventScreenSaver", val)
	return err
}

// resolveLight finds the backlight directory once.
func (s *System) resolveLight() (string, error) {
	if s.lightDirResolved {
		if s.lightDir == "" {
			return "", errors.New("no backlight device found")
		}
		return s.lightDir, nil
	}
	s.lightDirResolved = true
	matches, _ := filepath.Glob(filepath.Join(s.BacklightRoot, "*"))
	for _, m := range matches {
		if _, err := os.Stat(filepath.Join(m, "brightness")); err == nil {
			s.lightDir = m
			return s.lightDir, nil
		}
	}
	return "", errors.New("no backlight device found")
}

// LightInfo describes the front light.
type LightInfo struct {
	Level int
	Max   int
	Dir   string
}

// FrontLightRaw returns the raw front-light values for diagnostics: the power
// daemon's flIntensity property and the sysfs brightness file.
func (s *System) FrontLightRaw() (lipc, sysfs string) {
	lipc = "?"
	if out, err := s.Run("lipc-get-prop", "-i", powerd, "flIntensity"); err == nil {
		lipc = strings.TrimSpace(out)
	}
	sysfs = "?"
	if dir, err := s.resolveLight(); err == nil {
		if b, err := os.ReadFile(filepath.Join(dir, "brightness")); err == nil {
			sysfs = strings.TrimSpace(string(b))
		}
	}
	return lipc, sysfs
}

// ReadFrontLight returns the current level (0 = off) and the highest level.
// On the Paperwhite 2/3 the power daemon's flIntensity property is the real
// control; the sysfs brightness file is what truly switches the light off
// (lipc 0 leaves it on at the lowest step). Prefer lipc, then sysfs.
func (s *System) ReadFrontLight() (LightInfo, error) {
	dir, err := s.resolveLight()
	if err != nil {
		return LightInfo{}, err
	}
	info := LightInfo{Max: defaultMaxLight, Dir: dir}
	if b, err := os.ReadFile(filepath.Join(dir, "max_brightness")); err == nil {
		if v, e := strconv.Atoi(strings.TrimSpace(string(b))); e == nil && v > 0 && v <= maxLightCap {
			info.Max = v
		}
	}
	sysLevel, sysOK := -1, false
	if b, err := os.ReadFile(filepath.Join(dir, "brightness")); err == nil {
		if v, e := strconv.Atoi(strings.TrimSpace(string(b))); e == nil {
			sysLevel, sysOK = v, true
		}
	}
	lipcLevel := -1
	if out, err := s.Run("lipc-get-prop", "-i", powerd, "flIntensity"); err == nil {
		if v, e := strconv.Atoi(strings.TrimSpace(out)); e == nil {
			lipcLevel = v
		}
	}
	switch {
	case lipcLevel > 0:
		info.Level = lipcLevel
	case lipcLevel == 0 && sysOK && sysLevel == 0:
		info.Level = 0 // really off: lipc 0 and sysfs 0
	case lipcLevel == 0 && sysOK && sysLevel > 0:
		info.Level = 1 // lipc 0 on these models leaves the light on at the lowest step
	case lipcLevel < 0 && sysOK:
		info.Level = sysLevel
	default:
		info.Level = 0
	}
	if info.Level < 0 {
		info.Level = 0
	}
	if info.Level > info.Max {
		info.Level = info.Max
	}
	return info, nil
}

// SetFrontLight sets the light to level, clamped to the device range.
//
// On the Paperwhite 2/3:
//   - level 0 turns the light off for real: lipc flIntensity 0 AND sysfs
//     brightness 0 (lipc 0 alone leaves the light on at its lowest step);
//   - levels 1..max go ONLY through the power daemon's flIntensity property,
//     exactly as KOReader does. The sysfs brightness file must not be written
//     for non-zero levels: its raw scale is much dimmer than the firmware's
//     per-level mapping, so writing it would override the correct brightness.
//
// Only if lipc is unavailable does a non-zero level fall back to sysfs.
func (s *System) SetFrontLight(level int) error {
	info, err := s.ReadFrontLight()
	if err != nil {
		return err
	}
	if level < 0 {
		level = 0
	}
	if level > info.Max {
		level = info.Max
	}
	val := strconv.Itoa(level)
	if level == 0 {
		_, lipcErr := s.Run("lipc-set-prop", "-i", powerd, "flIntensity", "0")
		fileErr := os.WriteFile(filepath.Join(info.Dir, "brightness"), []byte("0"), 0)
		if lipcErr != nil && fileErr != nil {
			return fmt.Errorf("lipc: %v; sysfs: %v", lipcErr, fileErr)
		}
		return nil
	}
	if _, err := s.Run("lipc-set-prop", "-i", powerd, "flIntensity", val); err == nil {
		return nil
	}
	return os.WriteFile(filepath.Join(info.Dir, "brightness"), []byte(val), 0)
}

// WifiState returns the Wi-Fi daemon's connection state (for example
// "CONNECTED", "READY", "PENDING"), or "" when it cannot be read.
func (s *System) WifiState() string {
	out, err := s.Run("lipc-get-prop", wifid, "cmState")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// WifiEnabled reports whether the Wi-Fi daemon's enable flag is on.
func (s *System) WifiEnabled() (bool, error) {
	out, err := s.Run("lipc-get-prop", "-i", wifid, "enable")
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(out) == "1", nil
}

// EnableWifi asks the Kindle's Wi-Fi daemon to turn Wi-Fi on. Stopping
// Amazon's UI takes Wi-Fi down with it, so the app makes the same calls
// KOReader makes to bring it back while the framework is stopped.
func (s *System) EnableWifi() error {
	// Prefer Wi-Fi over 3G/4G, then enable wifid.
	s.Run("lipc-set-prop", "-i", cmdService, "wirelessEnable", "1")
	_, err := s.Run("lipc-set-prop", "-i", wifid, "enable", "1")
	return err
}

// DisableWifi asks the Wi-Fi daemon to turn Wi-Fi off.
func (s *System) DisableWifi() error {
	_, err := s.Run("lipc-set-prop", "-i", wifid, "enable", "0")
	return err
}

// Gateway returns the default IPv4 gateway from /proc/net/route, or "".
func (s *System) Gateway() string {
	data, err := os.ReadFile("/proc/net/route")
	if err != nil {
		return ""
	}
	return parseDefaultGateway(string(data))
}

// parseDefaultGateway finds the default route in /proc/net/route. The address
// columns are little-endian hex (0101A8C0 is 192.168.1.1).
func parseDefaultGateway(route string) string {
	lines := strings.Split(route, "\n")
	for _, line := range lines[1:] {
		f := strings.Fields(line)
		if len(f) < 4 || f[1] != "00000000" {
			continue
		}
		flags, err := strconv.ParseUint(f[3], 16, 32)
		if err != nil || flags&0x3 != 0x3 { // RTF_UP | RTF_GATEWAY
			continue
		}
		gw, err := strconv.ParseUint(f[2], 16, 32)
		if err != nil || gw == 0 {
			continue
		}
		return fmt.Sprintf("%d.%d.%d.%d", byte(gw), byte(gw>>8), byte(gw>>16), byte(gw>>24))
	}
	return ""
}

// NetDiag returns one line of network facts for the log when the Wi-Fi daemon
// claims a connection but the network does not answer.
func (s *System) NetDiag() string {
	var parts []string
	for _, f := range []string{"operstate", "carrier", "carrier_changes"} {
		if b, err := os.ReadFile(filepath.Join("/sys/class/net/wlan0", f)); err == nil {
			parts = append(parts, f+"="+strings.TrimSpace(string(b)))
		}
	}
	for _, cmd := range []string{"ifconfig", "iwconfig"} {
		if out, err := s.Run(cmd, "wlan0"); err == nil && strings.TrimSpace(out) != "" {
			parts = append(parts, cmd+"="+strings.Join(strings.Fields(out), " "))
		}
	}
	if gw := s.Gateway(); gw != "" {
		parts = append(parts, "gateway="+gw)
	}
	diag := strings.Join(parts, " ")
	if len(diag) > 400 {
		diag = diag[:400] + "…"
	}
	return diag
}

// iptablesCmd finds the iptables binary, or "".
func (s *System) iptablesCmd() string {
	for _, c := range []string{"/sbin/iptables", "/usr/sbin/iptables", "/usr/bin/iptables"} {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c
		}
	}
	if p, err := exec.LookPath("iptables"); err == nil {
		return p
	}
	return ""
}

// InputFirewallRules returns the iptables filter INPUT chain, for diagnostics.
func (s *System) InputFirewallRules() string {
	cmd := s.iptablesCmd()
	if cmd == "" {
		return ""
	}
	out, err := s.Run(cmd, "-S", "INPUT")
	if err != nil {
		return "iptables -S INPUT failed: " + err.Error() + " " + out
	}
	return strings.Join(strings.Fields(out), " ")
}

// AllowInboundTCP inserts an iptables ACCEPT rule for a TCP port so the
// settings page can be reached from the laptop. With Amazon's UI stopped its
// firewall rules block new inbound connections. It returns the iptables
// command used, or "" when the rule could not be added.
func (s *System) AllowInboundTCP(port int) string {
	cmd := s.iptablesCmd()
	if cmd == "" {
		return ""
	}
	p := strconv.Itoa(port)
	if out, err := s.Run(cmd, "-I", "INPUT", "-p", "tcp", "--dport", p, "-j", "ACCEPT"); err != nil {
		_ = out
		return ""
	}
	return cmd
}

// RemoveInboundTCP removes the ACCEPT rule added by AllowInboundTCP.
func (s *System) RemoveInboundTCP(cmd string, port int) {
	if cmd == "" {
		return
	}
	s.Run(cmd, "-D", "INPUT", "-p", "tcp", "--dport", strconv.Itoa(port), "-j", "ACCEPT")
}

// ListeningTCP reports whether a TCP port is listening on IPv4, from
// /proc/net/tcp.
func (s *System) ListeningTCP(port int) bool {
	data, err := os.ReadFile("/proc/net/tcp")
	if err != nil {
		return false
	}
	return parseListeningTCP(string(data), port)
}

func parseListeningTCP(table string, port int) bool {
	lines := strings.Split(table, "\n")
	for _, line := range lines[1:] {
		f := strings.Fields(line)
		if len(f) < 4 || f[3] != "0A" { // 0A = LISTEN
			continue
		}
		idx := strings.LastIndex(f[1], ":")
		if idx < 0 {
			continue
		}
		p, err := strconv.ParseUint(f[1][idx+1:], 16, 16)
		if err == nil && int(p) == port {
			return true
		}
	}
	return false
}

// LocalIP returns the first non-loopback IPv4 address of an up interface.
func (s *System) LocalIP() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := ifc.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipnet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip4 := ipnet.IP.To4()
			if ip4 == nil || ip4.IsLinkLocalUnicast() {
				continue
			}
			return ip4.String()
		}
	}
	return ""
}

// LoadTimeZone finds the Kindle's local time zone. It checks the TZ variable,
// then /etc/localtime (a TZif file), then /etc/timezone. The returned string
// describes the source or zone for logging and the settings page.
func (s *System) LoadTimeZone() (*time.Location, string, error) {
	if tz := strings.TrimSpace(os.Getenv("TZ")); tz != "" {
		name := strings.TrimPrefix(tz, ":")
		if loc, err := time.LoadLocation(name); err == nil {
			return loc, name, nil
		}
	}
	if data, err := os.ReadFile("/etc/localtime"); err == nil && len(data) > 4 && string(data[:4]) == "TZif" {
		if loc, err := time.LoadLocationFromTZData("Local", data); err == nil {
			return loc, loc.String(), nil
		}
	}
	if data, err := os.ReadFile("/etc/timezone"); err == nil {
		name := strings.TrimSpace(string(data))
		if name != "" {
			if loc, err := time.LoadLocation(name); err == nil {
				return loc, name, nil
			}
		}
	}
	return nil, "", errors.New("time zone not found")
}
