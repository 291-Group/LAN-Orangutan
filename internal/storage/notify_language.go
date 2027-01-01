package storage

import (
	"strings"

	"github.com/291-Group/LAN-Orangutan/internal/i18n"
	"github.com/291-Group/LAN-Orangutan/internal/uerr"
)

// NotifyLanguage returns the language webhook messages are written in: English
// unless the user has chosen another. The interface language cannot be used,
// since each browser keeps its own and a message goes out with none open.
func (s *Storage) NotifyLanguage() string {
	defer s.readLock()()
	return i18n.Get(s.state.NotifyLanguage).ID
}

// SetNotifyLanguage changes the language webhook messages are written in.
func (s *Storage) SetNotifyLanguage(lang string) error {
	lang = strings.ToLower(strings.TrimSpace(lang))
	if !i18n.Supported(lang) {
		return uerr.Newf("webhook.language", "%q is not an available language", "value", lang)
	}
	if lang == i18n.Default {
		lang = ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.syncLocked()
	s.state.NotifyLanguage = lang
	return s.saveState()
}
