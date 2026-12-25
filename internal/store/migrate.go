package store

import (
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/AgiMaulana/discoursa/internal/history"
)

// MigrateLegacyHistory imports legacy history index, gzip snapshots, and triage JSON files from
// legacyBaseDir into the default workspace without deleting any original files.
// Rerunning MigrateLegacyHistory is completely idempotent.
func (s *Store) MigrateLegacyHistory(legacyBaseDir string) (MigrationReport, error) {
	var rep MigrationReport
	if strings.TrimSpace(legacyBaseDir) == "" {
		legacyBaseDir = history.DefaultBaseDir()
	}

	if err := s.ensureDefaultWorkspace(); err != nil {
		return rep, err
	}

	// 1. Migrate legacy history snapshots from index.json + snapshots/*.json.gz
	indexPath := filepath.Join(legacyBaseDir, "history", "index.json")
	snapshotsDir := filepath.Join(legacyBaseDir, "history", "snapshots")
	if raw, err := os.ReadFile(indexPath); err == nil {
		var entries []history.Entry
		if uerr := json.Unmarshal(raw, &entries); uerr != nil {
			rep.SkippedFiles = append(rep.SkippedFiles, fmt.Sprintf("history/index.json: invalid JSON (%v)", uerr))
		} else {
			for _, e := range entries {
				legacyKey := "history:" + e.ID
				if s.isLegacyMigrated(legacyKey) {
					rep.AlreadyMigrated++
					continue
				}

				snapPath := filepath.Join(snapshotsDir, filepath.Base(e.SnapshotFile))
				legacySnap, serr := readLegacySnapshot(snapPath)
				if serr != nil {
					rep.SkippedSnapshots++
					rep.SkippedFiles = append(rep.SkippedFiles, fmt.Sprintf("%s: %v", filepath.Base(snapPath), serr))
					continue
				}

				var campaignID string
				if e.Kind == history.KindCampaign {
					camp, cerr := s.SaveCampaign(Campaign{
						WorkspaceID:  DefaultWorkspaceID,
						Name:         e.Label,
						CampaignType: "campaign",
						Description:  "Migrated from legacy history",
					})
					if cerr == nil {
						campaignID = camp.ID
					}
				}

				sc := e.Label
				if len(e.Shortcodes) > 0 && e.Shortcodes[0] != "" {
					sc = e.Shortcodes[0]
				}
				if legacySnap.Metadata.Shortcode != "" {
					sc = legacySnap.Metadata.Shortcode
				}

				// Upsert posts referenced by this snapshot
				var postID string
				if e.Kind == history.KindPost && sc != "" {
					p, perr := s.UpsertPost(Post{
						WorkspaceID:      DefaultWorkspaceID,
						Shortcode:        sc,
						MediaID:          legacySnap.Metadata.MediaID,
						CanonicalURL:     legacySnap.Metadata.PostURL,
						ReportedComments: legacySnap.Metadata.TotalReportedCount,
					})
					if perr == nil && p != nil {
						postID = p.ID
					}
				} else if e.Kind == history.KindCampaign {
					for _, ps := range legacySnap.Posts {
						if strings.TrimSpace(ps.Shortcode) == "" {
							continue
						}
						p, perr := s.UpsertPost(Post{
							WorkspaceID:  DefaultWorkspaceID,
							Shortcode:    ps.Shortcode,
							CanonicalURL: ps.PostURL,
						})
						if perr == nil && p != nil && campaignID != "" {
							_, _ = s.SaveCampaignPost(CampaignPost{
								WorkspaceID: DefaultWorkspaceID,
								CampaignID:  campaignID,
								PostID:      p.ID,
								Shortcode:   ps.Shortcode,
							})
						}
					}
				}

				snap := Snapshot{
					ID:              "leg_" + e.ID,
					WorkspaceID:     DefaultWorkspaceID,
					CampaignID:      campaignID,
					PostID:          postID,
					Shortcode:       sc,
					Kind:            e.Kind,
					Label:           e.Label,
					SourceType:      "legacy_migration",
					CollectedAt:     e.ScrapedAt,
					ReportedTotal:   legacySnap.Metadata.TotalReportedCount,
					Status:          "ok",
					Warnings:        legacySnap.Metadata.Warnings,
					ExportFiles:     e.Files,
					ElapsedSeconds:  legacySnap.Metadata.ElapsedSeconds,
					LegacyHistoryID: e.ID,
				}
				if len(snap.Warnings) > 0 {
					snap.Status = "partial"
				}
				saved, werr := s.SaveSnapshotWithComments(snap, legacySnap.Comments)
				if werr != nil {
					rep.SkippedSnapshots++
					rep.SkippedFiles = append(rep.SkippedFiles, fmt.Sprintf("%s: %v", e.ID, werr))
					continue
				}
				if err := s.markLegacyMigrated(legacyKey, "snapshot", saved.ID); err != nil {
					return rep, err
				}
				rep.ImportedSnapshots++
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		rep.SkippedFiles = append(rep.SkippedFiles, fmt.Sprintf("history/index.json: %v", err))
	}

	// 2. Migrate legacy triage files from triage/*.json
	triageDir := filepath.Join(legacyBaseDir, "triage")
	if entries, err := os.ReadDir(triageDir); err == nil {
		for _, de := range entries {
			if de.IsDir() || !strings.HasSuffix(strings.ToLower(de.Name()), ".json") {
				continue
			}
			scope := strings.TrimSuffix(de.Name(), filepath.Ext(de.Name()))
			legacyKey := "triage:" + scope
			if s.isLegacyMigrated(legacyKey) {
				rep.AlreadyMigrated++
				continue
			}

			raw, rerr := os.ReadFile(filepath.Join(triageDir, de.Name()))
			if rerr != nil {
				rep.SkippedFiles = append(rep.SkippedFiles, fmt.Sprintf("triage/%s: %v", de.Name(), rerr))
				continue
			}
			var items map[string]history.TriageItem
			if uerr := json.Unmarshal(raw, &items); uerr != nil {
				rep.SkippedFiles = append(rep.SkippedFiles, fmt.Sprintf("triage/%s: invalid JSON (%v)", de.Name(), uerr))
				continue
			}

			for cid, item := range items {
				if _, serr := s.SaveTriage(DefaultWorkspaceID, scope, cid, item.Tag, item.Note); serr == nil {
					rep.ImportedTriage++
				}
			}
			if err := s.markLegacyMigrated(legacyKey, "triage", scope); err != nil {
				return rep, err
			}
		}
	}

	return rep, nil
}

func readLegacySnapshot(path string) (*history.Snapshot, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	defer gz.Close()
	var snap history.Snapshot
	if err := json.NewDecoder(gz).Decode(&snap); err != nil {
		return nil, err
	}
	return &snap, nil
}

func (s *Store) isLegacyMigrated(legacyKey string) bool {
	var exists int
	err := s.db.QueryRow(`SELECT 1 FROM legacy_migrations WHERE legacy_key = ?`, legacyKey).Scan(&exists)
	return err == nil && exists == 1
}

func (s *Store) markLegacyMigrated(legacyKey, entityType, newID string) error {
	_, err := s.db.Exec(`INSERT OR IGNORE INTO legacy_migrations(legacy_key, entity_type, new_id, migrated_at) VALUES (?, ?, ?, ?)`,
		legacyKey, entityType, newID, nowUTC())
	return err
}
