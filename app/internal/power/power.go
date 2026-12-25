// Package power sets the Kindle's RTC alarm and suspends it.
package power

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	defaultAlarmPath = "/sys/class/rtc/rtc0/wakealarm"
	defaultStatePath = "/sys/power/state"
)

// Manager controls suspend and the alarm that wakes the device.
type Manager struct {
	AlarmPath string
	StatePath string
}

// New returns a manager for the Kindle's rtc0 alarm and power state.
func New() *Manager {
	return &Manager{AlarmPath: defaultAlarmPath, StatePath: defaultStatePath}
}

// SetAlarm writes an absolute wake time to the RTC alarm.
func (m *Manager) SetAlarm(t time.Time) error {
	if err := os.WriteFile(m.AlarmPath, []byte("0\n"), 0); err != nil {
		return fmt.Errorf("clear wakealarm: %w", err)
	}
	secs := strconv.FormatInt(t.Unix(), 10) + "\n"
	if err := os.WriteFile(m.AlarmPath, []byte(secs), 0); err != nil {
		return fmt.Errorf("set wakealarm: %w", err)
	}
	return nil
}

// ReadAlarm returns the current wakealarm value (for logging and the self-test).
func (m *Manager) ReadAlarm() string {
	b, err := os.ReadFile(m.AlarmPath)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// Suspend writes "mem" to /sys/power/state. The write blocks until the device
// wakes, whether by the alarm or by the power button.
func (m *Manager) Suspend() error {
	syscall.Sync()
	if err := os.WriteFile(m.StatePath, []byte("mem\n"), 0); err != nil {
		return fmt.Errorf("suspend: %w", err)
	}
	return nil
}
