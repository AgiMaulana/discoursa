package history

import (
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/AgiMaulana/discoursa/internal/exporter"
	"github.com/AgiMaulana/discoursa/internal/models"
)

const (
	DefaultMaxEntries = 50
	KindPost          = "post"
	KindCampaign      = "campaign"
)

// Entry is a lightweight index record shown in the History drawer.
type Entry struct {
	ID           string   `json:"id"`
	Kind         string   `json:"kind"` // "post" or "campaign"
	Label        string   `json:"label"`
	Shortcodes   []string `json:"shortcodes"`
	ScrapedAt    string   `json:"scraped_at"`
	CommentCount int      `json:"comment_count"`
	ReplyCount   int      `json:"reply_count"`
	UniqueUsers  int      `json:"unique_users"`
	Files        []string `json:"files,omitempty"`
	SnapshotFile string   `json:"snapshot_file"`
}

// Snapshot stores the full reloadable scrape payload on disk (gzipped JSON).
type Snapshot struct {
	Entry    Entry                  `json:"entry"`
	Metadata models.Metadata        `json:"metadata"`
	Posts    []exporter.PostSummary `json:"posts,omitempty"`
	Comments []models.Comment       `json:"comments"`
	Files    []string               `json:"files,omitempty"`
}

// Store manages local scrape history snapshots and triage metadata.
type Store struct {
	mu         sync.Mutex
	baseDir    string
	maxEntries int
}

// DefaultBaseDir returns <OS UserConfigDir>/ig-scraper.
func DefaultBaseDir() string {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		return ".ig-scraper"
	}
	return filepath.Join(dir, "ig-scraper")
}

// NewStore creates a Store rooted at baseDir (defaults to DefaultBaseDir).
func NewStore(baseDir string) *Store {
	if strings.TrimSpace(baseDir) == "" {
		baseDir = DefaultBaseDir()
	}
	return &Store{
		baseDir:    baseDir,
		maxEntries: DefaultMaxEntries,
	}
}

func (s *Store) historyDir() string   { return filepath.Join(s.baseDir, "history") }
func (s *Store) snapshotsDir() string { return filepath.Join(s.baseDir, "history", "snapshots") }
func (s *Store) indexPath() string    { return filepath.Join(s.baseDir, "history", "index.json") }
func (s *Store) triageDir() string    { return filepath.Join(s.baseDir, "triage") }

func (s *Store) readIndexLocked() ([]Entry, error) {
	data, err := os.ReadFile(s.indexPath())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []Entry{}, nil
		}
		return nil, err
	}
	var entries []Entry
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, err
	}
	return entries, nil
}

func (s *Store) writeIndexLocked(entries []Entry) error {
	if err := os.MkdirAll(s.historyDir(), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.indexPath(), append(data, '\n'), 0o600)
}

func (s *Store) writeSnapshotLocked(id string, snap Snapshot) (string, error) {
	if err := os.MkdirAll(s.snapshotsDir(), 0o700); err != nil {
		return "", err
	}
	filename := id + ".json.gz"
	fullPath := filepath.Join(s.snapshotsDir(), filename)
	f, err := os.OpenFile(fullPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return "", err
	}
	gz := gzip.NewWriter(f)
	encErr := json.NewEncoder(gz).Encode(snap)
	closeGzErr := gz.Close()
	closeFileErr := f.Close()
	if encErr != nil {
		return "", encErr
	}
	if closeGzErr != nil {
		return "", closeGzErr
	}
	if closeFileErr != nil {
		return "", closeFileErr
	}
	return filename, nil
}

func makeEntryID(prefix string) string {
	clean := strings.TrimSpace(prefix)
	if clean == "" {
		clean = "run"
	}
	return fmt.Sprintf("%s_%d", clean, time.Now().UTC().UnixNano())
}

// SavePostSnapshot persists a single-post scrape result to local history.
func (s *Store) SavePostSnapshot(result *models.ScrapeResult, files []string) (Entry, error) {
	if result == nil {
		return Entry{}, errors.New("nil scrape result")
	}
	meta := result.Metadata()
	id := makeEntryID(meta.Shortcode)
	entry := Entry{
		ID:           id,
		Kind:         KindPost,
		Label:        meta.Shortcode,
		Shortcodes:   []string{meta.Shortcode},
		ScrapedAt:    time.Now().UTC().Format(time.RFC3339),
		CommentCount: meta.ScrapedCount,
		ReplyCount:   meta.ReplyCount,
		UniqueUsers:  meta.UniqueUsers,
		Files:        files,
		SnapshotFile: id + ".json.gz",
	}
	snap := Snapshot{
		Entry:    entry,
		Metadata: meta,
		Comments: result.Comments,
		Files:    files,
	}
	return s.saveEntry(entry, snap)
}

// SaveCampaignSnapshot persists a multi-post campaign scrape to local history.
func (s *Store) SaveCampaignSnapshot(res *exporter.CampaignResult, files []string) (Entry, error) {
	if res == nil {
		return Entry{}, errors.New("nil campaign result")
	}
	shortcodes := make([]string, 0, len(res.Posts))
	replies := 0
	users := make(map[string]struct{})
	for _, p := range res.Posts {
		if p.Shortcode != "" {
			shortcodes = append(shortcodes, p.Shortcode)
		}
	}
	for _, c := range res.CombinedComments {
		if c.IsReply {
			replies++
		}
		if c.Username != "" {
			users[strings.ToLower(c.Username)] = struct{}{}
		}
	}

	label := strings.TrimSpace(res.CampaignName)
	if label == "" {
		label = defaultCampaignLabel(shortcodes, len(res.Posts), res.CreatedAt)
	}
	id := makeEntryID("campaign")
	entry := Entry{
		ID:           id,
		Kind:         KindCampaign,
		Label:        label,
		Shortcodes:   shortcodes,
		ScrapedAt:    time.Now().UTC().Format(time.RFC3339),
		CommentCount: len(res.CombinedComments),
		ReplyCount:   replies,
		UniqueUsers:  len(users),
		Files:        files,
		SnapshotFile: id + ".json.gz",
	}
	meta := models.Metadata{
		Shortcode:      label,
		EngineUsed:     "batch",
		ScrapedCount:   entry.CommentCount,
		ReplyCount:     entry.ReplyCount,
		UniqueUsers:    entry.UniqueUsers,
		ElapsedSeconds: res.ElapsedSeconds,
		Warnings:       res.Warnings,
	}
	snap := Snapshot{
		Entry:    entry,
		Metadata: meta,
		Posts:    res.Posts,
		Comments: res.CombinedComments,
		Files:    files,
	}
	return s.saveEntry(entry, snap)
}

// defaultCampaignLabel builds a distinguishable fallback label from shortcodes and date.
func defaultCampaignLabel(shortcodes []string, postCount int, createdAt string) string {
	when := time.Now().UTC()
	if t, err := time.Parse(time.RFC3339, strings.TrimSpace(createdAt)); err == nil {
		when = t.UTC()
	}
	if len(shortcodes) == 0 {
		return fmt.Sprintf("Campaign (%d posts) · %s UTC", postCount, when.Format("2006-01-02 15:04:05"))
	}
	shown := shortcodes
	suffix := ""
	if len(shown) > 3 {
		shown = shown[:3]
		suffix = fmt.Sprintf(" +%d", len(shortcodes)-3)
	}
	return fmt.Sprintf("Campaign (%d posts: %s%s) · %s", postCount, strings.Join(shown, ", "), suffix, when.Format("2006-01-02"))
}

func (s *Store) saveEntry(entry Entry, snap Snapshot) (Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, err := s.writeSnapshotLocked(entry.ID, snap); err != nil {
		return Entry{}, err
	}

	entries, err := s.readIndexLocked()
	if err != nil {
		entries = []Entry{}
	}
	entries = append([]Entry{entry}, entries...)

	// Retention pruning
	if s.maxEntries > 0 && len(entries) > s.maxEntries {
		for _, old := range entries[s.maxEntries:] {
			_ = os.Remove(filepath.Join(s.snapshotsDir(), filepath.Base(old.SnapshotFile)))
		}
		entries = entries[:s.maxEntries]
	}

	if err := s.writeIndexLocked(entries); err != nil {
		return Entry{}, err
	}
	return entry, nil
}

// ListEntries returns saved history entries sorted newest-first.
func (s *Store) ListEntries() ([]Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	entries, err := s.readIndexLocked()
	if err != nil {
		return nil, err
	}
	sort.SliceStable(entries, func(i, j int) bool {
		return entries[i].ScrapedAt > entries[j].ScrapedAt
	})
	return entries, nil
}

// LoadSnapshot reads and decompresses a stored snapshot by ID.
func (s *Store) LoadSnapshot(id string) (*Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	entries, err := s.readIndexLocked()
	if err != nil {
		return nil, err
	}
	var target *Entry
	for i := range entries {
		if entries[i].ID == id {
			target = &entries[i]
			break
		}
	}
	if target == nil {
		return nil, fmt.Errorf("history entry %q not found", id)
	}
	return s.loadSnapshotFileLocked(target.SnapshotFile)
}

func (s *Store) loadSnapshotFileLocked(snapshotFile string) (*Snapshot, error) {
	fullPath := filepath.Join(s.snapshotsDir(), filepath.Base(snapshotFile))
	f, err := os.Open(fullPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	defer gz.Close()

	var snap Snapshot
	if err := json.NewDecoder(gz).Decode(&snap); err != nil {
		return nil, err
	}
	return &snap, nil
}

// DeleteEntry removes a history entry and its snapshot file.
func (s *Store) DeleteEntry(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	entries, err := s.readIndexLocked()
	if err != nil {
		return err
	}
	next := make([]Entry, 0, len(entries))
	for _, e := range entries {
		if e.ID == id {
			_ = os.Remove(filepath.Join(s.snapshotsDir(), filepath.Base(e.SnapshotFile)))
			continue
		}
		next = append(next, e)
	}
	return s.writeIndexLocked(next)
}

// ClearAll removes all saved history snapshots, index entries, and legacy triage files.
func (s *Store) ClearAll() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := os.RemoveAll(s.historyDir()); err != nil {
		return err
	}
	if err := os.RemoveAll(filepath.Join(s.baseDir, "triage")); err != nil {
		return err
	}
	return nil
}

// FindLatestForShortcode loads the most recent saved post snapshot matching shortcode.
func (s *Store) FindLatestForShortcode(shortcode string) (*Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	code := strings.TrimSpace(shortcode)
	if code == "" {
		return nil, nil
	}
	entries, err := s.readIndexLocked()
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if e.Kind != KindPost {
			continue
		}
		for _, sc := range e.Shortcodes {
			if strings.EqualFold(sc, code) {
				return s.loadSnapshotFileLocked(e.SnapshotFile)
			}
		}
	}
	return nil, nil
}
