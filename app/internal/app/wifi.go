package app

import (
	"errors"
	"net"
	"net/url"
	"os"
	"strings"
	"syscall"
	"time"

	"kindle-photo-frame/internal/device"
)

// Wi-Fi indicator levels shown in the menu and on the web page.
const (
	wifiOff int32 = iota
	wifiReconnecting
	wifiConnected
)

func wifiLabel(level int) string {
	switch int32(level) {
	case wifiConnected:
		return "Wi-Fi: connected"
	case wifiReconnecting:
		return "Wi-Fi: reconnecting…"
	default:
		return "Wi-Fi: off"
	}
}

// probeTargets lists addresses the Kindle can test its network path against:
// the image URL's host when one is set, else the DNS server, else the default
// gateway. Any TCP answer (open or refused) proves the network works.
func probeTargets(sys *device.System, rawURL string) []string {
	var out []string
	if rawURL != "" {
		if u, err := url.Parse(rawURL); err == nil && u.Hostname() != "" {
			port := u.Port()
			if port == "" {
				port = "80"
			}
			out = append(out, net.JoinHostPort(u.Hostname(), port))
		}
	}
	if data, err := os.ReadFile("/etc/resolv.conf"); err == nil {
		for _, line := range strings.Split(string(data), "\n") {
			f := strings.Fields(line)
			if len(f) >= 2 && f[0] == "nameserver" {
				out = append(out, net.JoinHostPort(f[1], "53"))
			}
		}
	}
	if gw := sys.Gateway(); gw != "" {
		out = append(out, net.JoinHostPort(gw, "53"), net.JoinHostPort(gw, "80"))
	}
	return out
}

// dialAnswer reports whether a TCP dial to target gets any answer: a
// connection or a refusal both mean packets travel; only a timeout or a
// routing error means the network is down.
func dialAnswer(target string, timeout time.Duration) bool {
	conn, err := net.DialTimeout("tcp", target, timeout)
	if err == nil {
		conn.Close()
		return true
	}
	var opErr *net.OpError
	if errors.As(err, &opErr) && errors.Is(opErr.Err, syscall.ECONNREFUSED) {
		return true
	}
	return false
}

// probeNetwork tests the network path and returns the target that answered.
func probeNetwork(sys *device.System, rawURL string) (string, bool) {
	for _, target := range probeTargets(sys, rawURL) {
		if dialAnswer(target, 2*time.Second) {
			return target, true
		}
	}
	return "", false
}

// wifiKeeper keeps Wi-Fi working while the menu is open. Stopping Amazon's UI
// takes the Wi-Fi association down: the daemon can still report CONNECTED with
// the old IP while nothing gets through. While the menu is open this loop
// asks the Wi-Fi daemon to reconnect (the same LIPC calls KOReader makes) and
// probes the network; if the probe fails it cycles Wi-Fi off and on. During
// the screensaver the Kindle is asleep and Wi-Fi is not needed.
func (a *App) wifiKeeper() {
	tick := 0
	failures := 0
	lastLogged := ""
	logOnce := func(key, format string, args ...any) {
		if key == lastLogged {
			return
		}
		lastLogged = key
		a.logf(format, args...)
	}
	for !a.exit.Load() {
		tick++
		if !a.inMenu.Load() {
			time.Sleep(2 * time.Second)
			continue
		}
		ip := a.sys.LocalIP()
		state := a.sys.WifiState()
		a.wifiState.Store(state)
		daemonOK := ip != "" && (state == "" || state == "CONNECTED")

		if !daemonOK {
			if a.wifiView.Swap(wifiOff) != wifiOff {
				a.signalRedraw()
			}
			logOnce("down|"+ip+"|"+state, "wifi: not connected (ip=%q state=%q); asking wifid to enable Wi-Fi", ip, state)
			_ = a.sys.EnableWifi()
			time.Sleep(2 * time.Second)
			continue
		}

		// The daemon says connected. Verify the path every few seconds: a
		// dead association can keep its IP and CONNECTED state.
		if tick%3 == 0 || failures > 0 {
			st := a.snapshot()
			target, ok := probeNetwork(a.sys, st.URL)
			if ok {
				failures = 0
				if a.wifiView.Swap(wifiConnected) != wifiConnected {
					a.signalRedraw()
				}
				logOnce("up|"+ip, "wifi: connected ip=%s state=%q; network answers (%s)", ip, state, target)
			} else {
				failures++
				if a.wifiView.Swap(wifiReconnecting) != wifiReconnecting {
					a.signalRedraw()
				}
				if failures == 1 {
					a.logf("wifi: wifid says %q with ip %s but the network does not answer; diag: %s", state, ip, a.sys.NetDiag())
				}
				if failures >= 3 {
					a.logf("wifi: still unreachable; cycling Wi-Fi off and on")
					_ = a.sys.DisableWifi()
					time.Sleep(1500 * time.Millisecond)
					_ = a.sys.EnableWifi()
					failures = 0
				}
			}
		} else if a.wifiView.Load() == wifiOff {
			// Between probes, keep showing the last good state.
			a.wifiView.Store(wifiReconnecting)
			a.signalRedraw()
		}
		time.Sleep(2 * time.Second)
	}
}
