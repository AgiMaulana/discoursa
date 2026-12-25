package content

import (
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/AgiMaulana/discoursa/internal/store"
)

// ExportLibraryCSV exports approved FAQ and/or Testimonial library items to CSV.
// For testimonials, reuse_permission and anonymization are strictly enforced:
// - Items with reuse_permission == "denied" are excluded from external testimonial export.
// - Unless anonymize==false AND reuse_permission=="granted_public", source handles are redacted.
func ExportLibraryCSV(items []store.LibraryItem, outputPath string, anonymize bool, approvedOnly bool) (string, int, error) {
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return "", 0, err
	}
	f, err := os.Create(outputPath)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()

	w := csv.NewWriter(f)
	_ = w.Write([]string{"Kind", "Title", "QuestionOrQuote", "SuggestedCopy", "SourceAuthor", "Shortcode", "CampaignTag", "ProductTag", "ApprovalStatus", "ReusePermission", "ConsentDate"})

	exported := 0
	for i, it := range items {
		if approvedOnly && it.ApprovalStatus != "approved" {
			continue
		}
		if it.Kind == "testimonial" && it.ReusePermission == "denied" {
			continue
		}
		author := it.SourceUsername
		if it.Kind == "testimonial" {
			if anonymize || it.ReusePermission != "granted_public" {
				if author != "" {
					author = fmt.Sprintf("customer_%03d", i+1)
				}
			}
		} else if anonymize && author != "" {
			author = fmt.Sprintf("user_%03d", i+1)
		}

		_ = w.Write([]string{
			it.Kind,
			it.Title,
			it.QuestionOrQuote,
			it.SuggestedCopy,
			author,
			it.SourceShortcode,
			it.CampaignTag,
			it.ProductTag,
			it.ApprovalStatus,
			it.ReusePermission,
			it.ConsentDate,
		})
		exported++
	}
	w.Flush()
	return outputPath, exported, w.Error()
}

// ExportLeadsCSV exports selected lead pipeline records for CRM or community follow-up handoff.
func ExportLeadsCSV(leads []store.LeadRecord, outputPath string, anonymize bool) (string, error) {
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return "", err
	}
	f, err := os.Create(outputPath)
	if err != nil {
		return "", err
	}
	defer f.Close()

	w := csv.NewWriter(f)
	_ = w.Write([]string{"LeadID", "Status", "Username", "CommentText", "PostShortcode", "PostURL", "Unanswered", "DueDate", "OwnerNote", "History"})
	for i, l := range leads {
		u := l.Username
		if anonymize && u != "" {
			u = fmt.Sprintf("lead_%03d", i+1)
		}
		_ = w.Write([]string{
			l.ID, l.Status, u, l.CommentText, l.PostShortcode, l.PostURL,
			strconv.FormatBool(l.Unanswered), l.DueDate, l.OwnerNote, strings.Join(l.History, " ; "),
		})
	}
	w.Flush()
	return outputPath, w.Error()
}

// ExportFeedbackCSV exports product feedback items across datasets.
func ExportFeedbackCSV(items []store.ProductFeedback, outputPath string) (string, error) {
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return "", err
	}
	f, err := os.Create(outputPath)
	if err != nil {
		return "", err
	}
	defer f.Close()

	w := csv.NewWriter(f)
	_ = w.Write([]string{"ID", "Topic", "Product", "Type", "Frequency", "Status", "AssignmentNote", "CoverageNote", "SampleQuotes"})
	for _, fb := range items {
		_ = w.Write([]string{
			fb.ID, fb.Topic, fb.Product, fb.FeedbackType, strconv.Itoa(fb.Frequency),
			fb.Status, fb.AssignmentNote, fb.CoverageNote, strings.Join(fb.SampleQuotes, " | "),
		})
	}
	w.Flush()
	return outputPath, w.Error()
}
