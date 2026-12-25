// Package settings loads, validates and saves the Kindle Photo Frame settings
// file shared by the on-device menu and the web page.
package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	DefaultFolder          = "/mnt/us/pics"
	DefaultIntervalMinutes = 15
	MinIntervalMinutes     = 5
	MaxIntervalMinutes     = 1440
	DefaultStartTime       = "08:00"
	DefaultWebPort         = 8080
	DefaultMaxLight        = 24

	// LightUnset means the light level has not been captured from the device yet.
	LightUnset = -1

	// RootDir is the Kindle's user storage. The photo folder must be inside it.
	RootDir = "/mnt/us"
)

// Settings is the JSON settings file.
type Settings struct {
	URL              string `json:"url"`
	Folder           string `json:"folder"`
	IntervalMinutes  int    `json:"interval_minutes"`
	StartTimeEnabled bool   `json:"start_time_enabled"`
	StartTime        string `json:"start_time"`
	LightLevel       int    `json:"light_level"`
	WebPort          int    `json:"web_port"`
}

// Defaults returns the settings used when there is no settings file.
func Defaults() Settings {
	return Settings{
		Folder:           DefaultFolder,
		IntervalMinutes:  DefaultIntervalMinutes,
		StartTimeEnabled: false,
		StartTime:        DefaultStartTime,
		LightLevel:       LightUnset,
		WebPort:          DefaultWebPort,
	}
}

// ValidFolder reports whether folder is an absolute path inside /mnt/us.
func ValidFolder(folder string) bool {
	if folder == "" || !strings.HasPrefix(folder, "/") {
		return false
	}
	clean := path.Clean(folder)
	if clean != folder {
		return false
	}
	return clean == RootDir || strings.HasPrefix(clean, RootDir+"/")
}

// ParseStartTime parses a strict HH:MM clock time.
func ParseStartTime(s string) (hour, minute int, ok bool) {
	parts := strings.Split(s, ":")
	if len(parts) != 2 || len(parts[0]) < 1 || len(parts[0]) > 2 || len(parts[1]) != 2 {
		return 0, 0, false
	}
	h, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, 0, false
	}
	m, err := strconv.Atoi(parts[1])
	if err != nil || m < 0 || m > 59 || h < 0 || h > 23 {
		return 0, 0, false
	}
	return h, m, true
}

// FormatStartTime formats an hour and minute as HH:MM.
func FormatStartTime(hour, minute int) string {
	return fmt.Sprintf("%02d:%02d", hour, minute)
}

// Validate returns a corrected copy of s and a list of human-readable warnings
// for each value that was out of range and replaced by its default.
// maxLight is the device's highest light level.
func Validate(s Settings, maxLight int) (Settings, []string) {
	if maxLight <= 0 {
		maxLight = DefaultMaxLight
	}
	var warnings []string

	s.URL = strings.TrimSpace(s.URL)
	if s.URL != "" {
		lower := strings.ToLower(s.URL)
		if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
			warnings = append(warnings, fmt.Sprintf("Image URL %q is not an http:// or https:// address; cleared.", s.URL))
			s.URL = ""
		}
	}

	if !ValidFolder(s.Folder) {
		warnings = append(warnings, fmt.Sprintf("Photo folder %q is not inside %s; using %s.", s.Folder, RootDir, DefaultFolder))
		s.Folder = DefaultFolder
	}

	if s.IntervalMinutes < MinIntervalMinutes || s.IntervalMinutes > MaxIntervalMinutes {
		warnings = append(warnings, fmt.Sprintf("Change interval %d minutes is outside %d-%d; using %d.",
			s.IntervalMinutes, MinIntervalMinutes, MaxIntervalMinutes, DefaultIntervalMinutes))
		s.IntervalMinutes = DefaultIntervalMinutes
	}

	if _, _, ok := ParseStartTime(s.StartTime); !ok {
		warnings = append(warnings, fmt.Sprintf("Start time %q is not HH:MM; using %s.", s.StartTime, DefaultStartTime))
		s.StartTime = DefaultStartTime
	}

	if s.LightLevel != LightUnset && (s.LightLevel < 0 || s.LightLevel > maxLight) {
		warnings = append(warnings, fmt.Sprintf("Light level %d is outside 0-%d; reset.", s.LightLevel, maxLight))
		s.LightLevel = LightUnset
	}

	if s.WebPort < 1 || s.WebPort > 65535 {
		warnings = append(warnings, fmt.Sprintf("Web page port %d is invalid; using %d.", s.WebPort, DefaultWebPort))
		s.WebPort = DefaultWebPort
	}

	return s, warnings
}

// Load reads the settings file. A missing file gives defaults with no warning;
// an unreadable or malformed file gives defaults plus a warning. Invalid values
// are replaced one by one.
func Load(filePath string, maxLight int) (Settings, []string) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			if maxLight <= 0 {
				maxLight = DefaultMaxLight
			}
			return Defaults(), nil
		}
		return Defaults(), []string{fmt.Sprintf("Could not read settings file (%v); using defaults.", err)}
	}
	// Start from defaults so missing JSON fields keep their default values.
	s := Defaults()
	if err := json.Unmarshal(data, &s); err != nil {
		return Defaults(), []string{fmt.Sprintf("Settings file is not valid (%v); using defaults.", err)}
	}
	return Validate(s, maxLight)
}

// Save writes the settings file atomically (temporary file, then rename).
func Save(filePath string, s Settings) error {
	if err := os.MkdirAll(filepath.Dir(filePath), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := filePath + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, filePath); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}
