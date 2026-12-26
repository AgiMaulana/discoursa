package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/AgiMaulana/discoursa/internal/analytics"
	"github.com/AgiMaulana/discoursa/internal/importer"
	"github.com/AgiMaulana/discoursa/internal/intelligence"
	"github.com/AgiMaulana/discoursa/internal/reports"
	"github.com/AgiMaulana/discoursa/internal/store"
)

func buildCreatorCmd() *cobra.Command {
	creatorCmd := &cobra.Command{
		Use:   "creator",
		Short: "Content creator engagement analytics, Insights import, and audience intelligence",
	}

	var (
		dbPath string
		wsID   string
	)
	creatorCmd.PersistentFlags().StringVar(&dbPath, "db", "", "Path to toolkit SQLite database")
	creatorCmd.PersistentFlags().StringVar(&wsID, "workspace", store.DefaultWorkspaceID, "Target workspace ID")

	// discoursa creator import-metrics <csv_or_xlsx>
	var importJSON bool
	importMetricsCmd := &cobra.Command{
		Use:   "import-metrics <csv_or_xlsx>",
		Short: "Import creator Insights metrics (views, reach, saves, shares, watch_time_sec, follows_gained)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := store.Open(dbPath)
			if err != nil {
				return err
			}
			defer st.Close()
			res, err := importer.CommitBusinessMetricsImport(st, args[0], importer.BusinessMetricImportOptions{
				WorkspaceID: wsID,
			})
			if err != nil {
				return err
			}
			if importJSON {
				return json.NewEncoder(os.Stdout).Encode(res)
			}
			fmt.Printf("Imported %d creator metrics from %s (invalid: %d).\n",
				res.ImportedCount, res.Preview.SourceFile, res.Preview.InvalidRows)
			return nil
		},
	}
	importMetricsCmd.Flags().BoolVar(&importJSON, "json", false, "Emit JSON output")

	// discoursa creator engagement
	var (
		engHandle string
		engJSON   bool
	)
	engCmd := &cobra.Command{
		Use:   "engagement",
		Short: "Compute Conversation Depth, Insights efficiency, Creator Reply Impact, and Peak Activity Hours",
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := store.Open(dbPath)
			if err != nil {
				return err
			}
			defer st.Close()
			ws, _ := st.GetWorkspace(wsID)
			if engHandle == "" && ws != nil {
				engHandle = ws.BrandHandle
			}
			snaps, err := st.ListSnapshots(wsID, "")
			if err != nil {
				return err
			}
			snapIDs := make([]string, 0, len(snaps))
			for _, s := range snaps {
				snapIDs = append(snapIDs, s.ID)
			}
			comments, _, err := st.LoadDeduplicatedComments(wsID, snapIDs)
			if err != nil {
				return err
			}
			posts, _ := st.ListPosts(wsID)
			postInputs := make([]analytics.CreatorPostInput, 0, len(posts))
			for _, p := range posts {
				postInputs = append(postInputs, analytics.CreatorPostInput{
					Shortcode:       p.Shortcode,
					Label:           p.Shortcode,
					Format:          p.Format,
					PublicLikeCount: p.PublicLikeCount,
					PublicViewCount: p.PublicViewCount,
					PublicPlayCount: p.PublicPlayCount,
				})
			}
			bms, _ := st.ListBusinessMetrics(wsID, "")
			metricInputs := make([]analytics.CreatorMetricInput, 0, len(bms))
			for _, m := range bms {
				metricInputs = append(metricInputs, analytics.CreatorMetricInput{
					PostShortcode: m.PostShortcode,
					MetricName:    m.MetricName,
					Value:         m.Value,
				})
			}
			rep := analytics.AnalyzeCreatorEngagement(comments, postInputs, metricInputs, engHandle)
			if engJSON {
				return json.NewEncoder(os.Stdout).Encode(rep)
			}
			fmt.Printf("Conversation Depth Score: %.1f/100 (%d comments across %d posts)\n",
				rep.ConversationDepthScore, rep.TotalComments, rep.TotalPosts)
			fmt.Printf("Substantive: %.1f%% | Reply Ratio: %.1f%% | Avg Length: %.1f chars\n",
				rep.SubstantiveRatePct, rep.ReplyRatioPct, rep.AvgCommentLength)
			if rep.Insights.TotalViews > 0 {
				fmt.Printf("Insights: %.0f views | %.0f saves (%.2f%%) | %.0f shares (%.2f%%) | %.2f comments/1K views\n",
					rep.Insights.TotalViews, rep.Insights.TotalSaves, rep.Insights.SaveRatePct,
					rep.Insights.TotalShares, rep.Insights.ShareRatePct, rep.Insights.CommentsPer1KViews)
			}
			fmt.Printf("Reply Impact: %s\n", rep.ReplyImpact.Insight)
			if len(rep.PeakActivityHours) > 0 {
				fmt.Printf("Peak Activity Window: %s (%d comments, %.1f%%)\n",
					rep.PeakActivityHours[0].Label, rep.PeakActivityHours[0].Count, rep.PeakActivityHours[0].SharePct)
			}
			return nil
		},
	}
	engCmd.Flags().StringVar(&engHandle, "handle", "", "Creator @handle override")
	engCmd.Flags().BoolVar(&engJSON, "json", false, "Emit JSON output")

	// discoursa creator intelligence
	var intelJSON bool
	intelCmd := &cobra.Command{
		Use:   "intelligence",
		Short: "Run Creator Intelligence lenses (Viewer Requests, Confusion Signals, Debate Radar, Format Benchmarks)",
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := store.Open(dbPath)
			if err != nil {
				return err
			}
			defer st.Close()
			snaps, err := st.ListSnapshots(wsID, "")
			if err != nil {
				return err
			}
			snapIDs := make([]string, 0, len(snaps))
			for _, s := range snaps {
				snapIDs = append(snapIDs, s.ID)
			}
			comments, _, err := st.LoadDeduplicatedComments(wsID, snapIDs)
			if err != nil {
				return err
			}
			posts, _ := st.ListPosts(wsID)
			rep := intelligence.AnalyzeCreatorIntelligence(comments, posts)
			if intelJSON {
				return json.NewEncoder(os.Stdout).Encode(rep)
			}
			fmt.Println(rep.CoverageNote)
			fmt.Printf("Viewer Request Clusters: %d | Confusion Signals: %d | Debate Radar Posts: %d | Formats: %d\n",
				len(rep.ViewerRequests), len(rep.ConfusionSignals), len(rep.DebateRadar), len(rep.FormatBenchmarks))
			for _, r := range rep.ViewerRequests {
				fmt.Printf("  [Request] %s: %d (%.1f%%)\n", r.Label, r.Count, r.SharePct)
			}
			for _, c := range rep.ConfusionSignals {
				fmt.Printf("  [Confusion] %s: %d (%.1f%%)\n", c.Label, c.Count, c.SharePct)
			}
			for _, d := range rep.DebateRadar {
				fmt.Printf("  [Radar] %s: %s — %s\n", d.Shortcode, d.Classification, d.Summary)
			}
			return nil
		},
	}
	intelCmd.Flags().BoolVar(&intelJSON, "json", false, "Emit JSON output")

	// discoursa creator superfans
	var sfJSON bool
	sfCmd := &cobra.Command{
		Use:   "superfans",
		Short: "Classify commenters into New, Returning (2 posts), and Core Superfans (3+ posts) + Series Retention",
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := store.Open(dbPath)
			if err != nil {
				return err
			}
			defer st.Close()
			snaps, err := st.ListSnapshots(wsID, "")
			if err != nil {
				return err
			}
			snapIDs := make([]string, 0, len(snaps))
			for _, s := range snaps {
				snapIDs = append(snapIDs, s.ID)
			}
			comments, _, err := st.LoadDeduplicatedComments(wsID, snapIDs)
			if err != nil {
				return err
			}
			posts, _ := st.ListPosts(wsID)
			order := make([]string, 0, len(posts))
			for _, p := range posts {
				if p.Shortcode != "" {
					order = append(order, p.Shortcode)
				}
			}
			rep := analytics.AnalyzeSuperfansAndRetention(comments, order)
			if sfJSON {
				return json.NewEncoder(os.Stdout).Encode(rep)
			}
			fmt.Println(rep.CoverageNote)
			for _, stp := range rep.SeriesRetention {
				fmt.Printf("  [Retention] %s -> %s: %d/%d retained (%.1f%%, Jaccard %.1f%%)\n",
					stp.FromPost, stp.ToPost, stp.RetainedCount, stp.FromCommenters, stp.RetentionPct, stp.JaccardPct)
			}
			return nil
		},
	}
	sfCmd.Flags().BoolVar(&sfJSON, "json", false, "Emit JSON output")

	// discoursa creator media-kit
	var (
		mkOutDir    string
		mkFormats   string
		mkTitle     string
		mkAnonymize bool
		mkJSON      bool
	)
	mkCmd := &cobra.Command{
		Use:   "media-kit",
		Short: "Export a branded Creator Media Kit & Sponsorship Proof bundle (PDF, PPTX, XLSX, CSV)",
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := store.Open(dbPath)
			if err != nil {
				return err
			}
			defer st.Close()
			ws, err := st.GetWorkspace(wsID)
			if err != nil {
				return err
			}
			snaps, err := st.ListSnapshots(wsID, "")
			if err != nil {
				return err
			}
			snapIDs := make([]string, 0, len(snaps))
			for _, s := range snaps {
				snapIDs = append(snapIDs, s.ID)
			}
			comments, _, err := st.LoadDeduplicatedComments(wsID, snapIDs)
			if err != nil {
				return err
			}
			posts, _ := st.ListPosts(wsID)
			postInputs := make([]analytics.CreatorPostInput, 0, len(posts))
			order := make([]string, 0, len(posts))
			for _, p := range posts {
				if p.Shortcode != "" {
					order = append(order, p.Shortcode)
				}
				postInputs = append(postInputs, analytics.CreatorPostInput{
					Shortcode:       p.Shortcode,
					Label:           p.Shortcode,
					Format:          p.Format,
					PublicLikeCount: p.PublicLikeCount,
					PublicViewCount: p.PublicViewCount,
					PublicPlayCount: p.PublicPlayCount,
				})
			}
			bms, _ := st.ListBusinessMetrics(wsID, "")
			metricInputs := make([]analytics.CreatorMetricInput, 0, len(bms))
			for _, m := range bms {
				metricInputs = append(metricInputs, analytics.CreatorMetricInput{
					PostShortcode: m.PostShortcode,
					MetricName:    m.MetricName,
					Value:         m.Value,
				})
			}
			sum := analytics.ComputeAudienceSummary(comments, nil, ws.BrandHandle)
			eng := analytics.AnalyzeCreatorEngagement(comments, postInputs, metricInputs, ws.BrandHandle)
			sf := analytics.AnalyzeSuperfansAndRetention(comments, order)

			rd := reports.BuildReportData(reports.BuildInput{
				ReportType:        "creator_media_kit",
				Title:             mkTitle,
				WorkspaceName:     ws.Name,
				DatasetIDs:        snapIDs,
				Anonymize:         mkAnonymize,
				Summary:           sum,
				CreatorEngagement: &eng,
				Superfans:         &sf,
				Comments:          comments,
			})
			var fmts []string
			for _, f := range strings.Split(mkFormats, ",") {
				if t := strings.TrimSpace(strings.ToLower(f)); t != "" {
					fmts = append(fmts, t)
				}
			}
			if len(fmts) == 0 {
				fmts = []string{"pdf", "pptx", "xlsx", "csv"}
			}
			manifest, err := reports.ExportReportBundle(rd, mkOutDir, fmts)
			if err != nil {
				return err
			}
			if mkJSON {
				return json.NewEncoder(os.Stdout).Encode(manifest)
			}
			fmt.Printf("Exported Creator Media Kit to %s (%d files):\n", mkOutDir, len(manifest.Files))
			for fmtName, path := range manifest.Files {
				fmt.Printf("  - [%s] %s\n", strings.ToUpper(fmtName), path)
			}
			return nil
		},
	}
	mkCmd.Flags().StringVarP(&mkOutDir, "output", "o", "output/media-kit", "Output directory for Media Kit files")
	mkCmd.Flags().StringVarP(&mkFormats, "formats", "f", "pdf,pptx,xlsx,csv", "Comma-separated export formats")
	mkCmd.Flags().StringVar(&mkTitle, "title", "", "Custom Media Kit title")
	mkCmd.Flags().BoolVar(&mkAnonymize, "anonymize", true, "Anonymize commenter handles in quotes")
	mkCmd.Flags().BoolVar(&mkJSON, "json", false, "Emit JSON output")

	creatorCmd.AddCommand(importMetricsCmd, engCmd, intelCmd, sfCmd, mkCmd)
	return creatorCmd
}
