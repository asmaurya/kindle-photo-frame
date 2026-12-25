package settings

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultsValid(t *testing.T) {
	d := Defaults()
	if d.Folder != DefaultFolder || d.IntervalMinutes != DefaultIntervalMinutes {
		t.Fatalf("unexpected defaults: %+v", d)
	}
	if d.StartTimeEnabled || d.StartTime != DefaultStartTime || d.WebPort != DefaultWebPort || d.LightLevel != LightUnset {
		t.Fatalf("unexpected defaults: %+v", d)
	}
	got, warns := Validate(d, DefaultMaxLight)
	if len(warns) != 0 {
		t.Fatalf("defaults produced warnings: %v", warns)
	}
	if got != d {
		t.Fatalf("defaults changed by Validate: %+v", got)
	}
}

func TestLoadMissingFileGivesDefaults(t *testing.T) {
	p := filepath.Join(t.TempDir(), "nope", "settings.json")
	s, warns := Load(p, DefaultMaxLight)
	if len(warns) != 0 {
		t.Fatalf("unexpected warnings: %v", warns)
	}
	if s != Defaults() {
		t.Fatalf("got %+v, want defaults", s)
	}
}

func TestLoadMalformedJSON(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(p, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	s, warns := Load(p, DefaultMaxLight)
	if len(warns) == 0 {
		t.Fatal("expected a warning for malformed JSON")
	}
	if s != Defaults() {
		t.Fatalf("got %+v, want defaults", s)
	}
}

func TestLoadPartialJSONKeepsDefaults(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(p, []byte(`{"url":"http://1.2.3.4:8765/image/current","interval_minutes":30}`), 0o644); err != nil {
		t.Fatal(err)
	}
	s, warns := Load(p, DefaultMaxLight)
	if len(warns) != 0 {
		t.Fatalf("unexpected warnings: %v", warns)
	}
	if s.URL != "http://1.2.3.4:8765/image/current" || s.IntervalMinutes != 30 {
		t.Fatalf("fields not loaded: %+v", s)
	}
	if s.Folder != DefaultFolder || s.StartTime != DefaultStartTime || s.LightLevel != LightUnset || s.WebPort != DefaultWebPort {
		t.Fatalf("missing fields did not keep defaults: %+v", s)
	}
}

func TestValidatePerFieldWarnings(t *testing.T) {
	in := Settings{
		URL:              " ftp://example.com/x.jpg ",
		Folder:           "/etc",
		IntervalMinutes:  4,
		StartTimeEnabled: true,
		StartTime:        "25:00",
		LightLevel:       99,
		WebPort:          70000,
	}
	got, warns := Validate(in, 24)
	if len(warns) != 6 {
		t.Fatalf("expected 6 warnings, got %d: %v", len(warns), warns)
	}
	want := Defaults()
	want.StartTimeEnabled = true // a valid value; only invalid fields are reset
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestValidateIntervalBounds(t *testing.T) {
	for _, n := range []int{5, 15, 1440} {
		s := Defaults()
		s.IntervalMinutes = n
		got, warns := Validate(s, 24)
		if len(warns) != 0 || got.IntervalMinutes != n {
			t.Fatalf("interval %d rejected: %v", n, warns)
		}
	}
	for _, n := range []int{0, -5, 4, 1441} {
		s := Defaults()
		s.IntervalMinutes = n
		got, warns := Validate(s, 24)
		if len(warns) == 0 || got.IntervalMinutes != DefaultIntervalMinutes {
			t.Fatalf("interval %d accepted or not reset", n)
		}
	}
}

func TestValidFolder(t *testing.T) {
	good := []string{"/mnt/us", "/mnt/us/pics", "/mnt/us/a/b", "/mnt/us/pics/"}
	// Note: a trailing slash is not a clean path and is rejected.
	if ValidFolder("/mnt/us/pics/") {
		t.Fatal("/mnt/us/pics/ should be rejected unless cleaned")
	}
	for _, f := range []string{"/mnt/us", "/mnt/us/pics", "/mnt/us/a/b"} {
		if !ValidFolder(f) {
			t.Errorf("%q should be valid", f)
		}
	}
	bad := []string{"", "pics", "/etc", "/mnt/usx", "/mnt/us/../etc", "/mnt/us/a/../..", "/mnt/usextra"}
	bad = append(bad, good[3])
	for _, f := range bad {
		if ValidFolder(f) {
			t.Errorf("%q should be rejected", f)
		}
	}
}

func TestParseAndFormatStartTime(t *testing.T) {
	cases := []struct {
		in   string
		h, m int
		ok   bool
	}{
		{"08:00", 8, 0, true},
		{"8:05", 8, 5, true},
		{"23:59", 23, 59, true},
		{"00:00", 0, 0, true},
		{"24:00", 0, 0, false},
		{"12:60", 0, 0, false},
		{"12:5", 0, 0, false},
		{"-1:00", 0, 0, false},
		{"ab:cd", 0, 0, false},
		{"", 0, 0, false},
		{"12:00:00", 0, 0, false},
	}
	for _, c := range cases {
		h, m, ok := ParseStartTime(c.in)
		if ok != c.ok || (ok && (h != c.h || m != c.m)) {
			t.Errorf("ParseStartTime(%q) = %d,%d,%v; want %d,%d,%v", c.in, h, m, ok, c.h, c.m, c.ok)
		}
	}
	if got := FormatStartTime(8, 5); got != "08:05" {
		t.Errorf("FormatStartTime = %q", got)
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sub", "settings.json")
	s := Settings{
		URL:              "http://192.168.1.20:8765/image/current",
		Folder:           "/mnt/us/photos",
		IntervalMinutes:  90,
		StartTimeEnabled: true,
		StartTime:        "06:45",
		LightLevel:       12,
		WebPort:          8080,
	}
	if err := Save(p, s); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, warns := Load(p, 24)
	if len(warns) != 0 {
		t.Fatalf("warnings: %v", warns)
	}
	if got != s {
		t.Fatalf("round trip mismatch:\n got %+v\nwant %+v", got, s)
	}
	data, err := os.ReadFile(p)
	if err != nil || !strings.Contains(string(data), "\"interval_minutes\": 90") {
		t.Fatalf("file contents unexpected: %s", data)
	}
	// No temp file left behind.
	if _, err := os.Stat(p + ".tmp"); !os.IsNotExist(err) {
		t.Fatal("temp file left behind")
	}
}

func TestLightValidationUsesDeviceMax(t *testing.T) {
	s := Defaults()
	s.LightLevel = 30
	if got, warns := Validate(s, 24); got.LightLevel != LightUnset || len(warns) == 0 {
		t.Fatalf("level above max not reset: %+v %v", got, warns)
	}
	s.LightLevel = 24
	if got, warns := Validate(s, 24); got.LightLevel != 24 || len(warns) != 0 {
		t.Fatalf("level at max rejected: %+v %v", got, warns)
	}
}
