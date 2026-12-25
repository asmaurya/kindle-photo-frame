package device

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPreventSleepSavesAndRestoresPreviousValue(t *testing.T) {
	var calls []string
	sys := &System{Run: func(name string, args ...string) (string, error) {
		calls = append(calls, name+" "+strings.Join(args, " "))
		if name == "lipc-get-prop" {
			return "1\n", nil
		}
		return "", nil
	}}
	if err := sys.PreventSleep(true); err != nil {
		t.Fatal(err)
	}
	if err := sys.PreventSleep(false); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"lipc-get-prop com.lab126.powerd preventScreenSaver",
		"lipc-set-prop com.lab126.powerd preventScreenSaver 1",
		"lipc-set-prop com.lab126.powerd preventScreenSaver 1",
	}
	if len(calls) != len(want) {
		t.Fatalf("calls = %v, want %v", calls, want)
	}
	for i := range want {
		if calls[i] != want[i] {
			t.Fatalf("call %d = %q, want %q", i, calls[i], want[i])
		}
	}
}

func TestPreventSleepDefaultsToZeroWhenUnreadable(t *testing.T) {
	var calls []string
	sys := &System{Run: func(name string, args ...string) (string, error) {
		calls = append(calls, name+" "+strings.Join(args, " "))
		if name == "lipc-get-prop" {
			return "", os.ErrNotExist
		}
		return "", nil
	}}
	sys.PreventSleep(true)
	sys.PreventSleep(false)
	if len(calls) != 3 || !strings.HasSuffix(calls[2], "preventScreenSaver 0") {
		t.Fatalf("calls = %v", calls)
	}
}

func TestFrontLightReadWriteAndClamp(t *testing.T) {
	root := t.TempDir()
	bl := filepath.Join(root, "max77696-bl")
	if err := os.MkdirAll(bl, 0o755); err != nil {
		t.Fatal(err)
	}
	// A second unrelated directory must be skipped.
	if err := os.MkdirAll(filepath.Join(root, "aaa-other"), 0o755); err != nil {
		t.Fatal(err)
	}
	brightness := filepath.Join(bl, "brightness")
	if err := os.WriteFile(brightness, []byte("7\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bl, "max_brightness"), []byte("24\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Emulate the power daemon's flIntensity property.
	lipc := "7"
	var calls []string
	sys := &System{BacklightRoot: root, Run: func(name string, args ...string) (string, error) {
		calls = append(calls, name+" "+strings.Join(args, " "))
		a := args
		if len(a) > 0 && a[0] == "-i" {
			a = a[1:]
		}
		if len(a) >= 2 && a[1] == "flIntensity" {
			if name == "lipc-get-prop" {
				return lipc, nil
			}
			if name == "lipc-set-prop" && len(a) >= 3 {
				lipc = a[2]
				return "", nil
			}
		}
		return "", nil
	}}
	li, err := sys.ReadFrontLight()
	if err != nil {
		t.Fatal(err)
	}
	if li.Level != 7 || li.Max != 24 || li.Dir != bl {
		t.Fatalf("light info = %+v", li)
	}
	if err := sys.SetFrontLight(30); err != nil {
		t.Fatal(err)
	}
	li, _ = sys.ReadFrontLight()
	if li.Level != 24 || lipc != "24" {
		t.Fatalf("level above max = %d, lipc = %q, want 24", li.Level, lipc)
	}
	// Non-zero levels must NOT touch the sysfs brightness file: its raw scale
	// is dimmer than the firmware's mapping (the light would flicker then go dim).
	if got := readTrim(t, brightness); got != "7" {
		t.Fatalf("sysfs brightness changed by a non-zero SetFrontLight: %q, want untouched 7", got)
	}
	if err := sys.SetFrontLight(-5); err != nil {
		t.Fatal(err)
	}
	li, _ = sys.ReadFrontLight()
	if li.Level != 0 || lipc != "0" {
		t.Fatalf("level below zero = %d, lipc = %q, want 0", li.Level, lipc)
	}
	// Turning off uses sysfs as well, so the light is really dark.
	if got := readTrim(t, brightness); got != "0" {
		t.Fatalf("brightness file = %q, want 0", got)
	}
	// On these models lipc 0 with sysfs > 0 means "on at the lowest step".
	lipc = "0"
	os.WriteFile(brightness, []byte("9"), 0o644)
	if li, _ = sys.ReadFrontLight(); li.Level != 1 {
		t.Fatalf("lipc 0 + sysfs 9 = level %d, want 1", li.Level)
	}
	// lipc wins over sysfs when it is above 0.
	lipc = "12"
	os.WriteFile(brightness, []byte("3"), 0o644)
	if li, _ = sys.ReadFrontLight(); li.Level != 12 {
		t.Fatalf("lipc 12 + sysfs 3 = level %d, want 12", li.Level)
	}
	// Non-zero levels must set the daemon property (the real control).
	if err := sys.SetFrontLight(5); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, c := range calls {
		if c == "lipc-set-prop -i com.lab126.powerd flIntensity 5" {
			found = true
		}
	}
	if !found || lipc != "5" {
		t.Fatalf("SetFrontLight(5) did not set flIntensity via lipc; lipc=%q calls: %v", lipc, calls)
	}
	if got := readTrim(t, brightness); got != "3" {
		t.Fatalf("sysfs brightness = %q after SetFrontLight(5), want untouched 3", got)
	}
}

func TestSetFrontLightFallsBackToSysfsWithoutLIPC(t *testing.T) {
	root := t.TempDir()
	bl := filepath.Join(root, "bl")
	if err := os.MkdirAll(bl, 0o755); err != nil {
		t.Fatal(err)
	}
	brightness := filepath.Join(bl, "brightness")
	os.WriteFile(brightness, []byte("4"), 0o644)
	os.WriteFile(filepath.Join(bl, "max_brightness"), []byte("24"), 0o644)
	sys := &System{BacklightRoot: root, Run: func(name string, args ...string) (string, error) {
		if name == "lipc-set-prop" || name == "lipc-get-prop" {
			return "", os.ErrNotExist
		}
		return "", nil
	}}
	if err := sys.SetFrontLight(9); err != nil {
		t.Fatal(err)
	}
	if got := readTrim(t, brightness); got != "9" {
		t.Fatalf("fallback sysfs brightness = %q, want 9", got)
	}
}

func readTrim(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(b))
}

func TestParseListeningTCP(t *testing.T) {
	table := `  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode
   0: 00000000:1F90 00000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 12345 1 0000
   1: 0100007F:0035 00000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 23456 1 0000
   2: 0101A8C0:1F90 0101A8C0:9C40 01 00000000:00000000 00:00000000 00000000     0        0 34567 1 0000
`
	if !parseListeningTCP(table, 8080) {
		t.Fatal("port 8080 (1F90) should be listening")
	}
	if !parseListeningTCP(table, 53) {
		t.Fatal("port 53 (0035) should be listening on loopback")
	}
	if parseListeningTCP(table, 9999) {
		t.Fatal("port 9999 reported listening")
	}
	// A connection in ESTABLISHED state to 8080 is not a listener.
	onlyEstablished := `  sl  local_address rem_address   st
   0: 0101A8C0:1F90 0101A8C0:9C40 01 00000000:00000000 00:00000000 00000000 0 0 1 1 0000
`
	if parseListeningTCP(onlyEstablished, 8080) {
		t.Fatal("established socket counted as listener")
	}
}

func TestFirewallHelpers(t *testing.T) {
	var calls []string
	sys := &System{Run: func(name string, args ...string) (string, error) {
		calls = append(calls, name+" "+strings.Join(args, " "))
		switch strings.Join(args, " ") {
		case "-S INPUT":
			return "Chain INPUT (policy DROP)\n-A INPUT -i lo -j ACCEPT", nil
		case "-I INPUT -p tcp --dport 8080 -j ACCEPT":
			return "", nil
		}
		return "", nil
	}}
	// iptablesCmd needs a real binary; skip the lookup-dependent parts when
	// the test host has no iptables, but the parsing helper above runs always.
	if cmd := sys.iptablesCmd(); cmd == "" {
		t.Skip("iptables not installed on test host")
	}
	if rules := sys.InputFirewallRules(); !strings.Contains(rules, "Chain INPUT") {
		t.Fatalf("rules = %q", rules)
	}
	cmd := sys.AllowInboundTCP(8080)
	if cmd == "" {
		t.Fatal("AllowInboundTCP returned no command")
	}
	sys.RemoveInboundTCP(cmd, 8080)
	joined := strings.Join(calls, "|")
	if !strings.Contains(joined, "--dport 8080 -j ACCEPT") {
		t.Fatalf("calls: %s", joined)
	}
}

func TestFrontLightMissingDevice(t *testing.T) {
	sys := &System{BacklightRoot: t.TempDir(), Run: func(string, ...string) (string, error) { return "", nil }}
	if _, err := sys.ReadFrontLight(); err == nil {
		t.Fatal("expected error with no backlight device")
	}
	if err := sys.SetFrontLight(3); err == nil {
		t.Fatal("expected error with no backlight device")
	}
}

func TestParseDefaultGateway(t *testing.T) {
	route := "Iface\tDestination\tGateway \tFlags\tRefCnt\tUse\tMetric\tMask\t\tMTU\tWindow\tIRTT\n" +
		"wlan0\t00000000\t0101A8C0\t0003\t0\t0\t0\t00000000\t0\t0\t0\n" +
		"wlan0\t0001A8C0\t00000000\t0001\t0\t0\t0\t00FFFFFF\t0\t0\t0\n"
	if got := parseDefaultGateway(route); got != "192.168.1.1" {
		t.Fatalf("gateway = %q, want 192.168.1.1", got)
	}
	if got := parseDefaultGateway("Iface\tDestination\n"); got != "" {
		t.Fatalf("empty route gave %q", got)
	}
	// A route that is up but not a gateway is ignored.
	noGw := "Iface\tDestination\tGateway\tFlags\tRefCnt\tUse\tMetric\tMask\nwlan0\t00000000\t00000000\t0001\t0\t0\t0\t00000000\n"
	if got := parseDefaultGateway(noGw); got != "" {
		t.Fatalf("no-gateway route gave %q", got)
	}
}

func TestWifiStateEnabledAndEnable(t *testing.T) {
	var calls []string
	sys := &System{Run: func(name string, args ...string) (string, error) {
		calls = append(calls, name+" "+strings.Join(args, " "))
		switch {
		case name == "lipc-get-prop" && strings.Join(args, " ") == "com.lab126.wifid cmState":
			return "CONNECTED\n", nil
		case name == "lipc-get-prop" && strings.Join(args, " ") == "-i com.lab126.wifid enable":
			return "1\n", nil
		}
		return "", nil
	}}
	if got := sys.WifiState(); got != "CONNECTED" {
		t.Fatalf("WifiState = %q", got)
	}
	on, err := sys.WifiEnabled()
	if err != nil || !on {
		t.Fatalf("WifiEnabled = %v, %v", on, err)
	}
	if err := sys.EnableWifi(); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"lipc-get-prop com.lab126.wifid cmState",
		"lipc-get-prop -i com.lab126.wifid enable",
		"lipc-set-prop -i com.lab126.cmd wirelessEnable 1",
		"lipc-set-prop -i com.lab126.wifid enable 1",
	}
	if len(calls) != len(want) {
		t.Fatalf("calls = %v, want %v", calls, want)
	}
	for i := range want {
		if calls[i] != want[i] {
			t.Fatalf("call %d = %q, want %q", i, calls[i], want[i])
		}
	}
}

func TestWifiStateUnavailable(t *testing.T) {
	sys := &System{Run: func(string, ...string) (string, error) { return "", os.ErrNotExist }}
	if got := sys.WifiState(); got != "" {
		t.Fatalf("WifiState = %q, want empty", got)
	}
	if _, err := sys.WifiEnabled(); err == nil {
		t.Fatal("expected error when lipc is unavailable")
	}
}

func TestLoadTimeZoneFromEnv(t *testing.T) {
	t.Setenv("TZ", "Asia/Kolkata")
	sys := &System{}
	loc, name, err := sys.LoadTimeZone()
	if err != nil {
		t.Fatal(err)
	}
	if name != "Asia/Kolkata" || loc == nil {
		t.Fatalf("loc = %v name = %q", loc, name)
	}
}
