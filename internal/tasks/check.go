package tasks

import (
	"log"
	"time"
)

// watchFolders reads the library again when someone changed its folders
// or a source's, looking as often as the setting says. Only folders'
// modification times are checked, and only changed ones read.
func (m *Manager) watchFolders() {
	if m.checkEvery() > 0 {
		m.foldersChanged() // the first look only takes note
	}
	for {
		var tick <-chan time.Time
		if every := m.checkEvery(); every > 0 {
			tick = time.After(every)
		}
		select {
		case <-m.stop:
			return
		case <-m.settingsSet:
			continue
		case <-tick:
		}
		if !m.foldersChanged() {
			continue
		}
		log.Print("library: folders changed on disk; reading the library again")
		if err := m.svc.Rescan(); err != nil {
			log.Printf("library: scan failed: %v", err)
		}
	}
}

func (m *Manager) foldersChanged() bool {
	changed, err := m.svc.Library.FoldersChanged()
	if err != nil {
		log.Printf("library: looking for new files: %v", err)
	}
	return changed
}
