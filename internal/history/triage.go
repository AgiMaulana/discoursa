package history

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// TriageItem represents a community manager's status tag and optional note for a comment.
type TriageItem struct {
	Tag       string `json:"tag"` // "", "lead", "support", "testimonial", "faq", "replied"
	Note      string `json:"note,omitempty"`
	UpdatedAt string `json:"updated_at,omitempty"`
}

var validTriageTags = map[string]bool{
	"":            true,
	"lead":        true,
	"support":     true,
	"testimonial": true,
	"faq":         true,
	"replied":     true,
}

func cleanScopeKey(scope string) string {
	s := strings.TrimSpace(scope)
	if s == "" {
		return "default"
	}
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "default"
	}
	return b.String()
}

func (s *Store) triagePath(scope string) string {
	return filepath.Join(s.triageDir(), cleanScopeKey(scope)+".json")
}

// GetTriage returns all saved triage tags/notes for a post shortcode or campaign scope.
func (s *Store) GetTriage(scope string) (map[string]TriageItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.readTriageLocked(scope)
}

func (s *Store) readTriageLocked(scope string) (map[string]TriageItem, error) {
	data, err := os.ReadFile(s.triagePath(scope))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return map[string]TriageItem{}, nil
		}
		return nil, err
	}
	out := map[string]TriageItem{}
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// SaveTriageItem persists (or clears if tag & note are empty) a triage status for a comment.
func (s *Store) SaveTriageItem(scope, commentID string, item TriageItem) (map[string]TriageItem, error) {
	tag := strings.ToLower(strings.TrimSpace(item.Tag))
	if !validTriageTags[tag] {
		return nil, fmt.Errorf("invalid triage tag %q", item.Tag)
	}
	cid := strings.TrimSpace(commentID)
	if cid == "" {
		return nil, errors.New("comment id is required")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	all, err := s.readTriageLocked(scope)
	if err != nil {
		all = map[string]TriageItem{}
	}

	note := strings.TrimSpace(item.Note)
	if tag == "" && note == "" {
		delete(all, cid)
	} else {
		all[cid] = TriageItem{
			Tag:       tag,
			Note:      note,
			UpdatedAt: time.Now().UTC().Format(time.RFC3339),
		}
	}

	if err := os.MkdirAll(s.triageDir(), 0o700); err != nil {
		return nil, err
	}
	data, err := json.MarshalIndent(all, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(s.triagePath(scope), append(data, '\n'), 0o600); err != nil {
		return nil, err
	}
	return all, nil
}
