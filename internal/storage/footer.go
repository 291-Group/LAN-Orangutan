package storage

import (
	"strings"
	"unicode"

	"github.com/291-Group/LAN-Orangutan/internal/uerr"
)

// MaxFooterLen is the longest footer line, in characters: enough for a
// sentence, short enough to stay one line on most screens.
const MaxFooterLen = 120

// validateFooter trims the footer line and checks it is short enough and has no
// control characters. It is plain text: the page escapes it, so markup shows as
// typed.
func validateFooter(text string) (string, error) {
	text = strings.TrimSpace(text)
	for _, r := range text {
		// The bidi controls are invisible and can reorder the text around them.
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			return "", uerr.New("footer.controlChars", "the footer text must be a single line without control characters")
		}
	}
	if len([]rune(text)) > MaxFooterLen {
		return "", uerr.Newf("footer.tooLong", "the footer text cannot be longer than %d characters", "max", MaxFooterLen)
	}
	return text, nil
}

// Footer returns the user's own footer line and whether it is shown.
func (s *Storage) Footer() (text string, visible bool) {
	defer s.readLock()()
	return s.state.FooterText, !s.state.FooterHidden
}

// VisibleFooter returns the footer line to put on a page, or "" for none.
func (s *Storage) VisibleFooter() string {
	text, visible := s.Footer()
	if !visible {
		return ""
	}
	return text
}

// SetFooter changes the footer line, whether it is shown, or both; nil leaves
// that part alone. Hiding keeps the text for later. An empty text removes it.
func (s *Storage) SetFooter(text *string, visible *bool) error {
	if text != nil {
		clean, err := validateFooter(*text)
		if err != nil {
			return err
		}
		text = &clean
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.syncLocked()
	if text != nil {
		s.state.FooterText = *text
	}
	if visible != nil {
		s.state.FooterHidden = !*visible
	}
	return s.saveState()
}
