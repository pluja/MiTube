package tasks

import (
	"fmt"
	"time"

	"mitube/internal/jobs"
	"mitube/internal/usererr"
)

type Settings struct {
	HeavyJobs    int         `json:"heavyJobs"`    // ffmpeg work at once: copies, seek previews, faces, sound for subtitles
	QuietHours   *QuietHours `json:"quietHours"`   // when task runs may start; none: any time
	CheckMinutes int         `json:"checkMinutes"` // how often to look for new files; 0: never
}

// QuietHours is a daily window of local time; it may cross midnight.
type QuietHours struct {
	From string `json:"from"` // "01:00"
	To   string `json:"to"`   // "07:00"
}

var defaults = Settings{HeavyJobs: 1, CheckMinutes: 10}

const (
	mostHeavyJobs    = 8
	mostCheckMinutes = 24 * 60
)

func (s Settings) check() error {
	switch {
	case s.HeavyJobs < 1 || s.HeavyJobs > mostHeavyJobs:
		return usererr.Error(fmt.Sprintf("Run 1 to %d heavy jobs at once.", mostHeavyJobs))
	case s.CheckMinutes < 0 || s.CheckMinutes > mostCheckMinutes:
		return usererr.Error(fmt.Sprintf("Look for new files every 1 to %d minutes, or 0 for never.", mostCheckMinutes))
	case s.QuietHours == nil:
		return nil
	}
	_, err := s.QuietHours.window()
	return err
}

func (q QuietHours) window() (jobs.QuietHours, error) {
	from, okFrom := minutes(q.From)
	to, okTo := minutes(q.To)
	switch {
	case !okFrom || !okTo:
		return jobs.QuietHours{}, usererr.Error("Write quiet hours as two times, like 01:00 and 07:00.")
	case from == to:
		return jobs.QuietHours{}, usererr.Error("Quiet hours need to start and end at different times.")
	}
	return jobs.QuietHours{From: from, To: to}, nil
}

// minutes after midnight, from "07:30".
func minutes(clock string) (int, bool) {
	t, err := time.Parse("15:04", clock)
	if err != nil {
		return 0, false
	}
	return t.Hour()*60 + t.Minute(), true
}

func (m *Manager) Settings() Settings {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.state.Settings
}

func (m *Manager) SetSettings(s Settings) (Settings, error) {
	if err := s.check(); err != nil {
		return Settings{}, err
	}
	m.settingsMu.Lock()
	m.mu.Lock()
	m.state.Settings = s
	m.mu.Unlock()
	m.apply(s)
	m.settingsMu.Unlock()
	select {
	case m.settingsSet <- struct{}{}:
	default:
	}
	m.changed()
	return s, nil
}

// apply: s is checked.
func (m *Manager) apply(s Settings) {
	m.jobs.SetHeavyLimit(s.HeavyJobs)
	var quiet jobs.QuietHours
	if s.QuietHours != nil {
		quiet, _ = s.QuietHours.window()
	}
	m.jobs.SetQuietHours(quiet)
}

func (m *Manager) checkEvery() time.Duration {
	return time.Duration(m.Settings().CheckMinutes) * m.minute
}
